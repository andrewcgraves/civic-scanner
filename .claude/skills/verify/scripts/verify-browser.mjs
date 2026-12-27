#!/usr/bin/env node
import { spawn } from "node:child_process";
import {
  appendFileSync,
  existsSync,
  mkdirSync,
  openSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { cdpPort } from "./cdp-port.mjs";
import { loadPlaywright, option } from "./tools.mjs";

const SCRIPT = fileURLToPath(import.meta.url);
const OVERLAY = join(dirname(SCRIPT), "overlay.js");
const BODY_CHARS = 200;
const VIEWPORT = { width: 1440, height: 900 };

function usage() {
  console.error(`usage: verify-browser <command> <out-dir> [options]
  start <out-dir> [--port <port>] [--url <start-url>] [--headed]
                     launch one recorded Chromium with a CDP endpoint, the cursor overlay and an action log;
                     the port defaults to this checkout's own, which its chrome-devtools MCP server also uses
  status <out-dir>   print the CDP URL and whether the browser is alive
  stop <out-dir>     stop recording, close the browser, keep video.webm and actions.jsonl`);
  process.exit(2);
}

const stateFile = (out) => join(out, "browser.json");
const readState = (out) => {
  if (!existsSync(stateFile(out))) {
    console.error(`verify-browser: no browser state in ${out}`);
    process.exit(1);
  }
  return JSON.parse(readFileSync(stateFile(out), "utf8"));
};
const alive = (pid) => {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
};
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

async function portFree(port) {
  try {
    await fetch(`http://127.0.0.1:${port}/json/version`);
    return false;
  } catch {
    return true;
  }
}

async function answersHere(context, page, port) {
  const session = await context.newCDPSession(page);
  const { targetInfo } = await session.send("Target.getTargetInfo");
  await session.detach();
  const targets = await fetch(`http://127.0.0.1:${port}/json/list`, { signal: AbortSignal.timeout(5000) })
    .then((response) => response.json())
    .catch(() => []);
  return targets.some((target) => target.id === targetInfo.targetId);
}

async function start(out, args) {
  mkdirSync(out, { recursive: true });
  const port = Number(option(args, "--port", cdpPort()));
  if (existsSync(stateFile(out)) && alive(readState(out).pid)) {
    console.error(`verify-browser: a browser is already recording into ${out}`);
    process.exit(1);
  }
  if (!(await portFree(port))) {
    console.error(
      `verify-browser: port ${port} already answers CDP; stop that browser or pass --port`,
    );
    process.exit(1);
  }
  rmSync(join(out, "ready"), { force: true });
  const log = openSync(join(out, "browser.log"), "a");
  const child = spawn(process.execPath, [SCRIPT, "serve", out, ...args], {
    detached: true,
    stdio: ["ignore", log, log],
  });
  child.unref();
  for (let waited = 0; waited < 60000; waited += 250) {
    if (existsSync(join(out, "ready"))) {
      const state = readState(out);
      console.log(`CDP_URL=${state.cdpUrl}`);
      console.log(`BROWSER_PID=${state.pid}`);
      console.log(`VIDEO=${state.video}`);
      console.log(`ACTIONS=${state.actions}`);
      return;
    }
    if (!alive(child.pid)) break;
    await sleep(250);
  }
  if (alive(child.pid)) process.kill(child.pid, "SIGTERM");
  await sleep(500);
  rmSync(join(out, "profile"), { recursive: true, force: true, maxRetries: 5 });
  console.error(
    `verify-browser: the browser did not become ready; see ${join(out, "browser.log")}`,
  );
  process.exit(1);
}

const oneLine = (text) => text.replace(/\s+/g, " ").trim();
const shortBody = async (response) => {
  const body = await response.text().catch(() => "");
  return /^\s*</.test(body) ? "" : oneLine(body).slice(0, BODY_CHARS);
};

function watch(page, problem) {
  const path = (url) => {
    const { pathname, hash } = new URL(url);
    return pathname + hash;
  };
  const place = (url) => (new URL(url).origin === new URL(page.url()).origin ? path(url) : url);
  const from = (stack = "") => stack.split("\n").find((line) => /^\s*at /.test(line))?.trim() ?? "";
  page.on("pageerror", (error) => problem("uncaught error", error.message, path(page.url()), from(error.stack)));
  page.on("console", (message) => {
    if (message.type() !== "error" || message.text().startsWith("Failed to load resource")) return;
    const { url, line } = message.location();
    problem("console error", message.text().split("\n")[0], path(page.url()), url ? `${url}:${line}` : "");
  });
  page.on("response", async (response) => {
    if (!response.url().startsWith("http") || response.status() < 400) return;
    const on = path(page.url());
    const what = `${response.request().method()} ${place(response.url())}`;
    problem(`HTTP ${response.status()}`, what, on, await shortBody(response));
  });
  page.on("requestfailed", (request) => {
    const reason = request.failure()?.errorText ?? "";
    if (!request.url().startsWith("http") || reason === "net::ERR_ABORTED") return;
    problem("request failed", `${request.method()} ${place(request.url())} ${reason}`, path(page.url()));
  });
}

async function serve(out, args) {
  const { chromium } = loadPlaywright();
  const port = Number(option(args, "--port", cdpPort()));
  const startUrl = option(args, "--url", "about:blank");
  const video = join(out, "video.webm");
  const actions = join(out, "actions.jsonl");
  writeFileSync(actions, "");

  const context = await chromium.launchPersistentContext(join(out, "profile"), {
    headless: !args.includes("--headed"),
    handleSIGINT: false,
    handleSIGTERM: false,
    handleSIGHUP: false,
    viewport: VIEWPORT,
    args: [`--remote-debugging-port=${port}`, "--remote-debugging-address=127.0.0.1"],
  });
  let started = 0;
  const problems = [];
  const log = (entry) => {
    const at = started === 0 ? 0 : Date.now() - started;
    appendFileSync(actions, `${JSON.stringify({ at, ...entry })}\n`);
  };
  const problem = (rule, detail, url, more = "") => {
    const label = `${rule}: ${detail}`.slice(0, 300);
    if (problems.includes(label)) return;
    problems.push(label);
    log({ kind: "problem", source: "recorder", rule, label, url, ...(more && { more }) });
  };
  await context.exposeBinding("__verifyReport", (_source, entry) => {
    if (entry.kind === "problem") problem(entry.rule, entry.label, entry.url);
    else log(entry);
  });
  await context.exposeBinding("__verifyProblems", () => problems);
  await context.addInitScript({ path: OVERLAY });
  const page = context.pages()[0] ?? (await context.newPage());
  if (!(await answersHere(context, page, port))) {
    console.error(`verify-browser: another browser took port ${port} first; stop it or pass another VERIFY_CDP_PORT`);
    await context.close();
    process.exit(1);
  }
  watch(page, problem);
  await page.goto(startUrl);
  await page.screencast.start({ path: video, size: VIEWPORT });
  started = Date.now();

  writeFileSync(
    stateFile(out),
    JSON.stringify(
      {
        pid: process.pid,
        port,
        cdpUrl: `http://127.0.0.1:${port}`,
        video,
        actions,
        startedAt: new Date(started).toISOString(),
      },
      null,
      2,
    ),
  );
  writeFileSync(join(out, "ready"), "");

  let stopping = false;
  const stop = async () => {
    if (stopping) return;
    stopping = true;
    await page.screencast.stop().catch((error) => console.error(error));
    await context.close().catch((error) => console.error(error));
    writeFileSync(join(out, "stopped"), new Date().toISOString());
    process.exit(0);
  };
  process.on("SIGTERM", stop);
  process.on("SIGINT", stop);
  context.on("close", () => {
    if (!stopping) process.exit(1);
  });
}

async function stop(out) {
  const state = readState(out);
  rmSync(join(out, "stopped"), { force: true });
  if (alive(state.pid)) {
    process.kill(state.pid, "SIGTERM");
    for (let waited = 0; waited < 30000 && alive(state.pid); waited += 250) {
      await sleep(250);
    }
  }
  if (alive(state.pid)) {
    console.error(`verify-browser: browser ${state.pid} did not stop; killing it`);
    process.kill(state.pid, "SIGKILL");
  }
  rmSync(join(out, "profile"), { recursive: true, force: true });
  rmSync(join(out, "ready"), { force: true });
  if (!existsSync(state.video) || statSync(state.video).size === 0) {
    console.error(`verify-browser: no video at ${state.video}`);
    process.exit(1);
  }
  console.log(`VIDEO=${state.video}`);
  console.log(`ACTIONS=${state.actions}`);
}

async function status(out) {
  const state = readState(out);
  const up = alive(state.pid) && !(await portFree(state.port));
  console.log(`CDP_URL=${state.cdpUrl}`);
  console.log(`BROWSER_PID=${state.pid}`);
  console.log(`ALIVE=${up}`);
  process.exit(up ? 0 : 1);
}

const [command, outArg, ...rest] = process.argv.slice(2);
if (!command || !outArg) usage();
const out = resolve(outArg);
const commands = { start, serve, stop, status };
if (!commands[command]) usage();
await commands[command](out, rest);
