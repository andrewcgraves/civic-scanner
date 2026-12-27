import { existsSync } from "node:fs";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { join } from "node:path";

export const PLAYWRIGHT_VERSION = "1.66.1";
export const DEVTOOLS_VERSION = "1.17.0";
export const NAVIGATIONS_KEPT = 25;
export const TOOLS_DIR =
  process.env.VERIFY_TOOLS_DIR ??
  join(process.env.CIVIC_VERIFY_HOME ?? join(homedir(), ".cache", "civic-verify"), "tools");

export function loadPlaywright() {
  for (const from of [import.meta.url, join(TOOLS_DIR, "package.json")]) {
    try {
      return createRequire(from)("playwright");
    } catch {
      continue;
    }
  }
  console.error("verify: Playwright is not installed. Run `node .claude/skills/verify/scripts/verify-setup.mjs`.");
  process.exit(1);
}

export function toolBin(name) {
  const path = join(TOOLS_DIR, "node_modules", ".bin", name);
  return existsSync(path) ? path : null;
}

export function option(argv, name, fallback) {
  const index = argv.indexOf(name);
  return index === -1 ? fallback : argv[index + 1];
}
