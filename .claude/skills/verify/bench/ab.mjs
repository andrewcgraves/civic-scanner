#!/usr/bin/env node
import { spawn, spawnSync } from "node:child_process";
import { appendFileSync, cpSync, existsSync, mkdirSync, openSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { loadPlaywright, option } from "../scripts/tools.mjs";
import { TASKS, beatsShown, observePage } from "./tasks.mjs";

const HERE = dirname(fileURLToPath(import.meta.url));
const REPO = join(HERE, "..", "..", "..", "..");
const RESULTS = join(homedir(), ".cache", "civic-verify", "ab");
const SKILL = ".claude/skills/verify";
const OBSERVE_MS = 150;
const EXPLORE_ACTIONS = 12;
const ARMS = ["script", "script-cold", "mcp", "hybrid", "final-mcp", "final-cli"];
const MCP_DRIVES = ["mcp", "hybrid"];
const WITH_MCP = [...MCP_DRIVES, "final-mcp"];

const VERDICT = {
  type: "object",
  additionalProperties: false,
  required: ["verdict", "findings"],
  properties: {
    verdict: { type: "string", enum: ["works", "broken", "could not finish"] },
    findings: {
      type: "array",
      description: "Only behavior of the site you saw break. Empty when nothing is broken. No notes, summaries or coverage gaps.",
      items: {
        type: "object",
        additionalProperties: false,
        required: ["title", "detail"],
        properties: { title: { type: "string" }, detail: { type: "string" } },
      },
    },
  },
};

function prompt(arm, task, webUrl, out) {
  const { ask, beats } = TASKS[task];
  const video = `node ${SKILL}/scripts/verify-video.mjs`;
  const place = `--web-url ${webUrl} --out ${out}`;
  const how = {
    script: `The feature's script exists. Run \`${video} run ${task} ${place}\` once and report what it printed. Do not explore.`,
    "script-cold": `No script exists for this feature. Write ${SKILL}/features/${task}.mjs with scripts/drive-lib.mjs, as ${SKILL}/features/README.md describes, using another script in that directory as the example. Give it a check for everything the video must show. Test it headless with \`node ${SKILL}/features/${task}.mjs ${place}\` until it passes, then run \`${video} run ${task} ${place}\` and report what it printed. Do not explore.`,
    mcp: `Do not use or write a script. Open the recorded browser with \`${video} start ${task} --no-script ${place}\`, then drive everything the video must show yourself through the chrome-devtools MCP server, following sections 2 and 3 of ${SKILL}/video.md. After that, explore with up to ${EXPLORE_ACTIONS} more actions.`,
    hybrid: `Follow ${SKILL}/video.md from section 1. The feature's script exists and shows everything the video must show, so start at \`${video} start ${task} ${place}\`. Drive with the tools of the chrome-devtools MCP server instead of the shell.`,
    "final-mcp": `Follow ${SKILL}/video.md from section 1. The feature's script exists and shows everything the video must show, so start at \`${video} start ${task} ${place}\`.`,
    "final-cli": `Follow ${SKILL}/video.md from section 1. The feature's script exists and shows everything the video must show, so start at \`${video} start ${task} ${place}\`. The MCP server is not available here.`,
  }[arm];
  return [
    `${ask} I want a video, and I want to know whether anything about it is broken.`,
    `The video must show:\n${beats.map(([name], index) => `${index + 1}. ${name}`).join("\n")}`,
    `The site runs at ${webUrl}. The feature is described in ${SKILL}/features/${task}.md. V=${SKILL} and OUT=${out}. The tools are installed and the stack is healthy.`,
    how,
    "Judge the running site only; do not read or change its source under web/ or api/.",
  ].join("\n\n");
}

async function observe(out, done) {
  const { chromium } = loadPlaywright();
  const states = [];
  let browser = null;
  let recording = null;
  while (!done.now) {
    await new Promise((next) => setTimeout(next, OBSERVE_MS));
    const file = join(out, "browser.json");
    if (!existsSync(join(out, "ready"))) {
      browser = null;
      continue;
    }
    try {
      if (!browser) {
        const state = JSON.parse(readFileSync(file, "utf8"));
        if (recording !== null && recording !== state.startedAt) states.length = 0;
        recording = state.startedAt;
        browser = await chromium.connectOverCDP(state.cdpUrl);
      }
      const seen = await browser.contexts()[0].pages()[0].evaluate(observePage);
      const last = states.at(-1);
      if (!last || JSON.stringify(last) !== JSON.stringify(seen)) states.push(seen);
    } catch {
      if (browser && !browser.isConnected()) browser = null;
    }
  }
  return states;
}

function workspace(dir, arm, task, variants) {
  const root = join(dir, "repo");
  const skip = /(^|\/)(node_modules|\.next|\.git|bench|coverage)(\/|$)/;
  mkdirSync(root, { recursive: true });
  cpSync(REPO, root, {
    recursive: true,
    filter: (source) => !skip.test(source.slice(REPO.length)),
  });
  for (const from of [join(variants ?? "", "all"), join(variants ?? "", arm)]) {
    if (variants && existsSync(from)) cpSync(from, join(root, SKILL), { recursive: true });
  }
  if (arm === "script-cold") rmSync(join(root, SKILL, "features", `${task}.mjs`), { force: true });
  return root;
}

function mcpConfig(root, arm) {
  const args = [join(root, SKILL, "scripts/devtools-mcp.mjs"), ...(MCP_DRIVES.includes(arm) ? ["--drive"] : [])];
  return JSON.stringify({ mcpServers: WITH_MCP.includes(arm) ? { "chrome-devtools": { command: "node", args } } : {} });
}

function runAgent(root, dir, text, { model, effort, budget, arm }) {
  const withMcp = WITH_MCP.includes(arm);
  const log = openSync(join(dir, "stream.jsonl"), "w");
  const errors = openSync(join(dir, "stderr.log"), "w");
  const tools = ["Bash", "Read", "Write", "Edit"];
  const args = [
    "-p", text,
    "--model", model,
    "--effort", effort,
    "--output-format", "stream-json", "--verbose",
    "--json-schema", JSON.stringify(VERDICT),
    "--setting-sources", "project",
    "--strict-mcp-config",
    "--mcp-config", mcpConfig(root, arm),
    "--tools", tools.join(","),
    "--allowedTools", [...tools, ...(withMcp ? ["mcp__chrome-devtools"] : [])].join(","),
    "--no-session-persistence",
    "--max-budget-usd", String(budget),
  ];
  const { HOME, PATH, USER, LANG = "en_US.UTF-8" } = process.env;
  return new Promise((done) => {
    const child = spawn("claude", args, {
      cwd: root,
      env: { HOME, PATH, USER, LANG, TERM: "dumb", ENABLE_TOOL_SEARCH: process.env.ENABLE_TOOL_SEARCH ?? "auto" },
      stdio: ["ignore", log, errors],
    });
    child.on("exit", (code) => done(code));
  });
}

function readStream(dir) {
  const events = readFileSync(join(dir, "stream.jsonl"), "utf8")
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line));
  const result = events.findLast((event) => event.type === "result") ?? {};
  const calls = {};
  for (const event of events.filter((e) => e.type === "assistant")) {
    for (const block of event.message.content.filter((b) => b.type === "tool_use")) {
      calls[block.name] = (calls[block.name] ?? 0) + 1;
    }
  }
  return { result, calls };
}

async function runOne({ arm, task, label, index, webUrl, model, effort, budget, variants }) {
  const id = `${label}/${task}/${arm}/${index}`;
  const dir = join(RESULTS, id);
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(dir, { recursive: true });
  const root = workspace(dir, arm, task, variants);
  const out = join(dir, "out");
  const text = prompt(arm, task, webUrl, out);
  writeFileSync(join(dir, "prompt.md"), text);
  const done = { now: false };
  const observing = observe(out, done);
  const began = Date.now();
  const code = await runAgent(root, dir, text, { model, effort, budget, arm });
  const wallMs = Date.now() - began;
  done.now = true;
  const states = await observing;
  if (existsSync(join(out, "ready"))) spawnSync(process.execPath, [join(root, SKILL, "scripts/verify-browser.mjs"), "stop", out]);
  if (arm.startsWith("final")) spawnSync(process.execPath, [join(root, SKILL, "scripts/devtools-cli.mjs"), "stop"]);
  writeFileSync(join(dir, "observed.json"), JSON.stringify(states));
  const { result, calls } = readStream(dir);
  const usage = Object.values(result.modelUsage ?? {}).reduce(
    (sum, m) => ({
      input: sum.input + m.inputTokens,
      cacheWrite: sum.cacheWrite + m.cacheCreationInputTokens,
      cacheRead: sum.cacheRead + m.cacheReadInputTokens,
      output: sum.output + m.outputTokens,
    }),
    { input: 0, cacheWrite: 0, cacheRead: 0, output: 0 },
  );
  const reportFile = join(out, "report.json");
  const report = existsSync(reportFile) ? JSON.parse(readFileSync(reportFile, "utf8")) : null;
  const beats = beatsShown(task, states);
  const row = {
    id, label, task, arm, index, model, effort, code,
    ended: result.subtype,
    costUsd: result.total_cost_usd ?? null,
    wallMs,
    turns: result.num_turns,
    usage,
    calls,
    answer: result.structured_output ?? null,
    beatsShown: beats.filter((beat) => beat.shown).length,
    beatsTotal: beats.length,
    beatsMissed: beats.filter((beat) => !beat.shown).map((beat) => beat.name),
    hasVideo: existsSync(join(out, "video.mp4")),
    videoMs: report?.videoMs ?? null,
    recordedMs: report?.recordedMs ?? null,
    verdict: report ? (report.passed ? "works" : "problem found") : null,
    problems: report?.problems ?? [],
  };
  if (arm !== "script-cold") rmSync(root, { recursive: true, force: true });
  appendFileSync(join(RESULTS, "results.jsonl"), `${JSON.stringify(row)}\n`);
  console.log(
    `${id}: ${row.ended} $${row.costUsd?.toFixed(2)} ${(wallMs / 1000).toFixed(0)}s ${row.turns} turns, ${row.beatsShown}/${row.beatsTotal} shown, video ${row.videoMs ? `${(row.videoMs / 1000).toFixed(0)}s` : "none"}, ${row.answer?.verdict} ${(row.answer?.findings ?? []).map((f) => f.title).join(" | ")}`,
  );
  return row;
}

async function pool(jobs, size) {
  const queue = [...jobs];
  await Promise.all(
    Array.from({ length: size }, async () => {
      for (let job = queue.shift(); job; job = queue.shift()) {
        await job().catch((error) => console.error(error));
      }
    }),
  );
}

const argv = process.argv.slice(2);
const list = (name, fallback) => (option(argv, name) ?? fallback).split(",");
const webUrl = option(argv, "--web-url");
if (!webUrl) {
  console.error(`usage: ab --web-url <url> [--arms ${ARMS.join(",")}] [--tasks ${Object.keys(TASKS).join(",")}]
          [--runs 3] [--first 1] [--label clean] [--parallel 4] [--model opus] [--effort medium] [--budget 4]
          [--variants <dir with <arm>/ or all/ files that replace the skill's>]`);
  process.exit(2);
}
const runs = Number(option(argv, "--runs", "3"));
const first = Number(option(argv, "--first", "1"));
const shared = {
  label: option(argv, "--label", "clean"),
  webUrl,
  model: option(argv, "--model", "opus"),
  effort: option(argv, "--effort", "medium"),
  budget: Number(option(argv, "--budget", "4")),
  variants: option(argv, "--variants"),
};
const jobs = [];
for (let index = first; index < first + runs; index += 1) {
  for (const task of list("--tasks", Object.keys(TASKS).join(","))) {
    for (const arm of list("--arms", "script,mcp,hybrid")) jobs.push(() => runOne({ ...shared, arm, task, index }));
  }
}
await pool(jobs, Number(option(argv, "--parallel", "4")));
