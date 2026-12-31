#!/usr/bin/env node
import { DESKTOP, PHONE, run } from "../scripts/drive-lib.mjs";

const SLUGS = ["la-metro", "lossan", "metrolink", "octa", "rctc", "sbcta", "sandag", "vctc"];
const COMING_SOON = SLUGS.slice(1);
const OPENED_FROM_LIST = [
  { slug: "lossan", shortName: "LOSSAN", name: "LOSSAN Rail Corridor Agency", website: "http://lossan.org" },
  { slug: "sandag", shortName: "SANDAG", name: "San Diego Association of Governments", website: "https://www.sandag.org" },
];
const EDGE_PX = 2;
const SETTLE_MS = 200;
const WATCH_MS = 1500;
const MAX_PAGES = 12;

await run("agency-list", process.argv.slice(2), async (steps) => {
  const { page, webUrl, chapter, goto, click, viewport, shot, check } = steps;
  const problems = [];
  page.on("console", (message) => message.type() === "error" && problems.push(message.text()));
  page.on("pageerror", (error) => problems.push(error.message));
  page.on("response", (response) => response.status() >= 500 && problems.push(`${response.status()} ${response.url()}`));

  const carousel = page.locator('ul[aria-label="Agencies"]');
  const cards = carousel.locator('a[href^="/agencies/"]');
  const button = (name) => page.getByRole("button", { name, exact: true });
  const back = button("Scroll back");
  const forward = button("Scroll forward");
  const pause = button("Pause scrolling");
  const start = button("Start scrolling");
  const agenciesLink = page.getByRole("navigation", { name: "Primary" }).getByRole("link", { name: "Agencies", exact: true });
  const rows = page.locator('main li:has(a[href^="/agencies/"])');
  const slugsOf = (links) =>
    links.evaluateAll((elements) => elements.map((element) => element.getAttribute("href").split("/").pop()));
  const position = () => carousel.evaluate((element) => element.scrollLeft);
  const settle = async () => {
    let previous = await position();
    for (let still = 0; still < 2; ) {
      await page.waitForTimeout(SETTLE_MS);
      const now = await position();
      still = now === previous ? still + 1 : 0;
      previous = now;
    }
  };
  const pageUntilDisabled = async (arrow) => {
    let presses = 0;
    while (presses < MAX_PAGES && (await arrow.isEnabled())) {
      await click(arrow);
      await settle();
      presses += 1;
    }
    return presses;
  };
  const inView = (card) =>
    card.evaluate((element, edge) => {
      const box = element.getBoundingClientRect();
      return box.left >= -edge && box.right <= window.innerWidth + edge;
    }, EDGE_PX);
  const atEnd = async (presses, disabled, enabled, card) => {
    const visible = await inView(card);
    const ok = presses > 0 && (await disabled.isDisabled()) && (await enabled.isEnabled()) && visible;
    return { ok, detail: `${presses} presses, scrolled ${Math.round(await position())}px, card in view ${visible}` };
  };
  const travel = async () => {
    const before = await position();
    await page.waitForTimeout(WATCH_MS);
    return Math.round((await position()) - before);
  };
  const badgesOnPage = () => page.locator("main").getByText("Coming soon", { exact: true }).count();
  const noSidewaysScroll = () => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);

  await viewport(DESKTOP);
  await goto(`${webUrl}/`);
  await cards.first().hover();
  await chapter("Home page", "The carousel at its start");
  await check("home-heading", "the home page heading is shown", async () =>
    page.getByRole("heading", { level: 1, name: /Follow your transportation agency.s board meetings/ }).isVisible(),
  );
  await check("home-cards", `the carousel has the ${SLUGS.length} agencies in order`, async () => {
    const slugs = await slugsOf(cards);
    return { ok: slugs.join() === SLUGS.join(), detail: slugs.join(", ") };
  });
  await check("home-start", "at the start only Scroll back is disabled and LA Metro is in view", async () => {
    const at = await position();
    const ok = at <= EDGE_PX && (await back.isDisabled()) && (await forward.isEnabled()) && (await inView(cards.first()));
    return { ok, detail: `scrolled ${Math.round(at)}px` };
  });
  await check("home-no-badges", "the home page has no Coming soon badge", async () => (await badgesOnPage()) === 0);
  await shot("home-start", carousel);
  await pause.focus();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await check("card-focus", "Tab reaches the first card and marks it visibly", async () => {
    const mark = await cards.first().evaluate((element) => {
      const { outlineStyle, outlineWidth, boxShadow } = getComputedStyle(element);
      return { focused: element === document.activeElement, outline: `${outlineStyle} ${outlineWidth}`, boxShadow };
    });
    const visible = !/^none| 0px$/.test(mark.outline) || mark.boxShadow !== "none";
    return { ok: mark.focused && visible, detail: `focused ${mark.focused}, outline ${mark.outline}` };
  });

  await chapter("Page forward", "To the last agency");
  const forwardPresses = await pageUntilDisabled(forward);
  await check("carousel-end", "paging forward ends at VCTC with only Scroll forward disabled", () =>
    atEnd(forwardPresses, forward, back, cards.last()),
  );
  await shot("carousel-end", carousel);

  await chapter("Page back", "To the first agency");
  const backPresses = await pageUntilDisabled(back);
  await check("carousel-back", "paging back ends at LA Metro with only Scroll back disabled", () =>
    atEnd(backPresses, back, forward, cards.first()),
  );
  await shot("carousel-back", carousel);

  await chapter("Automatic scroll", "Pause it and start it again");
  await check("arrows-stop-scroll", "using the arrows stopped the automatic scroll", async () => {
    const moved = await travel();
    return { ok: moved === 0 && (await start.isVisible()), detail: `moved ${moved}px` };
  });
  const checkMoving = (id, description) =>
    check(id, description, async () => {
      const moved = await travel();
      return { ok: moved > 0 && (await pause.isVisible()), detail: `moved ${moved}px in ${WATCH_MS}ms` };
    });
  await click(start);
  await checkMoving("scroll-runs", "the carousel scrolls by itself");
  await click(pause);
  await check("scroll-paused", "Pause scrolling stops it", async () => {
    const moved = await travel();
    return { ok: moved === 0 && (await start.isVisible()), detail: `moved ${moved}px in ${WATCH_MS}ms` };
  });
  await shot("scroll-paused", carousel);
  await click(start);
  await checkMoving("scroll-restarts", "Start scrolling moves it again");

  await chapter("Agency list", "/agencies with its Coming soon badges");
  await click(agenciesLink);
  await check("list-page", `/agencies opens and lists the ${SLUGS.length} agencies`, async () => {
    const slugs = await slugsOf(rows.locator('a[href^="/agencies/"]'));
    const heading = await page.getByRole("heading", { level: 1, name: "Agencies", exact: true }).isVisible();
    return { ok: heading && slugs.join() === SLUGS.join(), detail: slugs.join(", ") };
  });
  await check("list-badges", `exactly the ${COMING_SOON.length} agencies without meetings say Coming soon`, async () => {
    const badged = await slugsOf(
      rows.filter({ has: page.getByText("Coming soon", { exact: true }) }).locator('a[href^="/agencies/"]'),
    );
    return { ok: badged.join() === COMING_SOON.join() && (await badgesOnPage()) === COMING_SOON.length, detail: badged.join(", ") };
  });
  await check("list-note", "the note explains the badge", async () =>
    page.getByText(/Agencies marked .Coming soon. are not connected yet/).isVisible(),
  );
  await check("list-logos", "every agency shows its own logo", async () => {
    const logos = await rows.locator("[data-agency-logo]").evaluateAll((marks) =>
      marks.filter((mark) => mark.getBoundingClientRect().width > 0).map((mark) => mark.getAttribute("data-agency-logo")),
    );
    return { ok: logos.join() === SLUGS.join(), detail: logos.join(", ") };
  });
  await check("agency-names", "every agency's page is headed with its name from the list", async () => {
    const listed = await rows.locator('a[href^="/agencies/"]').evaluateAll((links) =>
      links.map((link) => [link.getAttribute("href"), link.querySelector(".t-title").textContent]),
    );
    const wrong = [];
    for (const [href, name] of listed) {
      const html = await (await page.request.get(webUrl + href)).text();
      const heading = await page.evaluate((text) => new DOMParser().parseFromString(text, "text/html").querySelector("h1")?.textContent, html);
      if (heading !== name) wrong.push(`${href}: "${heading}", listed as "${name}"`);
    }
    return { ok: listed.length === SLUGS.length && wrong.length === 0, detail: wrong.join(", ") };
  });
  await shot("agencies-list", rows.nth(3));

  await chapter("Open Metrolink", "From the list");
  await click(rows.locator('a[href="/agencies/metrolink"]'));
  await check("metrolink-page", "the Metrolink page opens", async () => {
    const heading = await page.getByRole("heading", { level: 1, name: "Metrolink", exact: true }).isVisible();
    const path = new URL(page.url()).pathname;
    return { ok: heading && path === "/agencies/metrolink", detail: path };
  });
  await shot("metrolink");

  for (const { slug, shortName, name, website } of OPENED_FROM_LIST) {
    await chapter(`Open ${shortName}`, "From the list");
    await click(agenciesLink);
    await click(rows.locator(`a[href="/agencies/${slug}"]`));
    await check(`${slug}-page`, `the ${shortName} page opens and links to its website`, async () => {
      const heading = await page.getByRole("heading", { level: 1, name, exact: true }).isVisible();
      const linked = await page.getByRole("link", { name: /^Agency website/ }).getAttribute("href");
      const path = new URL(page.url()).pathname;
      return { ok: heading && path === `/agencies/${slug}` && linked === website, detail: `${path}, website ${linked}` };
    });
    await shot(slug);
  }

  await viewport(PHONE);
  await goto(`${webUrl}/`);
  await cards.first().hover();
  await chapter("Phone carousel", "390 px wide, paged to its end");
  await check("phone-start", "at 390px the carousel starts at LA Metro and the page does not scroll sideways", async () =>
    (await back.isDisabled()) && (await inView(cards.first())) && (await noSidewaysScroll()),
  );
  await shot("phone-start", carousel);
  const phonePresses = await pageUntilDisabled(forward);
  await check("phone-end", "at 390px paging forward ends at VCTC with only Scroll forward disabled", () =>
    atEnd(phonePresses, forward, back, cards.last()),
  );
  await shot("phone-end", carousel);
  await check("no-errors", "no console error and no 5xx response during the run", async () => ({
    ok: problems.length === 0,
    detail: problems.join(" | "),
  }));

  return "home page at 390px, carousel at VCTC";
});
