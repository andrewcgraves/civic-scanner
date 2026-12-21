#!/usr/bin/env node
import { DESKTOP, PHONE, run } from "../../verify/scripts/drive-lib.mjs";

const PAST_MEETING = "22222222-2222-4222-8222-222222222222";
const OUTLINE = "On this page";
const RAIL = `nav[aria-label="${OUTLINE}"]`;
const NEAR_TOP_PX = 200;

await run("meeting-page", process.argv.slice(2), async (steps) => {
  const { page, webUrl, chapter, goto, click, viewport, shot, check } = steps;
  const rail = page.locator(RAIL).filter({ visible: true });
  const disclosure = page.locator("details").filter({ has: page.locator("summary", { hasText: OUTLINE }) });
  const railLink = (name) => rail.getByRole("link", { name, exact: true });
  const currentRailLinks = async () =>
    (await rail.locator('a[aria-current="location"]').allInnerTexts()).map((text) => text.trim());
  const topOf = (id) => page.locator(`[id="${id}"]`).evaluate((element) => Math.round(element.getBoundingClientRect().top));
  const hash = () => page.evaluate(() => location.hash);
  const jumped = async (expectedHash, expectedCurrent) => {
    const current = await currentRailLinks();
    const at = await hash();
    return {
      ok: at === expectedHash && current.join("|") === expectedCurrent.join("|"),
      detail: `hash ${at}, current [${current.join(", ")}]`,
    };
  };

  await goto(`${webUrl}/`);
  await chapter("Open the meeting", "Home page to a meeting with a transcript");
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

  await chapter("Outline rail", "Desktop width");
  await check("rail-visible", "the On this page rail is visible at desktop width", async () =>
    (await rail.count()) === 1,
  );
  await check("rail-entries", "the rail lists What happened, Transcript and ten times", async () => {
    const labels = await rail.locator("a").allInnerTexts();
    const times = await rail.locator('ul[aria-label="Times in the transcript"] a').count();
    return {
      ok: labels.includes("What happened") && labels.includes("Transcript") && times === 10,
      detail: `${labels.length} links, ${times} times`,
    };
  });
  await check("rail-none-current", "at the top of the page no rail link is marked current", async () =>
    (await currentRailLinks()).length === 0,
  );
  await shot("rail-top");

  await click(railLink("Transcript"));
  await check("rail-transcript", "Transcript jumps to the transcript and is the only current link", () =>
    jumped("#recording-1-transcript", ["Transcript"]),
  );

  await click(railLink("1:00:00"));
  await check("rail-time", "1:00:00 jumps to that time, near the top, and is the only current link", async () => {
    const result = await jumped("#transcript-1-3600", ["1:00:00"]);
    const top = await topOf("transcript-1-3600");
    return { ok: result.ok && top >= 0 && top <= NEAR_TOP_PX, detail: `${result.detail}, top ${top}px` };
  });
  await shot("rail-time");

  await click(railLink("Back to top"));
  await check("rail-back-to-top", "Back to top returns to the top and clears the current link", () =>
    jumped("#main", []),
  );

  await chapter("Outline disclosure", "Phone width");
  await viewport(PHONE);
  await check("phone-disclosure", "at 390px the rail is hidden and the disclosure is shown", async () => ({
    ok: (await rail.count()) === 0 && (await disclosure.isVisible()),
    detail: `${await rail.count()} visible rails`,
  }));
  await shot("phone-closed", disclosure);

  await click(disclosure.locator("summary"));
  await check("phone-disclosure-opens", "the disclosure opens", async () =>
    disclosure.evaluate((element) => element.open),
  );
  await shot("phone-open", disclosure);

  await click(disclosure.getByRole("link", { name: "What happened", exact: true }));
  await check("phone-what-happened", "What happened jumps to that section, near the top", async () => {
    const at = await hash();
    const top = await topOf("what-happened");
    return { ok: at === "#what-happened" && top >= 0 && top <= NEAR_TOP_PX, detail: `hash ${at}, top ${top}px` };
  });
  await shot("phone-what-happened");

  await viewport(DESKTOP);
  await check("desktop-rail-returns", "back at desktop width the rail is visible again", async () =>
    (await rail.count()) === 1,
  );

  return `meeting ${PAST_MEETING} at #what-happened, desktop width, rail visible`;
});
