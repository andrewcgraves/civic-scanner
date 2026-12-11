#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

export const TEMPLATE_PATH = join(
  dirname(fileURLToPath(import.meta.url)),
  "..",
  "pull_request_template.md",
);

const HEADING = /^(#{1,6})\s+([\s\S]*)$/;
const CLOSING = /[\s#]/;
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

function withoutComments(text) {
  let kept = "";
  let from = 0;
  for (;;) {
    const open = text.indexOf("<!--", from);
    const close = open === -1 ? -1 : text.indexOf("-->", open + 4);
    if (close === -1) return kept + text.slice(from);
    kept += text.slice(from, open);
    from = close + 3;
  }
}

function headingName(text) {
  let end = text.length;
  while (end > 0 && CLOSING.test(text[end - 1])) end--;
  return text.slice(0, end);
}

function inCode(lines) {
  let fenced = false;
  return lines.map((line) => {
    if (!FENCE.test(line)) return fenced;
    fenced = !fenced;
    return true;
  });
}

function sections(markdown) {
  const lines = withoutComments(markdown.replace(/\r\n?/g, "\n")).split("\n");
  const code = inCode(lines);
  const found = new Map();
  let current = null;
  for (const [i, line] of lines.entries()) {
    const heading = code[i] ? null : HEADING.exec(line);
    if (heading && heading[1].length <= 2) {
      current = heading[1].length === 2 ? headingName(heading[2]) : null;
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
  const code = inCode(lines);
  return lines.flatMap((line, i) => {
    const item = code[i] ? null : CHECKLIST_ITEM.exec(line);
    return item ? [normalize(item[1])] : [];
  });
}

function checklistProblems(lines, items) {
  const present = new Set(checklistItems(lines));
  return items
    .filter((item) => !present.has(item))
    .map((item) => `its checklist is missing the item "${item}"`);
}

function textProblems(name, lines, templateLines) {
  const text = normalize(lines.join("\n"));
  if (text === "") return [`its \`## ${name}\` section is empty`];
  if (text === normalize(templateLines.join("\n"))) {
    return [`its \`## ${name}\` section is still the template's text`];
  }
  if (!lines.some(hasText)) return [`its \`## ${name}\` section has no text`];
  return [];
}

export function bodyProblems(body, template) {
  const given = sections(body);
  return [...sections(template)].flatMap(([name, templateLines]) => {
    const lines = given.get(name);
    if (lines === undefined) return [`it has no \`## ${name}\` section`];
    const items = checklistItems(templateLines);
    return items.length > 0
      ? checklistProblems(lines, items)
      : textProblems(name, lines, templateLines);
  });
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
    "Edit the description to match .github/pull_request_template.md: fill in every section and keep every checklist item.",
  );
  process.exit(1);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
