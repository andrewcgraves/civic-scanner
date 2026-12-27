#!/usr/bin/env node
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import { DEVTOOLS_VERSION, PLAYWRIGHT_VERSION, TOOLS_DIR, loadPlaywright, toolBin } from "./tools.mjs";

const checkOnly = process.argv.includes("--check");
const withDeps = process.argv.includes("--with-deps");
const env = { ...process.env, PLAYWRIGHT_SKIP_BROWSER_GC: "1" };

const run = (command, args) => {
  const result = spawnSync(command, args, { cwd: TOOLS_DIR, env, stdio: "inherit" });
  if (result.status !== 0) {
    console.error(`verify-setup: ${command} ${args.join(" ")} failed`);
    process.exit(1);
  }
};
const succeeds = (command, args) => spawnSync(command, args, { stdio: "ignore" }).status === 0;

if (!checkOnly) {
  mkdirSync(TOOLS_DIR, { recursive: true });
  const manifest = join(TOOLS_DIR, "package.json");
  if (!existsSync(manifest)) writeFileSync(manifest, '{"private":true}\n');
  run("npm", [
    "install",
    "--no-fund",
    "--no-audit",
    "--loglevel=error",
    `playwright@${PLAYWRIGHT_VERSION}`,
    `chrome-devtools-mcp@${DEVTOOLS_VERSION}`,
  ]);
  run(toolBin("playwright"), ["install", ...(withDeps ? ["--with-deps"] : []), "chromium"]);
}

const nodeMajor = Number(process.versions.node.split(".")[0]);
const launches = async () => {
  if (!existsSync(join(TOOLS_DIR, "node_modules", "playwright"))) return false;
  const browser = await loadPlaywright().chromium.launch().catch(() => null);
  await browser?.close();
  return browser !== null;
};
const checks = [
  ["Node 26 or later", nodeMajor >= 26, "install Node 26"],
  ["Go", succeeds("go", ["version"]), "install Go (see api/go.mod for the version)"],
  ["pnpm", succeeds("pnpm", ["--version"]), "corepack enable"],
  ["web dependencies", existsSync(new URL("../../../../web/node_modules", import.meta.url)), "make install"],
  [
    "Postgres: Docker running, or initdb installed",
    succeeds("docker", ["info"]) || succeeds("sh", ["-c", "command -v initdb || ls /usr/lib/postgresql/*/bin/initdb"]),
    "start Docker, or install postgresql",
  ],
  ["ffmpeg with libx264", succeeds("sh", ["-c", "ffmpeg -hide_banner -encoders 2>/dev/null | grep -q libx264"]), "install ffmpeg"],
  ["chrome-devtools-mcp", toolBin("chrome-devtools-mcp") !== null, "rerun verify-setup without --check"],
  ["Chromium launches", await launches(), "rerun verify-setup, with --with-deps on Linux"],
];
for (const [name, ok, fix] of checks) console.log(`${ok ? "ok  " : "FAIL"}  ${name}${ok ? "" : `: ${fix}`}`);
process.exit(checks.every(([, ok]) => ok) ? 0 : 1);
