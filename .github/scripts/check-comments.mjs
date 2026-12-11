#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { basename, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..", "..");

function loadTypeScript() {
  try {
    return createRequire(join(ROOT, "web", "package.json"))("typescript");
  } catch (error) {
    if (error.code !== "MODULE_NOT_FOUND") throw error;
    console.error("TypeScript is not installed: run `make install` first.");
    process.exit(1);
  }
}

const ts = loadTypeScript();

export const EXCEPTED_FILES = new Set([
  "api/internal/httpapi/v1/api.gen.go",
  "web/src/lib/api/v1.d.ts",
  "web/pnpm-lock.yaml",
  "pnpm-lock.yaml",
  ".github/workflows/dependabot-auto-merge.yml",
  ".github/dependabot.yml",
]);

const SHEBANG = /^#!/;

const ALLOWED = {
  go: [/^\/\/go:(generate|build|embed) /, /^\/\/nolint:[\w-]+(,[\w-]+)*$/],
  script: [
    /^\/\/ eslint-disable(-next-line|-line)?( |$)/,
    /^\/\* eslint-disable(-next-line|-line)?( [^\n]*)? \*\/$/,
    /^\/\*\* @type \{[^\n]*\} \*\/$/,
  ],
  sql: [
    /^-- \+goose [A-Za-z]+( [A-Za-z]+)?$/,
    /^-- squawk-ignore [\w-]+$/,
    /^-- migration: contract$/,
  ],
  yaml: [/^# yaml-language-server: \$schema=\S+$/],
  css: [],
  jsonc: [],
  python: [],
  shell: [],
  toml: [],
  dockerfile: [],
  makefile: [],
  lines: [],
};

const LINE_COMMENT_FILES = new Map([
  [".gitignore", /^\s*#/],
  [".dockerignore", /^\s*#/],
  [".prettierignore", /^\s*#/],
  [".gitattributes", /^\s*#/],
  [".env.example", /^\s*#/],
  ["CODEOWNERS", /^\s*#/],
  [".editorconfig", /^\s*[#;]/],
]);

const DOCKERFILE_PARSER_DIRECTIVE = /^#\s*(syntax|escape)\s*=\s*\S+\s*$/i;

const PINNED_ACTION_VERSION =
  /^\s*(- )?uses: [\w.-]+\/[\w./-]+@[0-9a-f]{40} # v\d+(\.\d+)*$/;
const MAKE_TARGET_DESCRIPTION = /^[A-Za-z_-]+:[^=#]*## \S/;

export function languageOf(path, text) {
  const name = basename(path);
  if (name === "Makefile") return "makefile";
  if (LINE_COMMENT_FILES.has(name)) return "lines";
  if (name === "Dockerfile" || name.startsWith("Dockerfile.")) {
    return "dockerfile";
  }
  if (/^tsconfig(\.[\w-]+)?\.json$/.test(name)) return "jsonc";
  const ext = name.includes(".") ? name.slice(name.lastIndexOf(".")) : "";
  switch (ext) {
    case ".go":
      return "go";
    case ".ts":
    case ".tsx":
    case ".mts":
    case ".cts":
    case ".js":
    case ".jsx":
    case ".mjs":
    case ".cjs":
      return "script";
    case ".css":
      return "css";
    case ".sql":
      return "sql";
    case ".yml":
    case ".yaml":
      return "yaml";
    case ".sh":
    case ".bash":
      return "shell";
    case ".py":
      return "python";
    case ".toml":
      return "toml";
    case "":
      return /^#!.*\b(ba)?sh\b/.test(text) ? "shell" : null;
    default:
      return null;
  }
}

function lineAt(text, index) {
  let line = 1;
  for (let i = 0; i < index; i++) {
    if (text.charCodeAt(i) === 10) line++;
  }
  return line;
}

function quoted(text, i, quote, escapes) {
  let j = i + 1;
  while (j < text.length && text[j] !== quote) {
    j += escapes && text[j] === "\\" ? 2 : 1;
  }
  return j + 1;
}

function cLike(text, { lineComment, nestedBlocks, quotes, raw }) {
  const found = [];
  let i = 0;
  while (i < text.length) {
    const c = text[i];
    if (quotes.includes(c)) {
      i = quoted(text, i, c, true);
    } else if (raw && c === raw) {
      i = quoted(text, i, c, false);
    } else if (lineComment && text.startsWith(lineComment, i)) {
      const end = text.indexOf("\n", i);
      const stop = end === -1 ? text.length : end;
      found.push({ index: i, text: text.slice(i, stop) });
      i = stop;
    } else if (text.startsWith("/*", i)) {
      let depth = 1;
      let j = i + 2;
      while (j < text.length && depth > 0) {
        if (nestedBlocks && text.startsWith("/*", j)) {
          depth++;
          j += 2;
        } else if (text.startsWith("*/", j)) {
          depth--;
          j += 2;
        } else {
          j++;
        }
      }
      found.push({ index: i, text: text.slice(i, j) });
      i = j;
    } else {
      i++;
    }
  }
  return found;
}

function sqlComments(text) {
  const found = [];
  let i = 0;
  while (i < text.length) {
    const c = text[i];
    const dollar =
      c === "$" ? /^\$([A-Za-z_]\w*)?\$/.exec(text.slice(i)) : null;
    if (c === "'" || c === '"') {
      i = quoted(text, i, c, false);
    } else if (dollar) {
      const close = text.indexOf(dollar[0], i + dollar[0].length);
      i = close === -1 ? text.length : close + dollar[0].length;
    } else if (text.startsWith("--", i)) {
      const end = text.indexOf("\n", i);
      const stop = end === -1 ? text.length : end;
      found.push({ index: i, text: text.slice(i, stop).trimEnd() });
      i = stop;
    } else if (text.startsWith("/*", i)) {
      const block = cLike(text.slice(i), {
        lineComment: null,
        nestedBlocks: true,
        quotes: [],
      })[0];
      found.push({ index: i, text: block.text });
      i += block.text.length;
    } else {
      i++;
    }
  }
  return found;
}

function scriptComments(path, text) {
  const kind = /\.[jt]sx$/.test(path) ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const source = ts.createSourceFile(
    path,
    text,
    ts.ScriptTarget.Latest,
    true,
    kind,
  );
  const ranges = new Map();
  const collect = (list) => {
    for (const range of list ?? []) ranges.set(range.pos, range);
  };
  const visit = (node) => {
    if (
      node.kind >= ts.SyntaxKind.FirstJSDocNode &&
      node.kind <= ts.SyntaxKind.LastJSDocNode
    ) {
      return;
    }
    const children = node.getChildren(source);
    if (children.length > 0) {
      children.forEach(visit);
      return;
    }
    if (
      node.kind === ts.SyntaxKind.JsxText ||
      node.kind === ts.SyntaxKind.JsxTextAllWhiteSpaces
    ) {
      return;
    }
    collect(ts.getLeadingCommentRanges(text, node.getFullStart()));
    collect(ts.getTrailingCommentRanges(text, node.getFullStart()));
  };
  visit(source);
  return [...ranges.values()]
    .sort((a, b) => a.pos - b.pos)
    .map((range) => ({
      index: range.pos,
      text: text.slice(range.pos, range.end),
    }));
}

const PYTHON_STRING = /[rRuUbBfF]{0,2}("""|'''|"|')/y;
const PYTHON_STATEMENT_END = /[ \t]*(#|\r?\n|$)/y;

function pythonComments(text) {
  const found = [];
  let depth = 0;
  let statementStart = true;
  let i = 0;
  while (i < text.length) {
    const c = text[i];
    PYTHON_STRING.lastIndex = i;
    const string = /\w/.test(text[i - 1] ?? "")
      ? null
      : PYTHON_STRING.exec(text);
    if (string) {
      const quote = string[1];
      let j = i + string[0].length;
      while (j < text.length && !text.startsWith(quote, j)) {
        if (quote.length === 1 && text[j] === "\n") break;
        j += text[j] === "\\" ? 2 : 1;
      }
      const end = Math.min(j + quote.length, text.length);
      PYTHON_STATEMENT_END.lastIndex = end;
      if (statementStart && depth === 0 && PYTHON_STATEMENT_END.test(text)) {
        found.push({ index: i, text: text.slice(i, end) });
      }
      statementStart = false;
      i = end;
    } else if (c === "#") {
      const end = text.indexOf("\n", i);
      const stop = end === -1 ? text.length : end;
      found.push({ index: i, text: text.slice(i, stop) });
      i = stop;
    } else if (c === "\\") {
      i += 2;
    } else if (c === "\n" || (c === ";" && depth === 0)) {
      if (depth === 0) statementStart = true;
      i++;
    } else if (c === " " || c === "\t" || c === "\r") {
      i++;
    } else {
      if ("([{".includes(c)) depth++;
      if (")]}".includes(c)) depth = Math.max(0, depth - 1);
      statementStart = false;
      i++;
    }
  }
  return found;
}

function tomlComments(text) {
  const found = [];
  let i = 0;
  while (i < text.length) {
    const c = text[i];
    if (c === '"' || c === "'") {
      const triple = c.repeat(3);
      const escapes = c !== "'";
      if (text.startsWith(triple, i)) {
        let j = i + 3;
        while (j < text.length && !text.startsWith(triple, j)) {
          j += escapes && text[j] === "\\" ? 2 : 1;
        }
        i = j + 3;
      } else {
        i = quoted(text, i, c, escapes);
      }
    } else if (c === "#") {
      const end = text.indexOf("\n", i);
      const stop = end === -1 ? text.length : end;
      found.push({ index: i, text: text.slice(i, stop) });
      i = stop;
    } else {
      i++;
    }
  }
  return found;
}

const WORD_BREAK = new Set([" ", "\t", "\n", ";", "|", "&", "(", ")"]);

function shellComments(text) {
  const found = [];
  const heredocs = [];
  let i = 0;
  const skipDouble = (start) => {
    let j = start + 1;
    while (j < text.length && text[j] !== '"') {
      if (text[j] === "\\") {
        j += 2;
      } else if (text.startsWith("$(", j)) {
        j = skipSubstitution(j + 2);
      } else {
        j++;
      }
    }
    return j + 1;
  };
  const skipSubstitution = (start) => {
    let depth = 1;
    let j = start;
    while (j < text.length && depth > 0) {
      const c = text[j];
      if (c === "'") j = quoted(text, j, "'", false);
      else if (c === '"') j = skipDouble(j);
      else if (c === "\\") j += 2;
      else {
        if (c === "(") depth++;
        if (c === ")") depth--;
        j++;
      }
    }
    return j;
  };
  while (i < text.length) {
    const c = text[i];
    if (c === "\n" && heredocs.length > 0) {
      let j = i + 1;
      while (heredocs.length > 0 && j < text.length) {
        const { word, tabs } = heredocs[0];
        const end = text.indexOf("\n", j);
        const stop = end === -1 ? text.length : end;
        const line = text.slice(j, stop);
        if ((tabs ? line.replace(/^\t+/, "") : line) === word) {
          heredocs.shift();
        }
        j = stop + 1;
      }
      i = j;
      continue;
    }
    const heredoc = /^<<(-?)\s*(['"]?)([A-Za-z_]\w*)\2/.exec(text.slice(i));
    if (heredoc && text[i + 2] !== "<") {
      heredocs.push({ word: heredoc[3], tabs: heredoc[1] === "-" });
      i += heredoc[0].length;
    } else if (c === "\\") {
      i += 2;
    } else if (c === "'") {
      i = quoted(text, i, "'", text[i - 1] === "$");
    } else if (c === '"') {
      i = skipDouble(i);
    } else if (c === "`") {
      i = quoted(text, i, "`", true);
    } else if (c === "#" && (i === 0 || WORD_BREAK.has(text[i - 1]))) {
      const end = text.indexOf("\n", i);
      const stop = end === -1 ? text.length : end;
      found.push({ index: i, text: text.slice(i, stop) });
      i = stop;
    } else {
      i++;
    }
  }
  return found;
}

function indentOf(line) {
  return line.length - line.trimStart().length;
}

function yamlLineComment(line) {
  let quote = null;
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (quote === "'") {
      if (c === "'" && line[i + 1] === "'") i++;
      else if (c === "'") quote = null;
    } else if (quote === '"') {
      if (c === "\\") i++;
      else if (c === '"') quote = null;
    } else if (
      (c === "'" || c === '"') &&
      (i === 0 || /[\s:[{,-]/.test(line[i - 1]))
    ) {
      quote = c;
    } else if (c === "#" && (i === 0 || /\s/.test(line[i - 1]))) {
      return i;
    }
  }
  return -1;
}

function runBlockComments(block) {
  const indent = Math.min(
    ...block.lines
      .filter((entry) => entry.line.trim() !== "")
      .map((entry) => indentOf(entry.line)),
  );
  const body = block.lines.map((entry) => entry.line.slice(indent)).join("\n");
  return shellComments(body).map((comment) => {
    const row = body.slice(0, comment.index).split("\n").length - 1;
    const column =
      comment.index - body.lastIndexOf("\n", comment.index - 1) - 1;
    return {
      index: block.lines[row].start + indent + column,
      text: comment.text,
    };
  });
}

function yamlComments(text) {
  const found = [];
  const lines = text.split("\n");
  let offset = 0;
  let block = null;
  for (const line of lines) {
    const start = offset;
    offset += line.length + 1;
    if (block !== null) {
      if (line.trim() === "" || indentOf(line) > block.indent) {
        if (block.shell) {
          block.lines.push({ start, line });
        }
        continue;
      }
      if (block.shell) found.push(...runBlockComments(block));
      block = null;
    }
    const at = yamlLineComment(line);
    if (at !== -1) {
      found.push({ index: start + at, text: line.slice(at) });
    }
    const content = (at === -1 ? line : line.slice(0, at)).trimEnd();
    if (/(^|[\s:-])[|>][+-]?\d?$/.test(content)) {
      block = {
        indent: indentOf(line),
        shell: /^\s*(- )?run: *[|>]/.test(content),
        lines: [],
      };
    }
  }
  if (block?.shell) found.push(...runBlockComments(block));
  return found;
}

function makefileComments(text) {
  const found = [];
  let offset = 0;
  for (const line of text.split("\n")) {
    const start = offset;
    offset += line.length + 1;
    if (line.startsWith("\t")) {
      for (const comment of shellComments(line.slice(1))) {
        found.push({ index: start + 1 + comment.index, text: comment.text });
      }
      continue;
    }
    const at = line.search(/(?<!\\)#/);
    if (at !== -1) {
      found.push({ index: start + at, text: line.slice(at) });
    }
  }
  return found;
}

function dockerfileComments(text) {
  const found = [];
  let offset = 0;
  let directives = true;
  for (const line of text.split("\n")) {
    directives &&= DOCKERFILE_PARSER_DIRECTIVE.test(line);
    if (!directives && /^\s*#/.test(line)) {
      found.push({ index: offset + indentOf(line), text: line.trim() });
    }
    offset += line.length + 1;
  }
  return found;
}

function lineComments(path, text) {
  const pattern = LINE_COMMENT_FILES.get(basename(path));
  const found = [];
  let offset = 0;
  for (const line of text.split("\n")) {
    if (pattern.test(line)) {
      found.push({ index: offset + indentOf(line), text: line.trim() });
    }
    offset += line.length + 1;
  }
  return found;
}

function commentsIn(language, path, text) {
  switch (language) {
    case "go":
      return cLike(text, { lineComment: "//", quotes: ['"', "'"], raw: "`" });
    case "script":
      return scriptComments(path, text);
    case "css":
      return cLike(text, { lineComment: null, quotes: ['"', "'"] });
    case "jsonc":
      return cLike(text, { lineComment: "//", quotes: ['"'] });
    case "sql":
      return sqlComments(text);
    case "python":
      return pythonComments(text);
    case "toml":
      return tomlComments(text);
    case "shell":
      return shellComments(text);
    case "yaml":
      return yamlComments(text);
    case "makefile":
      return makefileComments(text);
    case "dockerfile":
      return dockerfileComments(text);
    case "lines":
      return lineComments(path, text);
    default:
      return [];
  }
}

function allowed(language, path, comment, line) {
  if (comment.index === 0 && SHEBANG.test(comment.text)) {
    return (
      language === "shell" || language === "python" || language === "script"
    );
  }
  if (ALLOWED[language].some((pattern) => pattern.test(comment.text))) {
    return true;
  }
  if (language === "yaml" && path.startsWith(".github/workflows/")) {
    return PINNED_ACTION_VERSION.test(line);
  }
  if (language === "makefile") {
    return MAKE_TARGET_DESCRIPTION.test(line) && comment.text.startsWith("## ");
  }
  return false;
}

export function findComments(path, text) {
  if (EXCEPTED_FILES.has(path)) return [];
  const language = languageOf(path, text);
  if (language === null) return [];
  const lines = text.split("\n");
  return commentsIn(language, path, text)
    .map((comment) => ({ ...comment, line: lineAt(text, comment.index) }))
    .filter(
      (comment) =>
        !allowed(language, path, comment, lines[comment.line - 1] ?? ""),
    )
    .map((comment) => ({ path, line: comment.line, text: comment.text }));
}

function main() {
  const files = execFileSync("git", ["ls-files", "-z"], { cwd: ROOT })
    .toString()
    .split("\0")
    .filter((path) => path !== "" && !path.includes("/testdata/"));
  const problems = files.flatMap((path) =>
    findComments(path, readFileSync(join(ROOT, path), "utf8")),
  );
  for (const problem of problems) {
    console.log(
      `${problem.path}:${problem.line}: ${problem.text.split("\n")[0]}`,
    );
  }
  if (problems.length > 0) {
    console.log(
      `${problems.length} comment(s) found. Only the functional directives in ALLOWED and the files in EXCEPTED_FILES of .github/scripts/check-comments.mjs are allowed.`,
    );
    process.exit(1);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
