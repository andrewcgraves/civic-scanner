#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const FEATURES = join(
  dirname(fileURLToPath(import.meta.url)),
  "..",
  "..",
  "verify-civic-scanner",
  "features",
);
const USER_FACING = [/^web\/src\//, /^api\/(cmd|internal)\//, /^api\/migrations\//, /^openapi\//];
const NOT_BEHAVIOR = [/\.test\.tsx?$/, /_test\.go$/, /\.d\.ts$/, /\/test-support\//, /\/testdata\//];

const git = (...args) => execFileSync("git", args, { encoding: "utf8" }).trim();

function frontmatter(text) {
  const match = text.match(/^---\n([\s\S]*?)\n---/);
  const fields = { covers: [] };
  if (!match) return fields;
  let list = null;
  for (const line of match[1].split("\n")) {
    const item = line.match(/^\s+-\s+(.+)$/);
    if (item && list) {
      fields[list].push(item[1].trim());
      continue;
    }
    const pair = line.match(/^(\w+):\s*(.*)$/);
    if (!pair) continue;
    if (pair[2] === "") {
      list = pair[1];
      fields[list] = [];
    } else {
      list = null;
      fields[pair[1]] = pair[2].trim();
    }
  }
  return fields;
}

function globToRegExp(glob) {
  let pattern = "";
  for (let i = 0; i < glob.length; i += 1) {
    const char = glob[i];
    if (char === "*" && glob[i + 1] === "*") {
      pattern += ".*";
      i += 1;
      if (glob[i + 1] === "/") i += 1;
    } else if (char === "*") {
      pattern += "[^/]*";
    } else {
      pattern += char.replace(/[.+?^${}()|[\]\\]/g, "\\$&");
    }
  }
  return new RegExp(`^${pattern}$`);
}

const args = process.argv.slice(2);
const baseIndex = args.indexOf("--base");
const base = baseIndex === -1 ? "origin/main" : args[baseIndex + 1];
const root = git("rev-parse", "--show-toplevel");
process.chdir(root);
const mergeBase = git("merge-base", base, "HEAD");
const changed = [
  ...new Set(
    [git("diff", "--name-only", mergeBase), git("ls-files", "--others", "--exclude-standard")]
      .join("\n")
      .split("\n")
      .filter(Boolean),
  ),
].filter((path) => !NOT_BEHAVIOR.some((re) => re.test(path)));

const features = readdirSync(FEATURES)
  .filter((file) => file.endsWith(".md") && file !== "README.md")
  .map((file) => {
    const fields = frontmatter(readFileSync(join(FEATURES, file), "utf8"));
    return {
      id: file.replace(/\.md$/, ""),
      recipe: relative(root, join(FEATURES, file)),
      script: fields.script ? relative(root, join(FEATURES, fields.script)) : null,
      covers: fields.covers.map(globToRegExp),
    };
  });

const selected = new Map();
const uncovered = [];
for (const path of changed) {
  const hits = features.filter((feature) => feature.covers.some((re) => re.test(path)));
  for (const hit of hits) {
    if (!selected.has(hit.id)) selected.set(hit.id, { feature: hit, paths: [] });
    selected.get(hit.id).paths.push(path);
  }
  if (hits.length === 0 && USER_FACING.some((re) => re.test(path))) uncovered.push(path);
}

console.log(`base ${base} (${mergeBase.slice(0, 7)}), ${changed.length} changed files`);
for (const [id, { feature, paths }] of selected) {
  const line = feature.script ? `run        ${id}  ${feature.script}` : `read       ${id}  ${feature.recipe}`;
  console.log(`${line}  (${paths.join(", ")})`);
}
for (const path of uncovered) console.log(`uncovered  ${path}`);
if (selected.size === 0 && uncovered.length === 0) console.log("nothing user-facing changed");
