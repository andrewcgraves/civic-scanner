#!/usr/bin/env node
import { spawn } from "node:child_process";
import { createInterface } from "node:readline";

import { cdpPort } from "./cdp-port.mjs";
import { compactSnapshot } from "./snapshot.mjs";
import { DEVTOOLS_VERSION, NAVIGATIONS_KEPT, toolBin } from "./tools.mjs";

const ERROR_TOOLS = ["list_console_messages", "get_console_message", "list_network_requests", "get_network_request"];
const DRIVE_TOOLS = [
  "click",
  "emulate",
  "evaluate_script",
  "fill",
  "hover",
  "navigate_page",
  "press_key",
  "take_screenshot",
  "take_snapshot",
  "wait_for",
];
const drives = process.argv.includes("--drive");
const TOOLS = new Set(drives ? DRIVE_TOOLS : ERROR_TOOLS);
const ATTACH_EVERY_MS = 200;
const ATTACH_ID = "verify-attach";

const installed = toolBin("chrome-devtools-mcp");
const child = spawn(
  installed ?? "npx",
  [
    ...(installed ? [] : ["-y", `chrome-devtools-mcp@${DEVTOOLS_VERSION}`]),
    `--browserUrl=http://127.0.0.1:${cdpPort()}`,
    "--usageStatistics=false",
    "--performanceCrux=false",
    `--maxNavigationSaved=${NAVIGATIONS_KEPT}`,
  ],
  { stdio: ["pipe", "pipe", "inherit"] },
);
const send = (message) => child.stdin.write(`${JSON.stringify(message)}\n`);

let pageId = 1;
const onCurrentPage = (line) => {
  const message = JSON.parse(line);
  if (message.method === "tools/call") message.params.arguments = { ...message.params.arguments, pageId };
  return JSON.stringify(message);
};

let initialized = false;
createInterface({ input: process.stdin })
  .on("line", (line) => {
    if (line.includes('"notifications/initialized"')) initialized = true;
    child.stdin.write(`${onCurrentPage(line)}\n`);
  })
  .on("close", () => child.stdin.end());

let attached = null;
async function attach() {
  const browser = await fetch(`http://127.0.0.1:${cdpPort()}/json/version`, { signal: AbortSignal.timeout(1000) })
    .then((response) => response.json())
    .then((version) => version.webSocketDebuggerUrl)
    .catch(() => null);
  if (browser && browser !== attached) {
    send({ jsonrpc: "2.0", id: ATTACH_ID, method: "tools/call", params: { name: "list_pages", arguments: {} } });
  }
  attached = browser;
}
const attaching = setInterval(() => {
  if (initialized) attach();
}, ATTACH_EVERY_MS);

const slim = (message) => {
  const { result } = message;
  if (result?.tools) {
    result.tools = result.tools.filter((tool) => TOOLS.has(tool.name));
    for (const { inputSchema } of result.tools) {
      delete inputSchema.properties?.pageId;
      if (inputSchema.required) inputSchema.required = inputSchema.required.filter((name) => name !== "pageId");
    }
  }
  for (const part of result?.content ?? []) {
    if (part.type === "text") part.text = compactSnapshot(part.text);
  }
  return message;
};
createInterface({ input: child.stdout }).on("line", (line) => {
  try {
    const message = JSON.parse(line);
    if (message.id === ATTACH_ID) {
      pageId = Number(message.result?.content?.[0]?.text.match(/^(\d+): /m)?.[1] ?? pageId);
      return;
    }
    process.stdout.write(`${JSON.stringify(slim(message))}\n`);
  } catch {
    process.stdout.write(`${line}\n`);
  }
});

for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) {
  process.on(signal, () => child.kill(signal));
}
child.on("error", (error) => {
  console.error(`devtools-mcp: ${error.message}`);
  process.exit(1);
});
child.stdin.on("error", () => {});
child.on("exit", (code, signal) => process.exit(signal ? 1 : (code ?? 1)));
