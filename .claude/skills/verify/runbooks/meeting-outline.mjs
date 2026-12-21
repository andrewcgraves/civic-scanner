#!/usr/bin/env node
import { run } from "../scripts/drive-lib.mjs";

const PAST_MEETING = "22222222-2222-4222-8222-222222222222";
const RAIL = 'nav[aria-label="On this page"]';

await run("meeting-outline", process.argv.slice(2), async ({ page, webUrl, chapter, goto, click, check }) => {
  await goto(`${webUrl}/`);
  await chapter("meeting-outline", "Scripted: home page to a meeting with a transcript");
  await check("home-loaded", "home page lists agencies", async () =>
    page.locator('[aria-label="Agencies"]').first().isVisible(),
  );

  await click(page.locator('a[href="/agencies/la-metro"]').first());
  await check("agency-page", "LA Metro agency page opens", async () =>
    (await page.getByRole("heading", { level: 1, name: "LA Metro" }).count()) === 1,
  );

  await click(page.locator(`a[href="/meetings/${PAST_MEETING}"]`).first());
  await check("meeting-page", "past meeting page opens from the agency page", async () =>
    (await page
      .getByRole("heading", { level: 1, name: "Verify Seed Past Committee Meeting" })
      .count()) === 1,
  );

  const rail = page.locator(RAIL).filter({ visible: true });
  await check("rail-visible", "the On this page rail is visible at desktop width", async () =>
    (await rail.count()) === 1,
  );
  await check("rail-entries", "the rail lists What happened, Transcript and ten times", async () => {
    const labels = await rail.locator("a").allInnerTexts();
    const ok =
      labels.includes("What happened") &&
      labels.includes("Transcript") &&
      (await rail.locator('ul[aria-label="Times in the transcript"] a').count()) === 10;
    return { ok, detail: `${labels.length} links` };
  });
  await check("rail-none-current", "at the top of the page no rail link is marked current", async () =>
    (await rail.locator('a[aria-current="location"]').count()) === 0,
  );

  await chapter("Handoff to the agent", "Explore the outline rail with Chrome DevTools MCP");
  return `meeting ${PAST_MEETING} at the top, desktop viewport, rail visible, nothing current`;
});
