import assert from "node:assert/strict";
import { test } from "node:test";

import { findComments } from "./check-comments.mjs";

const FIXTURES = [
  {
    path: "api/internal/a/a.go",
    text: [
      "package a",
      "",
      "//go:generate go run gen.go",
      "//nolint:gosec,noctx",
      "// Hello explains itself",
      'const url = "https://example.com/*x*/"',
      "const raw = `// not a comment`",
      "const r = '\"'",
      "func f() {} /* trailing */",
      "//nolint:gosec // with a reason",
    ],
    found: [5, 9, 10],
  },
  {
    path: "web/src/a.tsx",
    text: [
      "/** @type {import('x').Y} */",
      "const re = /\\/\\/ not/;",
      "const t = `// ${'/* no */'}`;",
      "// eslint-disable-next-line no-console",
      "export const A = () => <p>Visit https://example.com // still text</p>;",
      "export const B = 1; // trailing",
      "/* block */",
      "/** Docs. */",
      "export const C = () => <p>{/* jsx comment */}</p>;",
    ],
    found: [6, 7, 8, 9],
  },
  {
    path: "web/src/app/globals.css",
    text: ['a { content: "/* no */"; }', "/* yes */"],
    found: [2],
  },
  {
    path: "web/tsconfig.json",
    text: ["{", '  "a": "// no",', "  // yes", '  "b": 1 /* yes */', "}"],
    found: [3, 4],
  },
  {
    path: "api/migrations/00001_a.sql",
    text: [
      "-- +goose Up",
      "-- +goose StatementBegin",
      "-- squawk-ignore ban-drop-column",
      "-- migration: contract",
      "SELECT '--', \"--x\", $$ -- body $$, $fn$ /* x */ $fn$;",
      "SELECT 1; -- yes",
      "/* yes /* nested */ still */",
      "-- squawk-ignore ban-drop-column because",
    ],
    found: [6, 7, 8],
  },
  {
    path: ".github/workflows/x.yml",
    text: [
      "# yaml-language-server: $schema=https://json.schemastore.org/github-workflow.json",
      "on: push # yes",
      "jobs:",
      "  a:",
      "    steps:",
      "      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1",
      "      - uses: actions/checkout@v7 # v7.0.1",
      "      - name: 'a # b'",
      '        env: { A: "#x" }',
      "        run: |",
      '          echo "#" $# "${#A}" ${A#x}',
      "          # yes",
      "          jq '.a | \"### Title\"'",
      "      - with:",
      "          filters: |",
      "            # data, not a comment",
      "      - run: |",
      "          cat <<EOF > out.txt",
      "          # inside the heredoc",
      "          EOF",
      "          # yes",
    ],
    found: [2, 7, 12, 21],
  },
  {
    path: "config/x.yml",
    text: ["a: 1", "b: http://example.com/#anchor", "# yes"],
    found: [3],
  },
  {
    path: ".github/scripts/x.sh",
    text: [
      "#!/usr/bin/env bash",
      "echo \"# no\" '# no' $# ${#a} ${a#b} a#b",
      "cat <<'EOF'",
      "# heading in a heredoc",
      "EOF",
      'x="$(echo "#")" # yes',
      "  # yes",
    ],
    found: [6, 7],
  },
  {
    path: ".claude/skills/a/scripts/tool",
    text: ["#!/usr/bin/env bash", "echo hi # yes"],
    found: [2],
  },
  {
    path: ".github/scripts/x.py",
    text: [
      "#!/usr/bin/env python3",
      '"""Module docstring # not a separate comment."""',
      "x = '#' + \"#\" # yes",
      "y = '''",
      "# inside a string",
      "'''",
      "class A:",
      "    r'''Class docstring.",
      "    '''",
      "    def f(",
      "        self,",
      "    ) -> str:",
      "        'Function docstring.'",
      "        return (",
      '            "not a statement"',
      "        )",
      "",
      "async def g(): pass",
      '"".join(["a"])',
      "z = 1 + \\",
      '    "continued"',
    ],
    found: [2, 3, 8, 13],
  },
  {
    path: ".squawk.toml",
    text: ["a = '#' # yes", 'b = "\\"#"'],
    found: [1],
  },
  {
    path: "api/Dockerfile",
    text: ["# yes", 'RUN echo "#"', "  # yes"],
    found: [1, 3],
  },
  {
    path: "api/Dockerfile.worker",
    text: [
      "# syntax=docker/dockerfile:1",
      "# escape=`",
      "# yes",
      "FROM scratch",
      "# syntax=docker/dockerfile:1",
    ],
    found: [3, 5],
  },
  {
    path: "web/Dockerfile",
    text: ["FROM scratch", "# escape=`"],
    found: [2],
  },
  {
    path: ".gitignore",
    text: ["# yes", "/api/bin/", "  # yes", "a#b", "\\#literal"],
    found: [1, 3],
  },
  {
    path: "api/.dockerignore",
    text: ["bin", "# yes"],
    found: [2],
  },
  {
    path: "web/.prettierignore",
    text: ["# yes", ".next"],
    found: [1],
  },
  {
    path: ".gitattributes",
    text: ["*.go text eol=lf", "# yes"],
    found: [2],
  },
  {
    path: ".github/CODEOWNERS",
    text: ["# yes", "* @owner"],
    found: [1],
  },
  {
    path: "api/.env.example",
    text: ["# yes", "DATABASE_URL=postgres://x/y#z"],
    found: [1],
  },
  {
    path: ".editorconfig",
    text: ["root = true", "# yes", "; yes", "[*.md]", "indent_style = space"],
    found: [2, 3],
  },
  {
    path: "Makefile",
    text: [
      "X ?= 1 # yes",
      "help: ## List targets",
      "\t@awk 'BEGIN {FS = \":.*## \"}' $(MAKEFILE_LIST)",
      "\techo hi # yes",
      "## yes",
    ],
    found: [1, 4, 5],
  },
  {
    path: "api/internal/httpapi/v1/api.gen.go",
    text: ["// Code generated by oapi-codegen. DO NOT EDIT."],
    found: [],
  },
  {
    path: ".github/dependabot.yml",
    text: ["# kept by the owner"],
    found: [],
  },
  {
    path: "README.md",
    text: ["# Title"],
    found: [],
  },
];

for (const fixture of FIXTURES) {
  test(fixture.path, () => {
    const lines = findComments(
      fixture.path,
      fixture.text.join("\n") + "\n",
    ).map((comment) => comment.line);
    assert.deepEqual(lines, fixture.found);
  });
}
