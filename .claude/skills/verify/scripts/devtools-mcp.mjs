#!/usr/bin/env node
import { spawn } from "node:child_process";

import { cdpPort } from "./cdp-port.mjs";

const child = spawn(
  "npx",
  [
    "-y",
    "chrome-devtools-mcp@1.17.0",
    `--browserUrl=http://127.0.0.1:${cdpPort()}`,
    "--usageStatistics=false",
    "--performanceCrux=false",
  ],
  { stdio: "inherit" },
);

for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) {
  process.on(signal, () => child.kill(signal));
}
child.on("error", (error) => {
  console.error(`devtools-mcp: ${error.message}`);
  process.exit(1);
});
child.on("exit", (code, signal) => process.exit(signal ? 1 : (code ?? 1)));
