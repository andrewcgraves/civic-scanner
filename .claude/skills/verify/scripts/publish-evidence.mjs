#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";

const USAGE = `usage: publish-evidence.mjs <evidence-dir> [--pr <number>] [--prefix <namespace>/] [--remote origin]
                            [--footer <markdown>] [--trailer <line>]... [--dry-run]

Commits the evidence in <evidence-dir> (one subdirectory per feature, or a single feature's
directory) to <prefix>pr-assets/<pr> (default prefix claude/), a branch with no history in common
with the code that is never merged, then posts or updates one evidence comment on the pull request.`;

const MARKER = "<!-- verify-evidence";
const PUBLISHED = new Set(["video.mp4", "preview.gif", "script.json", "proof.json", "actions.jsonl"]);
const PUBLISHED_EXTENSIONS = [".md", ".png"];
const MAX_INLINE_SCREENSHOTS = 8;
const MAX_FILE_BYTES = 95 * 1024 * 1024;
const MAX_COMMENT_CHARS = 60000;
const NO_PREVIEW_DEPLOYS = '{"git":{"deploymentEnabled":false}}\n';

function parseArgs(argv) {
  const options = { prefix: "claude/", remote: "origin", trailers: [], dryRun: false };
  const positional = [];
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    const value = () => {
      const next = argv[i + 1];
      if (next === undefined) fail(`${arg} needs a value`);
      i += 1;
      return next;
    };
    if (arg === "--pr") options.pr = value();
    else if (arg === "--prefix") options.prefix = value();
    else if (arg === "--remote") options.remote = value();
    else if (arg === "--footer") options.footer = value();
    else if (arg === "--trailer") options.trailers.push(value());
    else if (arg === "--dry-run") options.dryRun = true;
    else if (arg === "-h" || arg === "--help") {
      console.log(USAGE);
      process.exit(0);
    } else if (arg.startsWith("--")) fail(`unknown option ${arg}`);
    else positional.push(arg);
  }
  if (positional.length !== 1) fail("give exactly one evidence directory");
  if (options.pr !== undefined && !/^\d+$/.test(options.pr)) fail("--pr must be a number");
  if (!/^([A-Za-z0-9._-]+\/)*$/.test(options.prefix)) fail("--prefix must be empty or end with /");
  return { ...options, dir: positional[0] };
}

function fail(message) {
  console.error(`publish-evidence: ${message}\n\n${USAGE}`);
  process.exit(2);
}

function run(command, args, { input, env } = {}) {
  return execFileSync(command, args, {
    encoding: "utf8",
    input,
    env: env ? { ...process.env, ...env } : process.env,
    stdio: ["pipe", "pipe", "inherit"],
  }).trim();
}

const git = (args, options) => run("git", args, options);
const ghApi = (args, options) => run("gh", ["api", ...args], options);

function repoSlug(remote) {
  const url = git(["remote", "get-url", remote]).replace(/\.git$/, "");
  const match = url.match(/[/:]([\w.-]+)\/([\w.-]+)$/);
  if (!match) fail(`cannot read owner/repo from the ${remote} remote`);
  return `${match[1]}/${match[2]}`;
}

function pullRequestNumber(repo) {
  const branch = git(["rev-parse", "--abbrev-ref", "HEAD"]);
  const owner = repo.split("/")[0];
  const number = ghApi([
    `repos/${repo}/pulls?head=${encodeURIComponent(`${owner}:${branch}`)}&state=open`,
    "--jq",
    ".[0].number // empty",
  ]);
  if (!number) fail(`no open pull request for ${branch}; pass --pr`);
  return number;
}

function sectionsOf(dir) {
  const isSection = (path) =>
    ["script.json", "video.mp4", "preview.gif"].some((name) => existsSync(join(path, name)));
  if (isSection(dir)) return [{ name: basename(dir), path: dir }];
  const sections = readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && isSection(join(dir, entry.name)))
    .map((entry) => ({ name: entry.name, path: join(dir, entry.name) }))
    .sort((a, b) => a.name.localeCompare(b.name));
  if (sections.length === 0) fail(`no script.json, video.mp4 or preview.gif under ${dir}`);
  return sections;
}

function filesOf(section) {
  return readdirSync(section.path)
    .filter((name) => PUBLISHED.has(name) || PUBLISHED_EXTENSIONS.some((ext) => name.endsWith(ext)))
    .filter((name) => {
      const size = statSync(join(section.path, name)).size;
      if (size <= MAX_FILE_BYTES) return true;
      console.error(`publish-evidence: skipping ${section.name}/${name}, ${size} bytes is over GitHub's file limit`);
      return false;
    })
    .sort();
}

function videoLength(path) {
  try {
    const seconds = Number(
      run("ffprobe", ["-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path]),
    );
    if (!Number.isFinite(seconds)) return "";
    const whole = Math.round(seconds);
    return `, ${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, "0")}`;
  } catch {
    return "";
  }
}

function readJson(path) {
  return existsSync(path) ? JSON.parse(readFileSync(path, "utf8")) : null;
}

function scriptedSummary(result) {
  if (!result) return null;
  const checks = result.checks ?? [];
  const failed = checks.filter((check) => !check.ok).map((check) => `\`${check.id}\``);
  const passed = checks.length - failed.length;
  return `${passed} of ${checks.length} passed${failed.length ? `; failed: ${failed.join(", ")}` : ""}`;
}

function proofSummary(proof) {
  if (!proof) return null;
  return `${proof.proven ? "proven" : "not proven"}: ${String(proof.verdict ?? "").replace(/\|/g, "\\|")}`;
}

function screenshotsOf(result, files) {
  const listed = (result?.screenshots ?? []).filter((shot) => files.has(shot.file));
  const unlisted = [...files]
    .filter((name) => name.endsWith(".png") && !listed.some((shot) => shot.file === name))
    .map((file) => ({ file }));
  return [...listed, ...unlisted];
}

function exploreSummary(path) {
  if (!existsSync(path)) return null;
  const results = readFileSync(path, "utf8")
    .split("\n")
    .map((line) => line.match(/\|\s*(pass|fail|not run)\s*\|\s*$/i)?.[1].toLowerCase())
    .filter(Boolean);
  if (results.length === 0) return null;
  const count = (kind) => results.filter((result) => result === kind).length;
  const extra = [
    count("fail") && `${count("fail")} failed`,
    count("not run") && `${count("not run")} not run`,
  ].filter(Boolean);
  return `${count("pass")} of ${results.length} passed${extra.length ? `; ${extra.join(", ")}` : ""}`;
}

function timelineRows(path) {
  if (!existsSync(path)) return "";
  const lines = readFileSync(path, "utf8").split("\n");
  const start = lines.findIndex((line) => line.startsWith("| Time"));
  return start === -1 ? "" : lines.slice(start).join("\n").trim();
}

function buildTree(sections, readme) {
  const scratch = mkdtempSync(join(tmpdir(), "publish-evidence-"));
  const env = { GIT_INDEX_FILE: join(scratch, "index") };
  try {
    const add = (path, blob) =>
      git(["update-index", "--add", "--cacheinfo", `100644,${blob},${path}`], { env });
    const addText = (path, text) => add(path, git(["hash-object", "-w", "--stdin"], { input: text }));
    for (const section of sections) {
      for (const name of section.files) {
        add(`${section.name}/${name}`, git(["hash-object", "-w", join(section.path, name)]));
      }
    }
    addText("README.md", readme);
    addText("web/vercel.json", NO_PREVIEW_DEPLOYS);
    return git(["write-tree"], { env });
  } finally {
    rmSync(scratch, { recursive: true, force: true });
  }
}

function remoteTip(remote, branch) {
  const line = git(["ls-remote", remote, `refs/heads/${branch}`]);
  if (!line) return null;
  git(["fetch", "--quiet", "--no-tags", remote, `refs/heads/${branch}`]);
  return line.split(/\s+/)[0];
}

function commentBody({ repo, branch, commit, head, sections, footer }) {
  const base = `https://github.com/${repo}`;
  const raw = (path) => `${base}/raw/${commit}/${path}`;
  const blob = (path) => `${base}/blob/${commit}/${path}`;
  const parts = [
    `${MARKER} branch=${branch} commit=${commit} -->`,
    "## Verify evidence",
    "",
    `Published from ${head}. The files are on [\`${branch}\`](${base}/tree/${branch}), which shares no history with the code, is never merged, and is deleted when this pull request closes.`,
  ];
  for (const section of sections) {
    const files = new Set(section.files);
    const links = [];
    if (files.has("video.mp4")) {
      links.push(`[Full video (MP4${videoLength(join(section.path, "video.mp4"))})](${blob(`${section.name}/video.mp4`)})`);
    }
    if (files.has("timeline.md")) links.push(`[timeline](${blob(`${section.name}/timeline.md`)})`);
    if (files.has("script.json")) links.push(`[checks](${blob(`${section.name}/script.json`)})`);
    if (files.has("proof.json")) links.push(`[proof against the base](${blob(`${section.name}/proof.json`)})`);
    if (files.has("explore.md")) links.push(`[explore results](${blob(`${section.name}/explore.md`)})`);
    for (const name of section.files) {
      if (name.endsWith(".md") && !["timeline.md", "explore.md"].includes(name)) {
        links.push(`[${name}](${blob(`${section.name}/${name}`)})`);
      }
    }
    parts.push("", `### \`${section.name}\``, "");
    if (files.has("preview.gif")) parts.push(`![${section.name}](${raw(`${section.name}/preview.gif`)})`, "");
    if (links.length) parts.push(links.join(" · "), "");
    const result = readJson(join(section.path, "script.json"));
    const scripted = scriptedSummary(result);
    const proof = proofSummary(readJson(join(section.path, "proof.json")));
    const explored = exploreSummary(join(section.path, "explore.md"));
    if (scripted || proof || explored) {
      parts.push("| Part | Result |", "|---|---|");
      if (scripted) parts.push(`| Checks | ${scripted} |`);
      if (proof) parts.push(`| Against the base | ${proof} |`);
      if (explored) parts.push(`| Explore | ${explored} |`);
      parts.push("");
    }
    const shots = screenshotsOf(result, files);
    if (shots.length) {
      const images = shots
        .slice(0, MAX_INLINE_SCREENSHOTS)
        .map((shot, index, list) => {
          const heading = shot.step && shot.step !== list[index - 1]?.step ? `**${shot.step}**\n\n` : "";
          return `${heading}<img src="${raw(`${section.name}/${shot.file}`)}" width="640" alt="${shot.file}">`;
        });
      const more = shots.length > MAX_INLINE_SCREENSHOTS ? [`${shots.length - MAX_INLINE_SCREENSHOTS} more on the branch.`] : [];
      const block = [...images, ...more].join("\n\n");
      if (files.has("preview.gif")) parts.push("<details><summary>Screenshots</summary>", "", block, "", "</details>", "");
      else parts.push(block, "");
    }
    const timeline = timelineRows(join(section.path, "timeline.md"));
    if (timeline) parts.push("<details><summary>Timeline</summary>", "", timeline, "", "</details>");
  }
  let body = parts.join("\n");
  if (body.length > MAX_COMMENT_CHARS) {
    body = `${body.slice(0, MAX_COMMENT_CHARS)}\n\n_Cut short: the full timelines are on the evidence branch._`;
  }
  return footer ? `${body}\n\n---\n${footer}\n` : `${body}\n`;
}

function upsertComment(repo, pr, body) {
  const login = ghApi(["user", "--jq", ".login"]);
  let existing = "";
  for (let page = 1; ; page += 1) {
    const comments = JSON.parse(ghApi([`repos/${repo}/issues/${pr}/comments?per_page=100&page=${page}`]));
    const mine = comments.filter((c) => c.user?.login === login && c.body?.startsWith(MARKER));
    if (mine.length) existing = String(mine.at(-1).id);
    if (comments.length < 100) break;
  }
  const scratch = mkdtempSync(join(tmpdir(), "publish-evidence-"));
  const file = join(scratch, "comment.md");
  try {
    writeFileSync(file, body);
    const url = existing
      ? ghApi(["--method", "PATCH", `repos/${repo}/issues/comments/${existing}`, "-F", `body=@${file}`, "--jq", ".html_url"])
      : ghApi([`repos/${repo}/issues/${pr}/comments`, "-F", `body=@${file}`, "--jq", ".html_url"]);
    return { url, updated: Boolean(existing) };
  } finally {
    rmSync(scratch, { recursive: true, force: true });
  }
}

const options = parseArgs(process.argv.slice(2));
const repo = repoSlug(options.remote);
const pr = options.pr ?? pullRequestNumber(repo);
const branch = `${options.prefix}pr-assets/${pr}`;
const head = git(["rev-parse", "--short", "HEAD"]);
const sections = sectionsOf(options.dir).map((section) => ({ ...section, files: filesOf(section) }));

const readme = `# Evidence for pull request #${pr}\n\nRecordings and checks from \`verify\` runs on ${repo}#${pr}, published by \`.claude/skills/verify/scripts/publish-evidence.mjs\`. This branch shares no history with the code and is never merged; it is deleted when the pull request closes.\n\n\`web/vercel.json\` turns off preview deployments for this branch.\n`;

if (options.dryRun) {
  console.log(`branch: ${branch}`);
  for (const section of sections) console.log(`${section.name}: ${section.files.join(", ")}`);
  console.log(`\n${commentBody({ repo, branch, commit: "<commit>", head, sections, footer: options.footer })}`);
  process.exit(0);
}

const tree = buildTree(sections, readme);
const parent = remoteTip(options.remote, branch);
const message = [`evidence for #${pr} at ${head}`, options.trailers.length ? `\n${options.trailers.join("\n")}` : ""].join("\n");
const commit = git(["commit-tree", tree, ...(parent ? ["-p", parent] : []), "-F", "-"], { input: message });
git(["push", "--quiet", options.remote, `${commit}:refs/heads/${branch}`]);
const { url, updated } = upsertComment(repo, pr, commentBody({ repo, branch, commit, head, sections, footer: options.footer }));

console.log(`BRANCH=${branch}`);
console.log(`COMMIT=${commit}`);
console.log(`COMMENT=${url}`);
console.log(updated ? "Updated the evidence comment." : "Posted the evidence comment.");
