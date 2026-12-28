#!/usr/bin/env node
import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join, resolve } from "node:path";

import { CHECKOUT } from "./cdp-port.mjs";

const HOME_DIR = process.env.CIVIC_VERIFY_HOME ?? join(homedir(), ".cache", "civic-verify");
const KEY = createHash("sha256").update(CHECKOUT).digest("hex").slice(0, 8);
const BASE_DIR = join(HOME_DIR, "base");
const BASE_CHECKOUT = join(BASE_DIR, KEY);
const STATE = join(BASE_DIR, `${KEY}.json`);
const LAUNCHERS = [
  join(".claude", "skills", "verify", "scripts", "civic-verify"),
  join(".claude", "skills", "verify-civic-scanner", "scripts", "civic-verify"),
];

const EXIT_NOT_PROVEN = 1;
const EXIT_STACK_FAILED = 2;

function usage() {
  console.error(`usage: verify-base <command>
  up [--base origin/main]          check out the merge base beside this checkout's runs and start its stack
  down                             stop that stack and remove the base checkout
  compare <head-out> <base-out>    exit 0 only when the script passes on this checkout and fails on the base`);
  process.exit(EXIT_STACK_FAILED);
}

const fail = (message) => {
  console.error(`verify-base: ${message}`);
  process.exit(EXIT_STACK_FAILED);
};
const git = (...args) => execFileSync("git", ["-C", CHECKOUT, ...args], { encoding: "utf8" }).trim();
const baseLauncher = () =>
  LAUNCHERS.map((path) => join(BASE_CHECKOUT, path)).find((path) => existsSync(path));
const readState = () => (existsSync(STATE) ? JSON.parse(readFileSync(STATE, "utf8")) : null);

function runIn(cwd, command, args, capture) {
  const result = spawnSync(command, args, {
    cwd,
    encoding: "utf8",
    stdio: ["ignore", capture ? "pipe" : 2, "inherit"],
  });
  return { ok: result.status === 0, stdout: result.stdout ?? "" };
}

function removeCheckout() {
  if (existsSync(BASE_CHECKOUT)) {
    spawnSync("git", ["-C", CHECKOUT, "worktree", "remove", "--force", BASE_CHECKOUT], { stdio: "inherit" });
  }
  rmSync(BASE_CHECKOUT, { recursive: true, force: true });
  spawnSync("git", ["-C", CHECKOUT, "worktree", "prune"], { stdio: "inherit" });
}

function down() {
  const state = readState();
  const launcher = baseLauncher();
  if (state && launcher) runIn(BASE_CHECKOUT, launcher, ["down", state.runId], false);
  removeCheckout();
  rmSync(STATE, { force: true });
}

function up(args) {
  if (readState()) fail("a base stack is already up for this checkout; run `verify-base down` first");
  const baseIndex = args.indexOf("--base");
  const base = baseIndex === -1 ? "origin/main" : args[baseIndex + 1];
  const sha = git("merge-base", base, "HEAD");
  if (sha === git("rev-parse", "HEAD")) fail(`HEAD is the merge base with ${base}; there is nothing to compare`);
  const runId = `base-${sha.slice(0, 7)}-${KEY}`;

  mkdirSync(BASE_DIR, { recursive: true });
  removeCheckout();
  git("worktree", "add", "--detach", BASE_CHECKOUT, sha);
  writeFileSync(STATE, JSON.stringify({ sha, runId, checkout: BASE_CHECKOUT }, null, 2));

  const launcher = baseLauncher();
  if (!launcher) {
    down();
    fail(`${sha.slice(0, 7)} has no civic-verify, so its stack cannot be started`);
  }
  console.error(`verify-base: installing web dependencies at ${sha.slice(0, 7)}`);
  if (!runIn(join(BASE_CHECKOUT, "web"), "pnpm", ["install", "--frozen-lockfile"], false).ok) {
    down();
    fail("pnpm install failed in the base checkout");
  }
  const started = runIn(BASE_CHECKOUT, launcher, ["up", runId], true);
  const webUrl = started.stdout.match(/^WEB_URL=(.+)$/m)?.[1];
  if (!started.ok || !webUrl) {
    down();
    fail("the base stack did not start; its own civic-verify output is above");
  }
  console.log(`BASE_SHA=${sha}`);
  console.log(`BASE_RUN_ID=${runId}`);
  console.log(`BASE_WEB_URL=${webUrl}`);
}

function readScript(out) {
  const file = join(resolve(out), "script.json");
  if (!existsSync(file)) fail(`no script.json in ${out}; run the feature script with --out ${out} first`);
  return JSON.parse(readFileSync(file, "utf8"));
}

function compare(headOut, baseOut) {
  if (!headOut || !baseOut) usage();
  const head = readScript(headOut);
  const base = readScript(baseOut);
  const failedOnHead = head.checks.find((check) => !check.ok);
  const failedOnBase = base.checks.find((check) => !check.ok);
  const proven = head.passed && Boolean(failedOnBase);
  const verdict = !head.passed
    ? `not proven: ${failedOnHead?.id ?? "the script"} fails on this checkout`
    : failedOnBase
      ? `proven: ${failedOnBase.id} in "${failedOnBase.step}" (${failedOnBase.description}) fails on the base and passes on this checkout`
      : "not proven: every check passes on the base too. If the change adds or fixes behavior, add a check for it. If it changes no behavior, report that instead of a proof.";
  writeFileSync(
    join(resolve(headOut), "proof.json"),
    JSON.stringify(
      { feature: head.feature, proven, verdict, failedOnBase: failedOnBase ?? null, baseDetail: failedOnBase?.detail ?? "" },
      null,
      2,
    ),
  );
  console.log(verdict);
  process.exit(proven ? 0 : EXIT_NOT_PROVEN);
}

const [command, ...rest] = process.argv.slice(2);
if (command === "up") up(rest);
else if (command === "down") down();
else if (command === "compare") compare(rest[0], rest[1]);
else usage();
