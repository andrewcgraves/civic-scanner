import { writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";

const PACE_MS = 450;

export function parseArgs(argv) {
  const [cdpUrl, webUrl, out] = argv;
  if (!cdpUrl || !webUrl || !out) {
    console.error("usage: <script> <cdp-url> <web-url> <out-dir>");
    process.exit(2);
  }
  return { cdpUrl, webUrl: webUrl.replace(/\/$/, ""), out };
}

export async function connect(cdpUrl) {
  const { chromium } = createRequire(import.meta.url)("playwright");
  const browser = await chromium.connectOverCDP(cdpUrl);
  const [context] = browser.contexts();
  const [page] = context.pages();
  if (!page) throw new Error("the recorded browser has no page; start it with verify-browser");
  await page.evaluate(() => window.__verifyOverlay?.setSource("script"));
  return page;
}

export function runner(runbook, page, out) {
  const checks = [];
  let current = "";

  const chapter = async (title, subtitle) => {
    current = title;
    await page.evaluate(
      ([t, s]) => window.__verifyOverlay?.chapter(t, s, 2200),
      [title, subtitle],
    );
    await page.waitForTimeout(1600);
  };

  const goto = async (url) => {
    await page.goto(url);
    await page.evaluate(() => window.__verifyOverlay?.setSource("script"));
  };

  const click = async (locator) => {
    await locator.scrollIntoViewIfNeeded();
    await locator.hover();
    await page.waitForTimeout(PACE_MS);
    await locator.click();
    await page.waitForTimeout(PACE_MS);
  };

  const check = async (id, description, predicate) => {
    let ok = false;
    let detail = "";
    for (let waited = 0; waited <= 10000; waited += 250) {
      try {
        const result = await predicate();
        ok = result === true || (typeof result === "object" && result?.ok === true);
        detail = typeof result === "object" ? (result?.detail ?? "") : String(result);
      } catch (error) {
        detail = error.message.split("\n")[0];
      }
      if (ok) break;
      await page.waitForTimeout(250);
    }
    checks.push({ id, step: current, description, ok, detail });
    console.log(`${ok ? "ok  " : "FAIL"}  ${id}  ${description}${detail ? `  (${detail})` : ""}`);
    if (!ok) throw new Error(`check ${id} failed: ${description}`);
  };

  const finish = async (handoff) => {
    const passed = checks.every((c) => c.ok);
    writeFileSync(
      join(out, "script.json"),
      JSON.stringify({ runbook, passed, url: page.url(), handoff, checks }, null, 2),
    );
    return passed;
  };

  return { chapter, goto, click, check, finish, checks };
}

export async function run(runbook, argv, body) {
  const { cdpUrl, webUrl, out } = parseArgs(argv);
  const page = await connect(cdpUrl);
  const steps = runner(runbook, page, out);
  try {
    const handoff = await body({ page, webUrl, ...steps });
    await steps.finish(handoff);
    console.log(`script passed; handoff: ${handoff}`);
    process.exit(0);
  } catch (error) {
    await steps.finish(`stopped: ${error.message}`);
    console.error(error.message);
    process.exit(1);
  }
}
