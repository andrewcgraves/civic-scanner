#!/usr/bin/env node
import { DESKTOP, PHONE, run } from "../scripts/drive-lib.mjs";

const PAST_MEETING = "22222222-2222-4222-8222-222222222222";
const UPCOMING_MEETING = "11111111-1111-4111-8111-111111111111";
const CANCELLED_MEETING = "66666666-6666-4666-8666-666666666666";
const BLOCKED_MEETING = "77777777-7777-4777-8777-777777777777";
const BLOCKED_VIDEO = "https://www.youtube.com/watch?v=verify-seed-made-up-video";
const NO_TRANSCRIPT_COMING =
  "Agendawire cannot make a transcript of this recording, because the site that hosts it does not let us download the audio.";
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
  const agenda = page.locator("#agenda details");
  const agendaLabel = async () => (await agenda.locator("summary").innerText()).trim();
  const timeline = page.getByRole("list", { name: "Timeline" });
  const timelineSteps = async (selector) =>
    (await timeline.locator(`${selector} > p:first-of-type`).allInnerTexts()).map((text) => text.replace(/\s+/g, " ").trim());
  const timelineReads = async (current, all) => {
    const marked = await timelineSteps('li[aria-current="step"]');
    const labels = (await timelineSteps("li")).map((text) => text.split(": ").pop());
    return { ok: marked.join() === current && labels.join() === all.join(), detail: `marked [${marked}], steps [${labels}]` };
  };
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

  await check("breadcrumb", "the breadcrumb's LA Metro link goes to LA Metro", async () => {
    const href = await page.locator("header").getByRole("link", { name: "LA Metro", exact: true }).getAttribute("href");
    return { ok: href === "/agencies/la-metro", detail: href };
  });
  await check("jump-links", "every time in the transcript and the rail links to that time", async () => {
    const wrong = await page.locator('a[href^="#transcript-1-"]').evaluateAll((links) =>
      links
        .map((link) => [link.innerText.match(/\d+:\d\d(:\d\d)?/)?.[0], Number(link.getAttribute("href").split("-").pop())])
        .filter(([text, seconds]) => text && text.split(":").reduce((sum, part) => sum * 60 + Number(part), 0) !== seconds)
        .map(([text, seconds]) => `${text} goes to ${seconds}s`),
    );
    return { ok: wrong.length === 0, detail: wrong.join(", ") };
  });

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

  await click(agenda.locator("summary"));
  await check("phone-agenda", "the agenda opens, says Hide agenda and fits the phone", async () => {
    const extra = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    const label = await agendaLabel();
    return { ok: label === "Hide agenda" && extra <= 0, detail: `"${label}", ${extra}px too wide` };
  });
  await shot("phone-agenda", agenda);

  await viewport(DESKTOP);
  await check("desktop-rail-returns", "back at desktop width the rail is visible again", async () =>
    (await rail.count()) === 1,
  );

  await chapter("Other states", "An upcoming meeting, one with a blocked recording and a cancelled one");
  await goto(`${webUrl}/meetings/${UPCOMING_MEETING}`);
  await check("upcoming-timeline", "an upcoming meeting is at Agenda found, with the meeting still ahead", () =>
    timelineReads("Latest: Agenda found", ["Agenda found", "Meeting", "Recording", "Transcript and summary"]),
  );
  await shot("upcoming");
  await goto(`${webUrl}/meetings/${BLOCKED_MEETING}`);
  const recording = page.getByRole("region", { name: "Recording and transcript" });
  await check("blocked-transcript", "a recording its host blocks says no transcript is coming, not that one is on the way", async () => {
    const text = await recording.innerText();
    const promised = (await page.locator("main").innerText()).includes("not ready yet");
    return { ok: text.includes(NO_TRANSCRIPT_COMING) && !promised, detail: text.replace(/\s+/g, " ") };
  });
  await check("blocked-link", "the blocked recording's section links to the video", async () => {
    const href = await recording.getByRole("link", { name: /Watch or listen to the recording/ }).getAttribute("href");
    return { ok: href === BLOCKED_VIDEO, detail: href };
  });
  await check("blocked-timeline", "the blocked recording's timeline says the transcript is not available", async () => {
    const [label, note] = await timeline.locator("li").last().locator("p").allInnerTexts();
    return { ok: label.endsWith("Transcript") && note === "Not available", detail: `${label.replace(/\s+/g, " ")}, ${note}` };
  });
  await shot("blocked-recording", recording);
  await goto(`${webUrl}/meetings/${CANCELLED_MEETING}`);
  await check("cancelled-timeline", "a cancelled meeting's timeline stops at Cancelled", () =>
    timelineReads("Stopped: Cancelled", ["Agenda found", "Cancelled"]),
  );
  await shot("cancelled");

  return `meeting ${CANCELLED_MEETING}, desktop width`;
});
