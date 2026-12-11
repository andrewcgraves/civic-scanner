import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

import { TEMPLATE_PATH, bodyProblems } from "./check-pr-body.mjs";

const SCRIPT = fileURLToPath(new URL("./check-pr-body.mjs", import.meta.url));
const TEMPLATE = readFileSync(TEMPLATE_PATH, "utf8");
const ITEMS = TEMPLATE.split("\n").filter((line) => line.startsWith("- [ ] "));
const ITEM_TEXTS = ITEMS.map((line) => line.slice("- [ ] ".length));
const BODY_LIMIT = 65536;
const FILLED = TEMPLATE.replace(
  "## Summary\n",
  "## Summary\n\nAdds a CI check for pull request descriptions.\n",
);

function run(args, input) {
  return spawnSync(process.execPath, [SCRIPT, ...args], {
    input,
    encoding: "utf8",
  });
}

function atLimit(prefix, unit) {
  const length = BODY_LIMIT - prefix.length - 1;
  return `${prefix}${unit.repeat(Math.ceil(length / unit.length)).slice(0, length)}x`;
}

test("the template has a summary heading and a checklist", () => {
  assert.match(TEMPLATE, /^## Summary$/m);
  assert.match(TEMPLATE, /^## Checklist$/m);
  assert.ok(ITEMS.length > 0);
});

test("a filled-in template passes", () => {
  assert.deepEqual(bodyProblems(FILLED, TEMPLATE), []);
});

test("ticked checklist items pass", () => {
  const ticked = FILLED.replaceAll("- [ ] ", "- [x] ");
  assert.deepEqual(bodyProblems(ticked, TEMPLATE), []);
});

test("Windows line endings pass", () => {
  assert.deepEqual(bodyProblems(FILLED.replaceAll("\n", "\r\n"), TEMPLATE), []);
});

test("the unchanged template fails on its empty summary", () => {
  assert.deepEqual(bodyProblems(TEMPLATE, TEMPLATE), [
    "its `## Summary` section is empty",
  ]);
});

test("a summary that is only an HTML comment is empty", () => {
  const body = TEMPLATE.replace(
    "## Summary\n",
    "## Summary\n\n<!-- what changed -->\n",
  );
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    "its `## Summary` section is empty",
  ]);
});

test("a summary with no words or numbers fails", () => {
  const summaries = [
    ".",
    "### Web",
    "![screenshot](https://example.com/shot.png)",
    '<img src="https://example.com/shot.png" alt="screenshot">',
    "🤖 Generated with [Claude Code](https://claude.com/claude-code)",
    "-",
    "1.",
    "- [x]",
    "---",
    "​",
    "https://example.com/issues/1",
    "```md\n```",
  ];
  for (const summary of summaries) {
    const body = TEMPLATE.replace("## Summary\n", `## Summary\n\n${summary}\n`);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      ["its `## Summary` section has no text"],
      summary,
    );
  }
});

test("a summary with real text among markup passes", () => {
  const summaries = [
    "- Adds a page.",
    "Fixes [CIV-118](https://linear.app/x/issue/CIV-118).",
    "[CIV-118](https://linear.app/x/issue/CIV-118)",
    "![screenshot](https://example.com/shot.png)\n\nShows the new menu.",
    "Bumps Go to 1.26.\n\n🤖 Generated with [Claude Code](https://claude.com/claude-code)",
    "```sh\nmake ci\n```",
    "42",
  ];
  for (const summary of summaries) {
    const body = TEMPLATE.replace("## Summary\n", `## Summary\n\n${summary}\n`);
    assert.deepEqual(bodyProblems(body, TEMPLATE), [], summary);
  }
});

test("a summary left as the template's placeholder fails", () => {
  const template =
    "## Summary\n\nDescribe the change.\n\n## Checklist\n\n- [ ] Tested.\n";
  assert.deepEqual(bodyProblems(template, template), [
    "its `## Summary` section is still the template's text",
  ]);
  assert.deepEqual(
    bodyProblems(
      template.replace("Describe the change.", "Fixes a typo."),
      template,
    ),
    [],
  );
});

test("a summary under a heading of another level does not count", () => {
  for (const heading of ["# Summary", "### Summary", "Summary"]) {
    const body = FILLED.replace("## Summary", heading);
    assert.deepEqual(bodyProblems(body, TEMPLATE), [
      "it has no `## Summary` section",
    ]);
  }
});

test("a subheading inside the summary keeps its text in the summary", () => {
  const body = TEMPLATE.replace(
    "## Summary\n",
    "## Summary\n\n### Web\n\nAdds a page.\n",
  );
  assert.deepEqual(bodyProblems(body, TEMPLATE), []);
});

test("a heading inside a code block does not end the summary", () => {
  const body = FILLED.replace(
    "## Summary\n",
    "## Summary\n\n```md\n## Checklist\n```\n",
  ).replace(/## Checklist\n\n- \[ \][\s\S]*$/, "");
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    "it has no `## Checklist` section",
  ]);
});

test("a body without the checklist fails", () => {
  const body = "## Summary\n\nAdds a CI check for pull request descriptions.\n";
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    "it has no `## Checklist` section",
  ]);
});

test("a checklist with one item deleted names that item", () => {
  const body = FILLED.replace(`${ITEMS[1]}\n`, "");
  const missing = ITEMS[1].slice("- [ ] ".length);
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    `its checklist is missing the item "${missing}"`,
  ]);
});

test("a checklist with every item deleted names each one", () => {
  const body = ITEMS.reduce(
    (text, item) => text.replace(`${item}\n`, ""),
    FILLED,
  );
  assert.deepEqual(
    bodyProblems(body, TEMPLATE),
    ITEM_TEXTS.map((item) => `its checklist is missing the item "${item}"`),
  );
});

test("a checklist item inside a code block does not count", () => {
  const body = FILLED.replace(`${ITEMS[0]}\n`, "").replace(
    "## Checklist\n",
    `## Checklist\n\n\`\`\`md\n${ITEMS[0]}\n\`\`\`\n`,
  );
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    `its checklist is missing the item "${ITEM_TEXTS[0]}"`,
  ]);
});

test("a checklist item outside the checklist section does not count", () => {
  const body = FILLED.replace(`${ITEMS[0]}\n`, "").replace(
    "## Summary\n",
    `## Summary\n\n${ITEMS[0]}\n`,
  );
  const missing = ITEMS[0].slice("- [ ] ".length);
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    `its checklist is missing the item "${missing}"`,
  ]);
});

test("a worst-case body at GitHub's 65,536-character limit is checked in well under a second", () => {
  const bodies = [
    atLimit("# ", " #"),
    atLimit("## ", " "),
    atLimit("", "<!--"),
    atLimit("## Summary\n\n", "[a]("),
    atLimit("## Summary\n\n", "!["),
    atLimit("## Summary\n\n", "<a"),
    atLimit("## Summary\n\n", "http://"),
    atLimit("## Checklist\n\n- [ ] ", "\u2028 "),
  ];
  for (const body of bodies) {
    assert.equal(body.length, BODY_LIMIT);
    const start = performance.now();
    bodyProblems(body, TEMPLATE);
    const elapsed = performance.now() - start;
    assert.ok(elapsed < 100, `${body.slice(0, 20)}... took ${elapsed} ms`);
  }
});

test("the command reads the body from stdin and exits 0 when it passes", () => {
  const result = run([], FILLED);
  assert.equal(result.status, 0, result.stderr);
});

test("the command reads the body from a file and exits 1 with the reason", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pr-body-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const file = join(dir, "body.md");
  writeFileSync(file, TEMPLATE);
  const result = run([file], "");
  assert.equal(result.status, 1);
  assert.match(result.stderr, /`## Summary` section is empty/);
});

test("the command fails on an empty body", () => {
  const result = run([], "");
  assert.equal(result.status, 1);
  assert.match(result.stderr, /no `## Summary` section/);
  assert.match(result.stderr, /no `## Checklist` section/);
});
