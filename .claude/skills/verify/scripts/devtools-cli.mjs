#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";

import { CHECKOUT, cdpPort } from "./cdp-port.mjs";
import { compactSnapshot } from "./snapshot.mjs";
import { NAVIGATIONS_KEPT, toolBin } from "./tools.mjs";

const bin = toolBin("chrome-devtools");
if (!bin) {
  console.error("devtools-cli: run `node .claude/skills/verify/scripts/verify-setup.mjs` first");
  process.exit(1);
}
const port = cdpPort();
const session = createHash("sha256").update(`${CHECKOUT}:${port}`).digest("hex").slice(0, 12);
const call = (args, stdio) => spawnSync(bin, [...args, "--sessionId", session], { encoding: "utf8", stdio });

const args = process.argv.slice(2);
if (args.length === 0) {
  console.error("usage: devtools-cli <chrome-devtools tool> [args]   (the page id is 1; `errors` lists console errors, warnings and requests since the browser opened; `stop` ends the session)");
  process.exit(2);
}
if (args[0] !== "stop" && !/daemon is running/i.test(call(["status"], "pipe").stdout)) {
  const started = call(
    [
      "start",
      `--browserUrl=http://127.0.0.1:${port}`,
      "--usageStatistics=false",
      "--performanceCrux=false",
      `--maxNavigationSaved=${NAVIGATIONS_KEPT}`,
    ],
    "pipe",
  );
  if (started.status !== 0) {
    console.error(started.stderr);
    process.exit(1);
  }
}
const ERRORS = [
  ["list_console_messages", "1", "--types", "error", "warn", "--includePreservedMessages"],
  ["list_network_requests", "1", "--resourceTypes", "fetch", "xhr", "--includePreservedRequests"],
];
let status = 0;
for (const command of args[0] === "errors" ? ERRORS : [args]) {
  const result = call(command, "pipe");
  process.stderr.write(result.stderr ?? "");
  process.stdout.write(compactSnapshot(result.stdout ?? ""));
  status ||= result.status ?? 1;
}
process.exit(status);
