#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { packageEvidence, readActions } from "./package-evidence.mjs";
import { loadPlaywright, option } from "./tools.mjs";

const HERE = dirname(fileURLToPath(import.meta.url));
const FEATURES = join(HERE, "..", "features");
const MAX_CONTROLS_PER_PAGE = 24;
const END_CARD_MS = 2800;

function usage() {
  console.error(`usage: verify-video <command> <feature> --web-url <url> --out <dir>
  run     record the feature's script and package the video; no agent needed
  start   record the feature's script, keep the browser open and print what is left to explore
          --no-script opens the recorded browser only, for a feature driven entirely by hand
  finish  add the verdict from <out>/explore.json, stop the browser and package the video`);
  process.exit(2);
}

const readJson = (file) => (existsSync(file) ? JSON.parse(readFileSync(file, "utf8")) : null);
const node = (script, args) => spawnSync(process.execPath, [script, ...args], { encoding: "utf8" });

async function onPage(out, body) {
  const { cdpUrl } = readJson(join(out, "browser.json"));
  const browser = await loadPlaywright().chromium.connectOverCDP(cdpUrl);
  try {
    return await body(browser.contexts()[0].pages()[0]);
  } finally {
    await browser.close();
  }
}

function start(feature, webUrl, out, { withScript = true, watched = true } = {}) {
  mkdirSync(out, { recursive: true });
  node(join(HERE, "devtools-cli.mjs"), ["stop"]);
  const opened = node(join(HERE, "verify-browser.mjs"), ["start", out, "--url", webUrl]);
  if (opened.status !== 0) {
    console.error(opened.stderr);
    process.exit(1);
  }
  const { cdpUrl } = readJson(join(out, "browser.json"));
  const script = join(FEATURES, `${feature}.mjs`);
  if (watched) node(join(HERE, "devtools-cli.mjs"), ["list_pages"]);
  if (!withScript) return true;
  if (!existsSync(script)) {
    console.error(`verify-video: ${script} does not exist; write it, or pass --no-script`);
    node(join(HERE, "verify-browser.mjs"), ["stop", out]);
    process.exit(1);
  }
  const ran = node(script, ["--web-url", webUrl, "--out", out, "--cdp", cdpUrl]);
  if (ran.status !== 0) console.log(ran.stdout.split("\n").filter((line) => line.startsWith("FAIL")).join("\n") || ran.stderr);
  return ran.status === 0;
}

function untouchedControls(actions) {
  const used = new Set(actions.filter((action) => action.kind === "click").map((action) => action.label.replace(/^Click /, "")));
  const pages = new Map();
  for (const { url, controls } of actions.filter((action) => action.kind === "inventory")) {
    const path = url.split("#")[0];
    pages.set(path, new Set([...(pages.get(path) ?? []), ...controls]));
  }
  const seen = new Set();
  return [...pages].map(([path, controls]) => {
    const left = [...controls].filter((control) => !used.has(control) && !seen.has(control));
    left.forEach((control) => seen.add(control));
    return { path, left };
  });
}

function pagesNamed(feature) {
  const file = join(FEATURES, `${feature}.md`);
  const frontmatter = existsSync(file) ? (readFileSync(file, "utf8").match(/^---\n([\s\S]*?)\n---/)?.[1] ?? "") : "";
  const list = frontmatter.match(/^pages:\n((?:\s+- .*\n?)+)/m)?.[1] ?? "";
  return list.split("\n").map((line) => line.replace(/^\s+- /, "").trim()).filter(Boolean);
}

function unvisitedPages(feature, actions) {
  const visited = new Set(actions.filter((action) => action.kind === "page").map((action) => action.url.split("#")[0]));
  actions.filter((action) => action.kind === "inventory").forEach((action) => visited.add(action.url.split("#")[0]));
  return pagesNamed(feature).filter((path) => !visited.has(path));
}

const withMore = ({ label, more }) => (more ? `${label} (${more})` : label);

function printHandoff(feature, out) {
  const script = readJson(join(out, "script.json"));
  const actions = readActions(out);
  if (script) {
    const passed = script.checks.filter((check) => check.ok).length;
    console.log(`SCRIPT ${script.passed ? "passed" : "FAILED"}: ${passed} of ${script.checks.length} checks; ended at: ${script.endState}`);
    console.log(`ALREADY PROVEN: ${script.checks.map((check) => check.description).join("; ")}`);
    console.log("NOT TOUCHED YET:");
    for (const { path, left } of untouchedControls(actions)) {
      if (left.length === 0) continue;
      const extra = left.length > MAX_CONTROLS_PER_PAGE ? `, and ${left.length - MAX_CONTROLS_PER_PAGE} more` : "";
      console.log(`  ${path}: ${left.slice(0, MAX_CONTROLS_PER_PAGE).join(", ")}${extra}`);
    }
  }
  const unvisited = unvisitedPages(feature, actions);
  if (unvisited.length > 0) console.log(`PAGES NOT VISITED YET: ${unvisited.join(", ")}`);
  const problems = actions.filter((action) => action.kind === "problem").map(withMore);
  console.log(`PROBLEMS RECORDED: ${problems.length === 0 ? "none" : problems.join("; ")}`);
  console.log(`OUT=${out}`);
}

function exploreTable({ varied, rules = [], findings = [] }) {
  const cell = (text) => String(text ?? "").replace(/\|/g, "\\|").replace(/\n/g, " ");
  return [
    `Varied: ${varied ?? "not recorded"}`,
    "",
    "| Rule | What it did | Result |",
    "| --- | --- | --- |",
    ...rules.map((rule) => `| ${cell(rule.rule)} | ${cell(rule.did)} | ${cell(rule.result)} |`),
    ...findings.flatMap((finding) => ["", `**${finding.title}** ${finding.detail ?? ""}`]),
    "",
  ].join("\n");
}

function buildReport(feature, out) {
  const script = readJson(join(out, "script.json"));
  const explore = readJson(join(out, "explore.json"));
  const { rules = [], findings = [], expected = [] } = explore ?? {};
  const actions = readActions(out);
  const problems = actions
    .filter((action) => action.kind === "problem" && !expected.some((text) => action.label.includes(text)))
    .map(withMore);
  const checks = script?.checks ?? [];
  const broken = rules.filter((rule) => rule.result === "fail");
  const passed =
    checks.length + rules.length > 0 &&
    checks.every((check) => check.ok) &&
    broken.length + findings.length + problems.length === 0;
  const head = spawnSync("git", ["-C", HERE, "rev-parse", "--short", "HEAD"], { encoding: "utf8" });
  return {
    feature,
    passed,
    checks,
    rules,
    findings,
    problems,
    unvisited: unvisitedPages(feature, actions),
    explored: explore !== null,
    commit: head.status === 0 ? head.stdout.trim() : undefined,
    recordedAt: new Date().toISOString().slice(0, 16).replace("T", " "),
  };
}

function cardLines({ checks, rules, findings, problems, explored }) {
  const good = checks.filter((check) => check.ok).length;
  const held = rules.filter((rule) => rule.result === "pass").length;
  const tried = rules.filter((rule) => rule.result !== "not run").length;
  const skipped = tried === rules.length ? "" : `, ${rules.length - tried} not run`;
  return [
    ...(checks.length > 0 ? [`${good === checks.length ? "✓" : "✗"} ${good} of ${checks.length} scripted checks passed`] : []),
    ...(explored ? [`${held === tried ? "✓" : "✗"} ${held} of ${tried} rules held while an agent explored${skipped}`] : []),
    ...(problems.length === 0
      ? ["✓ No console errors, failed requests or sideways scroll"]
      : problems.slice(0, 3).map((problem) => `✗ ${problem}`)),
    ...findings.slice(0, 3).map((finding) => `✗ ${finding.title}`),
  ];
}

async function finish(feature, out) {
  const began = Date.now();
  const explore = readJson(join(out, "explore.json"));
  if (explore) writeFileSync(join(out, "explore.md"), exploreTable(explore));
  const report = buildReport(feature, out);
  await onPage(out, async (page) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.evaluate(
      ([title, lines]) => window.__verifyOverlay?.card(title, lines),
      [`${feature}: ${report.passed ? "works" : "problem found"}`, cardLines(report)],
    );
    await page.waitForTimeout(END_CARD_MS);
  }).catch((error) => console.error(`verify-video: no end card: ${error.message}`));
  node(join(HERE, "devtools-cli.mjs"), ["stop"]);
  const stopped = node(join(HERE, "verify-browser.mjs"), ["stop", out]);
  if (stopped.status !== 0) {
    console.error(stopped.stderr);
    process.exit(1);
  }
  const files = packageEvidence(out, report);
  const seconds = (ms) => (ms / 1000).toFixed(1);
  writeFileSync(join(out, "report.json"), JSON.stringify({ ...report, videoMs: files.cutMs, recordedMs: files.recordedMs }, null, 2));
  console.log(`VERDICT=${report.passed ? "works" : "problem found"}`);
  for (const line of cardLines(report)) console.log(`  ${line}`);
  if (report.explored && report.unvisited.length > 0) console.log(`  Not visited: ${report.unvisited.join(", ")}`);
  console.log(`VIDEO_MP4=${files.mp4}  (${seconds(files.cutMs)}s, cut from ${seconds(files.recordedMs)}s, packaged in ${seconds(Date.now() - began)}s)`);
  console.log(`PREVIEW_GIF=${files.gif}\nVIEWER=${files.viewer}`);
  return report.passed;
}

const [command, feature, ...rest] = process.argv.slice(2);
const webUrl = option(rest, "--web-url")?.replace(/\/$/, "");
const outArg = option(rest, "--out");
if (!["run", "start", "finish"].includes(command) || !feature || !outArg || (command !== "finish" && !webUrl)) usage();
if (basename(feature) !== feature) usage();
const out = resolve(outArg);

if (command === "run") {
  start(feature, webUrl, out, { watched: false });
  process.exit((await finish(feature, out)) ? 0 : 1);
}
if (command === "start") {
  const passed = start(feature, webUrl, out, { withScript: !rest.includes("--no-script") });
  await onPage(out, (page) =>
    page.evaluate(() => {
      window.__verifyOverlay.setSource("agent");
      window.__verifyOverlay.chapter("Exploring", "An agent tries what the script does not", 2200);
    }),
  );
  printHandoff(feature, out);
  process.exit(passed ? 0 : 1);
}
process.exit((await finish(feature, out)) ? 0 : 1);
