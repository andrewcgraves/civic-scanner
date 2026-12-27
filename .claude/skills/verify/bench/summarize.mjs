#!/usr/bin/env node
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";

import { MUTANTS, labelOf } from "./mutants.mjs";

const UNBROKEN = ["clean", "s7c01e9"];
const RESULTS = join(homedir(), ".cache", "civic-verify", "ab");
const rows = readFileSync(join(RESULTS, "results.jsonl"), "utf8").split("\n").filter(Boolean).map((line) => JSON.parse(line));

const mean = (values) => values.reduce((sum, value) => sum + value, 0) / values.length;
const spread = (values) => Math.sqrt(mean(values.map((value) => (value - mean(values)) ** 2)));
const round = (value, digits = 2) => Number(value.toFixed(digits));

function stepsOf(row) {
  const file = join(RESULTS, row.id, "out", "actions.jsonl");
  if (!existsSync(file)) return [];
  return readFileSync(file, "utf8")
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line))
    .filter((action) => ["click", "key", "type"].includes(action.kind))
    .map((action) => `${action.label} @ ${action.url.split("#")[0]}`);
}

function sameness(a, b) {
  const table = Array.from({ length: a.length + 1 }, () => new Array(b.length + 1).fill(0));
  for (let i = 1; i <= a.length; i += 1) {
    for (let j = 1; j <= b.length; j += 1) {
      table[i][j] = a[i - 1] === b[j - 1] ? table[i - 1][j - 1] + 1 : Math.max(table[i - 1][j], table[i][j - 1]);
    }
  }
  return (2 * table[a.length][b.length]) / (a.length + b.length || 1);
}

function pairs(items) {
  return items.flatMap((item, index) => items.slice(index + 1).map((other) => [item, other]));
}

function summary(group) {
  const cost = group.map((row) => row.costUsd);
  const time = group.map((row) => row.wallMs / 1000);
  const steps = group.map(stepsOf);
  const repeat = pairs(steps).map(([a, b]) => sameness(a, b));
  return {
    runs: group.length,
    costUsd: round(mean(cost)),
    costRange: [round(Math.min(...cost)), round(Math.max(...cost))],
    costVariation: round(spread(cost) / mean(cost)),
    seconds: round(mean(time), 0),
    secondsRange: [round(Math.min(...time), 0), round(Math.max(...time), 0)],
    newTokens: round(mean(group.map((row) => row.usage.input + row.usage.cacheWrite)), 0),
    cachedTokens: round(mean(group.map((row) => row.usage.cacheRead)), 0),
    outputTokens: round(mean(group.map((row) => row.usage.output)), 0),
    toolCalls: round(mean(group.map((row) => Object.values(row.calls).reduce((sum, count) => sum + count, 0))), 0),
    shown: `${group.reduce((sum, row) => sum + row.beatsShown, 0)}/${group.reduce((sum, row) => sum + row.beatsTotal, 0)}`,
    completeVideos: group.filter((row) => row.hasVideo && row.beatsShown === row.beatsTotal).length,
    videoSeconds: round(mean(group.map((row) => (row.videoMs ?? 0) / 1000)), 0),
    recordedSeconds: round(mean(group.map((row) => (row.recordedMs ?? 0) / 1000)), 0),
    saidWorks: group.filter((row) => row.answer?.verdict === "works").length,
    sameSteps: repeat.length > 0 ? round(mean(repeat)) : null,
  };
}

const by = (key, items) => Map.groupBy(items, key);
const clean = {};
const unbroken = rows.filter((row) => UNBROKEN.includes(row.label));
for (const [cell, group] of by((row) => `${row.arm} ${row.task}`, unbroken)) clean[cell] = summary(group);
for (const [arm, group] of by((row) => row.arm, unbroken)) {
  const { sameSteps, costVariation, ...rest } = summary(group);
  const cells = Object.entries(clean).filter(([cell]) => cell.startsWith(`${arm} `)).map(([, value]) => value);
  clean[`${arm} all`] = { ...rest, costVariation: round(mean(cells.map((c) => c.costVariation))), sameSteps: round(mean(cells.map((c) => c.sameSteps ?? 0))) };
}
const seeded = MUTANTS.map(({ id, task, bug, heldOut = false }) => {
  const file = join(RESULTS, labelOf(id), task, "script-only", "script.json");
  const failed = existsSync(file) ? JSON.parse(readFileSync(file, "utf8")).checks.find((check) => !check.ok) : undefined;
  return {
    id,
    bug,
    heldOut,
    script: failed ? `caught (${failed.id})` : "missed",
    runs: rows.filter((row) => row.label === labelOf(id)).map((row) => ({
      arm: row.arm,
      index: row.index,
      costUsd: round(row.costUsd ?? 0),
      seconds: round(row.wallMs / 1000, 0),
      verdict: row.answer?.verdict,
      recorder: row.problems,
      findings: (row.answer?.findings ?? []).map((finding) => finding.title),
    })),
  };
});
writeFileSync(join(RESULTS, "summary.json"), JSON.stringify({ clean, seeded }, null, 2));
console.table(clean);
for (const { id, script, runs } of seeded) {
  console.log(`${id}: script ${script}`);
  for (const run of runs) console.log(`  ${run.arm}/${run.index} $${run.costUsd} ${run.verdict}: ${[...run.findings, ...run.recorder.map((p) => `[recorder] ${p}`)].join(" | ")}`);
}
