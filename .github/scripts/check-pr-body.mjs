#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

export const TEMPLATE_PATH = join(
  dirname(fileURLToPath(import.meta.url)),
  "..",
  "pull_request_template.md",
);

const HEADING = /^(#{1,6})\s+(.*?)[\s#]*$/;
const FENCE = /^\s*(```|~~~)/;
const CHECKLIST_ITEM = /^\s*[-*+] \[[ xX]\] (.+)$/;
const ATTRIBUTION = /^\s*🤖 Generated with /u;
const IMAGE = /!\[[^[\]]*\]\([^()\s]*\)/g;
const LINK = /\[([^[\]]*)\]\([^()\s]*\)/g;
const HTML_TAG = /<\/?[A-Za-z][^<>]*>/g;
const URL = /https?:\/\/\S*/g;
const LIST_MARKER = /^\s*(?:[-*+]|\d+[.)])(?:\s+\[[ xX]\])?(?=\s|$)/;
const WORD = /[\p{L}\p{N}]/u;

function normalize(text) {
  return text.replace(/\s+/g, " ").trim();
}

function sections(markdown) {
  const text = markdown.replace(/\r\n?/g, "\n").replace(/<!--[\s\S]*?-->/g, "");
  const found = new Map();
  let current = null;
  let fenced = false;
  for (const line of text.split("\n")) {
    if (FENCE.test(line)) fenced = !fenced;
    const heading = fenced ? null : HEADING.exec(line);
    if (heading && heading[1].length <= 2) {
      current = heading[1].length === 2 ? heading[2] : null;
      if (current !== null && !found.has(current)) found.set(current, []);
      continue;
    }
    if (current !== null) found.get(current).push(line);
  }
  return found;
}

function hasText(line) {
  if (FENCE.test(line) || HEADING.test(line) || ATTRIBUTION.test(line)) {
    return false;
  }
  const text = line
    .replace(IMAGE, "")
    .replace(LINK, "$1")
    .replace(HTML_TAG, "")
    .replace(URL, "")
    .replace(LIST_MARKER, "");
  return WORD.test(text);
}

function checklistItems(lines) {
  return lines.flatMap((line) => {
    const item = CHECKLIST_ITEM.exec(line);
    return item ? [normalize(item[1])] : [];
  });
}

export function bodyProblems(body, template) {
  const wanted = sections(template);
  const given = sections(body);
  const problems = [];

  const summary = given.get("Summary");
  if (summary === undefined) {
    problems.push("it has no `## Summary` section");
  } else {
    const text = normalize(summary.join("\n"));
    const placeholder = normalize((wanted.get("Summary") ?? []).join("\n"));
    if (text === "") {
      problems.push("its `## Summary` section is empty");
    } else if (text === placeholder) {
      problems.push("its `## Summary` section is still the template's text");
    } else if (!summary.some(hasText)) {
      problems.push("its `## Summary` section has no text");
    }
  }

  const checklist = given.get("Checklist");
  if (checklist === undefined) {
    problems.push("it has no `## Checklist` section");
  } else {
    const present = new Set(checklistItems(checklist));
    for (const item of checklistItems(wanted.get("Checklist") ?? [])) {
      if (!present.has(item)) {
        problems.push(`its checklist is missing the item "${item}"`);
      }
    }
  }

  return problems;
}

function main() {
  const [file] = process.argv.slice(2);
  const body = readFileSync(file ?? 0, "utf8");
  const problems = bodyProblems(body, readFileSync(TEMPLATE_PATH, "utf8"));
  if (problems.length === 0) {
    console.log("The pull request body follows the template.");
    return;
  }
  for (const problem of problems) {
    console.error(
      `The pull request body does not follow the template: ${problem}.`,
    );
  }
  console.error(
    "Edit the description to match .github/pull_request_template.md: a filled-in ## Summary, then the ## Checklist with every item.",
  );
  process.exit(1);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
