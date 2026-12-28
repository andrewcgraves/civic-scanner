#!/usr/bin/env node
import { DESKTOP, PHONE, run } from "../scripts/drive-lib.mjs";

const PAST_MEETING = "22222222-2222-4222-8222-222222222222";
const HOUR_SECONDS = 3600;
const HOUR_SENTENCE = 60;
const SEEK_TOLERANCE_SECONDS = 4;
const RECORDING_SECONDS = 8985;
const SLIDER_TOLERANCE_SECONDS = 60;
const SCROLL_TICKS = 10;

await run("meeting-audio", process.argv.slice(2), async (steps) => {
  const { page, webUrl, chapter, goto, click, viewport, shot, check } = steps;
  const button = (name) => page.getByRole("button", { name }).filter({ visible: true });
  const dock = page.locator("section[aria-label='Audio player']");
  const sheet = page.locator("dialog[aria-label='Audio player']");
  const spoken = page.locator("span[data-sentence][aria-current='true']");
  const media = () =>
    page.locator("audio").evaluate(({ currentTime, paused, playbackRate, networkState }) => ({
      currentTime,
      paused,
      playbackRate,
      networkState,
    }));
  const near = (seconds, expected) => seconds >= expected - 1 && seconds <= expected + SEEK_TOLERANCE_SECONDS;
  const audioRequests = [];
  page.on("request", (request) => {
    if (/\/recordings\/[^/]+\/audio/.test(request.url())) audioRequests.push(request.url());
  });
  const highlighted = async (sentence) => {
    const marked = await spoken.evaluateAll((lines) => lines.map((line) => Number(line.dataset.sentence)));
    return { ok: marked.join() === String(sentence), detail: `highlighted sentence [${marked}]` };
  };
  const lineOnScreen = () =>
    spoken.evaluate((line) => {
      const { top, bottom } = line.getBoundingClientRect();
      const dockTop = document.querySelector("[data-audio-dock]").getBoundingClientRect().top;
      return { ok: top >= 0 && bottom <= dockTop, detail: `line at ${Math.round(top)}px, player at ${Math.round(dockTop)}px` };
    });

  await goto(`${webUrl}/agencies/la-metro`);
  await chapter("Listen to a meeting", "Open a past meeting from its agency page");
  await click(page.locator(`a[href="/meetings/${PAST_MEETING}"]`).first());
  await check("listen-offered", "the meeting page offers Listen", async () => (await button("Listen").count()) === 1);
  await check("nothing-loads-first", "no audio is requested and no player shows before Listen", async () => ({
    ok: audioRequests.length === 0 && (await dock.count()) === 0,
    detail: `${audioRequests.length} audio requests`,
  }));
  await shot("before-listen");

  await click(button("Listen"));
  await check("listen-plays", "Listen opens the player at the bottom and the audio plays", async () => {
    const { currentTime, paused } = await media();
    return { ok: (await dock.isVisible()) && !paused && currentTime > 0.5, detail: `playing at ${currentTime.toFixed(1)}s` };
  });
  await check("first-sentence", "the first sentence is highlighted", () => highlighted(0));
  await shot("playing");

  await chapter("Seek with the slider", "Click its upper half, then its lower half");
  const slider = dock.getByRole("slider");
  for (const [half, down, along] of [
    ["upper", 0.2, 0.3],
    ["lower", 0.8, 0.6],
  ]) {
    const { x, y, width, height } = await slider.boundingBox();
    await page.mouse.move(x + width * along, y + height * down, { steps: 8 });
    await page.mouse.click(x + width * along, y + height * down);
    await check(`slider-${half}-half`, `clicking the ${half} half of the slider moves the audio there`, async () => {
      const { currentTime } = await media();
      const expected = RECORDING_SECONDS * along;
      return {
        ok: Math.abs(currentTime - expected) <= SLIDER_TOLERANCE_SECONDS,
        detail: `at ${currentTime.toFixed(0)}s, expected about ${expected.toFixed(0)}s`,
      };
    });
  }
  await shot("slider");

  await chapter("Follow the transcript", "Jump to a time, then let it play on");
  await click(page.locator(`a[data-sentence][href="#transcript-1-${HOUR_SECONDS}"]`));
  await check("timestamp-jumps", "choosing 1:00:00 moves the audio there and highlights that sentence", async () => {
    const { currentTime, paused } = await media();
    const line = await highlighted(HOUR_SENTENCE);
    return {
      ok: !paused && near(currentTime, HOUR_SECONDS) && line.ok,
      detail: `playing at ${currentTime.toFixed(1)}s, ${line.detail}`,
    };
  });
  await check("line-on-screen", "the highlighted sentence is on screen, above the player", lineOnScreen);
  await shot("jumped");

  const beforeSkip = (await media()).currentTime;
  for (let skip = 0; skip < 3; skip += 1) await click(button("Forward 15 seconds"));
  await check("skip-forward", "Forward 15 seconds, three times, moves the audio 45 seconds", async () => {
    const moved = (await media()).currentTime - beforeSkip;
    return { ok: moved >= 45 && moved < 60, detail: `moved ${moved.toFixed(1)}s` };
  });
  await click(button("Speed 1 times"));
  await click(button("Speed 1.5 times"));
  await check("speed", "the speed button reaches 2x and the audio plays at 2x", async () => ({
    ok: (await media()).playbackRate === 2 && (await button("Speed 2 times").count()) === 1,
    detail: `playback rate ${(await media()).playbackRate}`,
  }));
  await check("highlight-moves-on", "the highlight moves to the next sentence as the audio reaches it", async () => {
    const { currentTime } = await media();
    const line = await highlighted(HOUR_SENTENCE + 1);
    return { ok: line.ok && currentTime >= HOUR_SECONDS + 60, detail: `at ${currentTime.toFixed(1)}s, ${line.detail}` };
  });

  for (let tick = 0; tick < SCROLL_TICKS; tick += 1) {
    await page.mouse.wheel(0, -250);
    await page.waitForTimeout(30);
  }
  await check("scroll-lets-go", "scrolling away stops following and offers a way back", async () =>
    (await button(/^Back to 1:01:/).count()) === 1,
  );
  await shot("scrolled-away");
  await click(button(/^Back to 1:01:/));
  await check("back-to-line", "the way back returns to the highlighted sentence and follows again", async () => {
    const line = await lineOnScreen();
    return { ok: line.ok && (await button("Following").count()) === 1, detail: line.detail };
  });

  await click(dock.getByRole("button", { name: "Pause" }));
  await check("pause", "Pause stops the audio", async () => (await media()).paused);
  await click(button("Close player"));
  await check("close-resume", "closing the player leaves a button to resume from the same time", async () =>
    (await dock.count()) === 0 && (await button(/^Resume from 1:01:/).count()) === 1,
  );

  await chapter("On a phone", "Resume, then open the full controls");
  await viewport(PHONE);
  await click(button(/^Resume from 1:01:/));
  await check("phone-resumes", "the audio resumes from where it stopped", async () => {
    const { currentTime, paused } = await media();
    return { ok: !paused && currentTime >= HOUR_SECONDS + 60, detail: `playing at ${currentTime.toFixed(1)}s` };
  });
  await shot("phone-dock");
  await click(button("Open player"));
  await check("phone-sheet", "the full controls open and fit the phone", async () => {
    const extra = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    return { ok: (await sheet.evaluate((dialog) => dialog.open)) && extra <= 0, detail: `${extra}px too wide` };
  });
  await shot("phone-sheet");
  await click(button("Close full controls"));
  await check("phone-sheet-closes", "closing the full controls keeps the audio playing", async () =>
    !(await sheet.evaluate((dialog) => dialog.open)) && !(await media()).paused,
  );

  await chapter("Leaving the page", "Playback stops");
  await viewport(DESKTOP);
  const leaving = await page.locator("audio").elementHandle();
  await click(page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "LA Metro" }));
  await check("stops-on-leaving", "going back to LA Metro stops the audio", async () => ({
    ok: (await page.getByRole("heading", { level: 1, name: "LA Metro" }).count()) === 1 && (await leaving.evaluate((audio) => audio.paused)),
    detail: page.url(),
  }));

  await chapter("When the audio fails", "The request is blocked on purpose, then allowed");
  await page.route("**/recordings/*/audio", (route) => route.abort("aborted"));
  await goto(`${webUrl}/meetings/${PAST_MEETING}`);
  await click(button("Listen"));
  await check("failure-message", "a failed load says so and links to the recording", async () =>
    (await dock.getByRole("alert").innerText()) === "The audio could not be loaded." &&
    (await dock.getByRole("link", { name: /Watch the recording/ }).count()) === 1,
  );
  await shot("failed");
  await page.unroute("**/recordings/*/audio");
  await click(dock.getByRole("button", { name: "Play", exact: true }));
  await check("failure-retry", "Play tries again and the audio plays", async () => {
    const { currentTime, paused } = await media();
    return { ok: !paused && currentTime > 0.5, detail: `playing at ${currentTime.toFixed(1)}s` };
  });

  return `meeting ${PAST_MEETING}, desktop width, playing`;
});
