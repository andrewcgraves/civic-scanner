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
const ATTRIBUTION = /^\s*[_*]*(?:🤖\s*)?Generated (?:with|by) /u;
const IMAGE = /!\[[^[\]]*\]\([^()\s]*\)/g;
const LINK = /\[([^[\]]*)\]\([^()\s]*\)/g;
const HTML_TAG = /<\/?[A-Za-z][^<>]*>/g;
const URL = /https?:\/\/\S*/g;
const LIST_MARKER = /^\s*(?:[-*+]|\d+[.)])(?:\s+\[[ xX]\])?(?=\s|$)/;
const WORD = /[\p{L}\p{N}]/u;
const EMPHASIS = /[*_]/g;
const NON_ANSWER = /^(?:n\/?a|none|nothing|tbd|todo)\.?$/i;
const DOORS = /\b(one|two)[- ]way\b/gi;
const DOOR_WORD = /\bdoors?\b/gi;
const RATINGS = /\b(?:small|medium|large)\b/gi;
const PUNCTUATION = /[^\p{L}\p{N}/]+/gu;
const INLINE_CODE = /`[^`\n]*`/g;
const FIRST_PERSON =
  /(?<![\p{L}\p{N}'’])(?:I['’](?:m|ve|d|ll)|I|[Mm]y|[Mm]e)(?![\p{L}\p{N}'’])/u;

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

function strayChecklistText(lines, name) {
  const code = inCode(lines);
  const stray = lines.some(
    (line, i) => !code[i] && hasText(line) && !CHECKLIST_ITEM.test(line),
  );
  return stray
    ? [`its \`## ${name}\` section has text that is not a checklist item`]
    : [];
}

function firstPersonProblems(markdown) {
  const lines = withoutComments(markdown.replace(/\r\n?/g, "\n")).split("\n");
  const code = inCode(lines);
  for (const [i, line] of lines.entries()) {
    if (code[i]) continue;
    const found = FIRST_PERSON.exec(
      line.replace(INLINE_CODE, "").replace(URL, ""),
    );
    if (found) {
      return [
        `it speaks in the first person ("${found[0]}"): describe the change, not who made it or how`,
      ];
    }
  }
  return [];
}

function checklistProblems(lines, items) {
  const present = new Set(checklistItems(lines));
  return items
    .filter((item) => !present.has(item))
    .map((item) => `its checklist is missing the item "${item}"`);
}

function field(line) {
  const text = line.replace(LIST_MARKER, "").replace(EMPHASIS, "");
  const colon = text.indexOf(":");
  if (colon === -1) return null;
  const label = text.slice(0, colon);
  const paren = label.indexOf("(");
  const name = paren === -1 ? label : label.slice(0, paren);
  return { key: normalize(name).toLowerCase(), rest: text.slice(colon + 1) };
}

function templateFields(lines) {
  const code = inCode(lines);
  return lines.flatMap((line, i) => {
    const found = code[i] ? null : field(line);
    if (found === null || hasText(found.rest)) return [];
    return [
      { key: found.key, label: normalize(line.replace(LIST_MARKER, "")) },
    ];
  });
}

function answers(lines, fields) {
  const keys = new Set(fields.map(({ key }) => key));
  const code = inCode(lines);
  const free = [];
  const given = new Map();
  let current = free;
  for (const [i, line] of lines.entries()) {
    const found = code[i] || keys.size === 0 ? null : field(line);
    if (found !== null && keys.has(found.key)) {
      current = given.get(found.key) ?? [];
      given.set(found.key, current);
      current.push(found.rest);
    } else {
      current.push(line);
    }
  }
  return { free, given };
}

function said(lines) {
  return normalize(
    lines
      .filter(hasText)
      .map((line) => line.replace(LIST_MARKER, ""))
      .join(" "),
  );
}

function doorProblem(text) {
  const ways = new Set(
    [...text.matchAll(DOORS)].map((door) => door[1].toLowerCase()),
  );
  if (ways.size === 0) return "does not say one-way or two-way";
  if (ways.size > 1) return "says both one-way and two-way";
  if (ways.has("two")) return null;
  const rest = normalize(
    text.replace(DOORS, " ").replace(DOOR_WORD, " ").replace(PUNCTUATION, " "),
  );
  return rest === "" || NON_ANSWER.test(rest)
    ? "says one-way but not what is irreversible"
    : null;
}

function ratingProblem(text) {
  const ratings = new Set(
    [...text.matchAll(RATINGS)].map((rating) => rating[0].toLowerCase()),
  );
  if (ratings.size === 0)
    return "does not rate the risk small, medium or large";
  return ratings.size > 1
    ? "names more than one of small, medium or large"
    : null;
}

const ANSWER_RULES = new Map([
  ["one-way or two-way", doorProblem],
  ["rating", ratingProblem],
]);

function answerProblem(lines, rule, label) {
  const after = label === undefined ? "" : ` after "${label}"`;
  if (!lines.some(hasText)) return `has nothing${after}`;
  const text = said(lines);
  if (NON_ANSWER.test(text)) return `only says "${text}"${after}`;
  return rule === undefined ? null : rule(text);
}

function fieldProblems(given, fields) {
  return fields.map(({ key, label }) => {
    const lines = given.get(key);
    if (lines === undefined) return `has no "${label}" line`;
    return answerProblem(lines, ANSWER_RULES.get(key), label);
  });
}

function textProblems(lines, { text: templateText, fields }) {
  const text = normalize(lines.join("\n"));
  if (text === "") return ["is empty"];
  if (text === templateText) return ["is still the template's text"];
  const { free, given } = answers(lines, fields);
  const values = [free, ...given.values()];
  if (!values.some((value) => value.some(hasText))) return ["has no text"];
  if (fields.length === 0) return [answerProblem(free)];
  return fieldProblems(given, fields);
}

function templateSections(template) {
  return [...sections(template)].map(([name, lines]) => {
    const items = checklistItems(lines);
    return {
      name,
      items,
      text: normalize(lines.join("\n")),
      fields: items.length > 0 ? [] : templateFields(lines),
    };
  });
}

export function bodyProblems(body, template) {
  const given = sections(body);
  const problems = templateSections(template).flatMap((section) => {
    const lines = given.get(section.name);
    if (lines === undefined) {
      return [`it has no \`## ${section.name}\` section`];
    }
    if (section.items.length > 0) {
      return [
        ...checklistProblems(lines, section.items),
        ...strayChecklistText(lines, section.name),
      ];
    }
    return textProblems(lines, section)
      .filter((problem) => problem !== null)
      .map((problem) => `its \`## ${section.name}\` section ${problem}`);
  });
  return [...problems, ...firstPersonProblems(body)];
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
