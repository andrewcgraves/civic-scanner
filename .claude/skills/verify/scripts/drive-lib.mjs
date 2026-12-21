import { mkdirSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join, resolve } from "node:path";

const RECORDED_PACE_MS = 450;
const RECORDED_CHAPTER_MS = 1600;
const CHECK_TIMEOUT_MS = 10000;
const CHECK_INTERVAL_MS = 250;

export const DESKTOP = { width: 1440, height: 900 };
export const PHONE = { width: 390, height: 844 };

function option(argv, name) {
  const index = argv.indexOf(name);
  return index === -1 ? undefined : argv[index + 1];
}

export function parseArgs(argv) {
  const webUrl = option(argv, "--web-url");
  const out = option(argv, "--out");
  if (!webUrl || !out) {
    console.error("usage: <script> --web-url <url> --out <dir> [--cdp <recorded browser url>]");
    process.exit(2);
  }
  return { webUrl: webUrl.replace(/\/$/, ""), out: resolve(out), cdpUrl: option(argv, "--cdp") };
}

function loadPlaywright() {
  try {
    return createRequire(import.meta.url)("playwright");
  } catch {
    console.error(
      "verify: Playwright 1.61 or later is not resolvable. Install it with `npm i -g playwright@^1.63` and `npx playwright install chromium`, or set NODE_PATH.",
    );
    process.exit(1);
  }
}

async function openPage(cdpUrl) {
  const { chromium } = loadPlaywright();
  if (!cdpUrl) {
    const browser = await chromium.launch();
    const page = await browser.newPage({ viewport: DESKTOP });
    return { page, close: () => browser.close() };
  }
  const browser = await chromium.connectOverCDP(cdpUrl);
  const [context] = browser.contexts();
  const [page] = context.pages();
  if (!page) throw new Error("the recorded browser has no page; start it with verify-browser");
  return { page, close: async () => {} };
}

function runner(feature, page, out, recorded) {
  const checks = [];
  const screenshots = [];
  const pace = recorded ? RECORDED_PACE_MS : 0;
  let current = "";

  const markSource = () => page.evaluate(() => window.__verifyOverlay?.setSource("script"));

  const chapter = async (title, subtitle) => {
    current = title;
    await page.evaluate(([t, s]) => window.__verifyOverlay?.chapter(t, s, 2200), [title, subtitle]);
    if (recorded) await page.waitForTimeout(RECORDED_CHAPTER_MS);
  };

  const goto = async (url) => {
    await page.goto(url);
    await markSource();
  };

  const click = async (locator) => {
    await locator.scrollIntoViewIfNeeded();
    await locator.hover();
    await page.waitForTimeout(pace);
    await locator.click();
    await page.waitForTimeout(pace);
  };

  const viewport = async (size) => {
    await page.setViewportSize(size);
    await page.waitForTimeout(pace);
  };

  const shot = async (name, subject) => {
    if (subject) await subject.evaluate((element) => element.scrollIntoView({ block: "center" }));
    const file = `${name}.png`;
    await page.screenshot({ path: join(out, file) });
    screenshots.push({ file, step: current, viewport: page.viewportSize() });
  };

  const check = async (id, description, predicate) => {
    let ok = false;
    let detail = "";
    for (let waited = 0; waited <= CHECK_TIMEOUT_MS; waited += CHECK_INTERVAL_MS) {
      try {
        const result = await predicate();
        ok = result === true || (typeof result === "object" && result?.ok === true);
        detail = typeof result === "object" ? (result?.detail ?? "") : String(result);
      } catch (error) {
        detail = error.message.split("\n")[0];
      }
      if (ok) break;
      await page.waitForTimeout(CHECK_INTERVAL_MS);
    }
    checks.push({ id, step: current, description, ok, detail });
    console.log(`${ok ? "ok  " : "FAIL"}  ${id}  ${description}${detail ? `  (${detail})` : ""}`);
    if (!ok) throw new Error(`check ${id} failed: ${description}`);
  };

  const recordFailure = (message) => {
    if (checks.every((c) => c.ok)) {
      checks.push({ id: "step-failed", step: current, description: message.split("\n")[0], ok: false, detail: "" });
    }
  };

  const finish = (endState) => {
    const passed = checks.length > 0 && checks.every((c) => c.ok);
    writeFileSync(
      join(out, "script.json"),
      JSON.stringify({ feature, passed, url: page.url(), endState, checks, screenshots }, null, 2),
    );
  };

  return { chapter, goto, click, viewport, shot, check, recordFailure, finish };
}

export async function run(feature, argv, body) {
  const { webUrl, out, cdpUrl } = parseArgs(argv);
  mkdirSync(out, { recursive: true });
  const { page, close } = await openPage(cdpUrl);
  page.setDefaultTimeout(CHECK_TIMEOUT_MS);
  const steps = runner(feature, page, out, Boolean(cdpUrl));
  let failure = "";
  try {
    const endState = await body({ page, webUrl, ...steps });
    steps.finish(endState);
    console.log(`script passed; it ended at: ${endState}`);
  } catch (error) {
    failure = error.message;
    steps.recordFailure(failure);
    await steps.shot("failure").catch(() => {});
    steps.finish(`stopped: ${failure}`);
    console.error(failure);
  }
  await close();
  process.exit(failure ? 1 : 0);
}
