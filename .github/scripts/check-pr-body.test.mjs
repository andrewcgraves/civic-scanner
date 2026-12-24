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
const SECTIONS = [
  "Summary",
  "Door",
  "Verification",
  "Risk",
  "Revert",
  "Checklist",
];
const DOOR = "One-way or two-way:";
const RATING = "Rating (small, medium or large):";
const FACTORS = [
  "Blast radius:",
  "Behavioral complexity:",
  "Potential damage:",
];
const RISK = [
  `${RATING} small`,
  "Blast radius: pull request bodies only.",
  "Behavioral complexity: one script.",
  "Potential damage: a wrong check blocks merges.",
];
const FILLED = [
  ["## Summary\n", "## Summary\n\nAdds a CI check for pull request bodies.\n"],
  [DOOR, `${DOOR} two-way.`],
  ["## Verification\n", "## Verification\n\nRan `make test-pr-body`.\n"],
  [RATING, RISK[0]],
  ...FACTORS.map((factor, i) => [factor, RISK[i + 1]]),
  ["## Revert\n", "## Revert\n\nRevert the merge commit.\n"],
].reduce((body, [from, to]) => body.replace(from, to), TEMPLATE);

function sectionBounds(body, name) {
  const start = body.indexOf(`## ${name}\n`);
  const next = body.indexOf("\n## ", start + 1);
  return [start, next === -1 ? body.length : next + 1];
}

function withSection(name, content, body = FILLED) {
  const [start, end] = sectionBounds(body, name);
  const rest = end === body.length ? "" : `\n${body.slice(end)}`;
  return `${body.slice(0, start)}## ${name}\n\n${content}\n${rest}`;
}

function withoutSection(name, body = FILLED) {
  const [start, end] = sectionBounds(body, name);
  return body.slice(0, start) + body.slice(end);
}

function withRisk(lines) {
  return withSection("Risk", lines.join("\n"));
}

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

test("the template has the summary, door, verification, risk, revert and checklist sections in order", () => {
  const lines = TEMPLATE.split("\n");
  const headings = lines
    .filter((line) => line.startsWith("## "))
    .map((line) => line.slice(3));
  assert.deepEqual(headings, SECTIONS);
  for (const line of [DOOR, RATING, ...FACTORS]) {
    assert.ok(lines.includes(line), line);
  }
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

test("sections in another order pass", () => {
  const blocks = FILLED.trimEnd().split(/\n\n(?=## )/);
  assert.equal(blocks.length, SECTIONS.length);
  const reordered = blocks.reverse().join("\n\n");
  assert.notEqual(reordered, FILLED);
  assert.deepEqual(bodyProblems(reordered, TEMPLATE), []);
});

test("the unchanged template fails on every section it leaves unfilled", () => {
  assert.deepEqual(bodyProblems(TEMPLATE, TEMPLATE), [
    "its `## Summary` section is empty",
    "its `## Door` section is still the template's text",
    "its `## Verification` section is empty",
    "its `## Risk` section is still the template's text",
    "its `## Revert` section is empty",
  ]);
});

test("a body without one of the template's sections names it", () => {
  for (const name of SECTIONS) {
    assert.deepEqual(
      bodyProblems(withoutSection(name), TEMPLATE),
      [`it has no \`## ${name}\` section`],
      name,
    );
  }
});

test("a summary that is only an HTML comment is empty", () => {
  const body = withSection("Summary", "<!-- what changed -->");
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    "its `## Summary` section is empty",
  ]);
});

test("a section with no words or numbers fails", () => {
  const texts = [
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
  for (const name of ["Summary", "Verification", "Revert"]) {
    for (const text of texts) {
      assert.deepEqual(
        bodyProblems(withSection(name, text), TEMPLATE),
        [`its \`## ${name}\` section has no text`],
        `${name}: ${text}`,
      );
    }
  }
});

test("a section with real text among markup passes", () => {
  const texts = [
    "- Adds a page.",
    "Fixes [CIV-118](https://linear.app/x/issue/CIV-118).",
    "[CIV-118](https://linear.app/x/issue/CIV-118)",
    "![screenshot](https://example.com/shot.png)\n\nShows the new menu.",
    "Bumps Go to 1.26.\n\n🤖 Generated with [Claude Code](https://claude.com/claude-code)",
    "```sh\nmake ci\n```",
    "42",
  ];
  for (const name of ["Summary", "Verification", "Revert"]) {
    for (const text of texts) {
      assert.deepEqual(
        bodyProblems(withSection(name, text), TEMPLATE),
        [],
        `${name}: ${text}`,
      );
    }
  }
});

test("a section that only says N/A or none fails", () => {
  const answers = [
    ["N/A", "N/A"],
    ["n/a.", "n/a."],
    ["NA", "NA"],
    ["None", "None"],
    ["- none", "none"],
    ["TBD", "TBD"],
  ];
  for (const [text, said] of answers) {
    assert.deepEqual(
      bodyProblems(withSection("Revert", text), TEMPLATE),
      [`its \`## Revert\` section only says "${said}"`],
      text,
    );
  }
  assert.deepEqual(
    bodyProblems(
      withSection("Revert", "N/A beyond reverting the merge commit."),
      TEMPLATE,
    ),
    [],
  );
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

test("a section under a heading of another level does not count", () => {
  for (const heading of ["# Summary", "### Summary", "Summary"]) {
    const body = FILLED.replace("## Summary", heading);
    assert.deepEqual(bodyProblems(body, TEMPLATE), [
      "it has no `## Summary` section",
    ]);
  }
});

test("a subheading inside the summary keeps its text in the summary", () => {
  const body = withSection("Summary", "### Web\n\nAdds a page.");
  assert.deepEqual(bodyProblems(body, TEMPLATE), []);
});

test("a heading inside a code block does not end the summary", () => {
  const body = withSection(
    "Summary",
    "```md\n## Checklist\n```\n\nAdds a page.",
    withoutSection("Checklist"),
  );
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    "it has no `## Checklist` section",
  ]);
});

test("a verification that is only images fails and one with text passes", () => {
  const image = "![before](https://example.com/a.png)";
  assert.deepEqual(
    bodyProblems(withSection("Verification", `${image}\n${image}`), TEMPLATE),
    ["its `## Verification` section has no text"],
  );
  assert.deepEqual(
    bodyProblems(
      withSection("Verification", `Opened /meetings on a phone.\n\n${image}`),
      TEMPLATE,
    ),
    [],
  );
});

test("a door that says one-way or two-way in any common spelling passes", () => {
  const answers = [
    "two-way",
    "Two way.",
    "TWO-WAY door",
    "one-way: drops the `agenda_items.raw` column.",
    "One way, deletes the stored PDFs.",
    "ONE-WAY door. Sends the launch email.",
  ];
  for (const answer of answers) {
    const body = withSection("Door", `${DOOR} ${answer}`);
    assert.deepEqual(bodyProblems(body, TEMPLATE), [], answer);
  }
});

test("a door answer may continue on the next line", () => {
  const body = withSection("Door", `${DOOR}\nOne-way: drops a column.`);
  assert.deepEqual(bodyProblems(body, TEMPLATE), []);
});

test("a door that does not say one-way or two-way fails", () => {
  for (const answer of ["reversible", "oneway", "two-ways", "no door"]) {
    const body = withSection("Door", `${DOOR} ${answer}`);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      ["its `## Door` section does not say one-way or two-way"],
      answer,
    );
  }
});

test("a one-way door that does not say what is irreversible fails", () => {
  for (const answer of ["one-way", "One way door.", "**One-way**"]) {
    const body = withSection("Door", `${DOOR} ${answer}`);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      ["its `## Door` section says one-way but not what is irreversible"],
      answer,
    );
  }
});

test("a one-way door explained only by a placeholder fails", () => {
  for (const answer of ["one-way n/a", "one-way (TBD)", "One-way: none."]) {
    const body = withSection("Door", `${DOOR} ${answer}`);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      ["its `## Door` section says one-way but not what is irreversible"],
      answer,
    );
  }
});

test("a door that names both one-way and two-way fails", () => {
  for (const answer of ["one-way or two-way", "Two-way, not one-way."]) {
    const body = withSection("Door", `${DOOR} ${answer}`);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      ["its `## Door` section says both one-way and two-way"],
      answer,
    );
  }
});

test("a door without the template's line names the line", () => {
  const body = withSection("Door", "Two-way.");
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    `its \`## Door\` section has no "${DOOR}" line`,
  ]);
});

test("a risk rated small, medium or large in any case passes", () => {
  const ratings = ["small", "Medium", "LARGE.", "medium: touches the worker"];
  for (const rating of ratings) {
    const body = withRisk([`${RATING} ${rating}`, ...RISK.slice(1)]);
    assert.deepEqual(bodyProblems(body, TEMPLATE), [], rating);
  }
});

test("a risk without a small, medium or large rating fails", () => {
  for (const rating of ["low", "smallish", "3/5"]) {
    const body = withRisk([`${RATING} ${rating}`, ...RISK.slice(1)]);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      ["its `## Risk` section does not rate the risk small, medium or large"],
      rating,
    );
  }
});

test("a risk that names more than one rating fails", () => {
  for (const rating of ["small/medium/large", "small, medium or large"]) {
    const body = withRisk([`${RATING} ${rating}`, ...RISK.slice(1)]);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      ["its `## Risk` section names more than one of small, medium or large"],
      rating,
    );
  }
});

test("a risk without one of its factors names the factor", () => {
  for (const [i, factor] of FACTORS.entries()) {
    const body = withRisk(RISK.filter((_, j) => j !== i + 1));
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      [`its \`## Risk\` section has no "${factor}" line`],
      factor,
    );
  }
});

test("a risk factor with nothing after it names the factor", () => {
  for (const [i, factor] of FACTORS.entries()) {
    const body = withRisk(RISK.map((line, j) => (j === i + 1 ? factor : line)));
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      [`its \`## Risk\` section has nothing after "${factor}"`],
      factor,
    );
  }
});

test("a risk factor that only says N/A fails", () => {
  const body = withRisk([...RISK.slice(0, 3), "Potential damage: N/A"]);
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    'its `## Risk` section only says "N/A" after "Potential damage:"',
  ]);
});

test("risk lines may be a list, bold, short-labelled or answered on the next line", () => {
  const body = withRisk([
    "- **Rating:** medium",
    "- **Blast radius:** the worker.",
    "- behavioral complexity:",
    "  a new retry loop.",
    "- Potential damage: duplicate rows until the next run.",
  ]);
  assert.deepEqual(bodyProblems(body, TEMPLATE), []);
});

test("a risk line inside a code block does not count", () => {
  const body = withRisk([
    ...RISK.slice(0, 3),
    "```",
    "Potential damage: none here.",
    "```",
  ]);
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    'its `## Risk` section has no "Potential damage:" line',
  ]);
});

test("a checklist with one item deleted names that item", () => {
  const body = FILLED.replace(`${ITEMS[1]}\n`, "");
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    `its checklist is missing the item "${ITEM_TEXTS[1]}"`,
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
  const body = withSection(
    "Summary",
    ITEMS[0],
    FILLED.replace(`${ITEMS[0]}\n`, ""),
  );
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    `its checklist is missing the item "${ITEM_TEXTS[0]}"`,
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
    atLimit("## Checklist\n\n- [ ] ", "  "),
    atLimit(`## Door\n\n${DOOR} `, "one-"),
    atLimit(`## Door\n\n${DOOR} one-way`, " door"),
    atLimit("## Risk\n\nRating ", "("),
    atLimit("## Risk\n\n", "Rating:\n"),
    atLimit("## Risk\n\nBlast radius: ", "n/a "),
    atLimit("## Revert\n\n", "*_"),
  ];
  for (const body of bodies) {
    assert.equal(body.length, BODY_LIMIT);
    const start = performance.now();
    bodyProblems(body, TEMPLATE);
    const elapsed = performance.now() - start;
    assert.ok(elapsed < 500, `${body.slice(0, 20)}... took ${elapsed} ms`);
  }
});

test("text after the checklist items fails", () => {
  const body = FILLED.replace(
    `${ITEMS.at(-1)}\n`,
    `${ITEMS.at(-1)}\n\nCreate the flag in PostHog before merging.\n`,
  );
  assert.deepEqual(bodyProblems(body, TEMPLATE), [
    "its `## Checklist` section has text that is not a checklist item",
  ]);
});

test("attribution lines and a session link after the checklist pass", () => {
  const endings = [
    "🤖 Generated with [Claude Code](https://claude.com/claude-code)",
    "https://claude.ai/code/session_01\n\n---\n_Generated by [Claude Code](https://claude.ai/code)_",
  ];
  for (const ending of endings) {
    const body = `${FILLED.trimEnd()}\n\n${ending}\n`;
    assert.deepEqual(bodyProblems(body, TEMPLATE), [], ending);
  }
});

test("a body that speaks in the first person fails and quotes the word", () => {
  const cases = [
    ["Not run: I could not start Docker.", "I"],
    ["I've left the integration tests to CI.", "I've"],
    ["It failed in my environment.", "my"],
    ["My run of the tests passed.", "My"],
    ["The tests failed for me under load.", "me"],
    ["I’m leaving this for CI.", "I’m"],
  ];
  for (const [text, word] of cases) {
    const body = withSection("Verification", text);
    assert.deepEqual(
      bodyProblems(body, TEMPLATE),
      [
        `it speaks in the first person ("${word}"): describe the change, not who made it or how`,
      ],
      text,
    );
  }
});

test("first-person words inside code, links, comments or other words pass", () => {
  const texts = [
    "Ran `make I=1 my-target`.",
    "```\nI ran this by hand\n```",
    "<!-- I wrote this -->Ran the checks.",
    "See https://example.com/I/my/me for the Item, Mysql and Meeting notes.",
    "Phase IV, iOS, MI-5 and James' notes.",
  ];
  for (const text of texts) {
    const body = withSection("Verification", text);
    assert.deepEqual(bodyProblems(body, TEMPLATE), [], text);
  }
});

test("the command reads the body from stdin and exits 0 when it passes", () => {
  const result = run([], FILLED);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /follows the template/);
});

test("the command reads the body from a file and exits 1 with the reason", (t) => {
  const dir = mkdtempSync(join(tmpdir(), "pr-body-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const file = join(dir, "body.md");
  writeFileSync(file, TEMPLATE);
  const result = run([file], "");
  assert.equal(result.status, 1);
  assert.match(result.stderr, /`## Summary` section is empty/);
  assert.match(result.stderr, /`## Door` section is still the template's text/);
});

test("the command exits 1 and names the section for each rule", () => {
  const cases = [
    [withoutSection("Revert"), /no `## Revert` section/],
    [
      withSection("Door", `${DOOR} maybe`),
      /`## Door` section does not say one-way or two-way/,
    ],
    [
      withSection("Door", `${DOOR} one-way`),
      /`## Door` section says one-way but not what is irreversible/,
    ],
    [
      withRisk([`${RATING} low`, ...RISK.slice(1)]),
      /`## Risk` section does not rate the risk small, medium or large/,
    ],
    [
      withRisk(RISK.slice(0, 3)),
      /`## Risk` section has no "Potential damage:" line/,
    ],
    [
      withSection("Verification", "![shot](https://example.com/a.png)"),
      /`## Verification` section has no text/,
    ],
    [withSection("Revert", "N/A"), /`## Revert` section only says "N\/A"/],
  ];
  for (const [body, message] of cases) {
    const result = run([], body);
    assert.equal(result.status, 1, String(message));
    assert.match(result.stderr, message);
  }
});

test("the command fails on an empty body", () => {
  const result = run([], "");
  assert.equal(result.status, 1);
  for (const name of SECTIONS) {
    assert.match(result.stderr, new RegExp(`no \`## ${name}\` section`));
  }
});
