#!/usr/bin/env node
import { DESKTOP, PHONE, run } from "../scripts/drive-lib.mjs";

const HIDDEN = [
  { slug: "lossan", name: "LOSSAN" },
  { slug: "sandag", name: "SANDAG" },
];
const SHOWN = ["la-metro", "metrolink", "octa", "rctc", "sbcta", "vctc"];

await run("agency-visibility", process.argv.slice(2), async (steps) => {
  const { page, webUrl, chapter, goto, viewport, shot, check } = steps;
  const slugs = (scope) =>
    page
      .locator(`${scope} a[href^="/agencies/"]`)
      .evaluateAll((links) => links.map((link) => link.getAttribute("href").split("/").pop()));
  const listsOnlyShown = async (scope) => {
    const found = await slugs(scope);
    return { ok: found.join() === SHOWN.join(), detail: found.join(", ") };
  };
  const mentionsHidden = async () => {
    const text = await page.locator("body").innerText();
    return HIDDEN.some(({ name }) => text.includes(name));
  };
  const unhydratedStatus = async (path) => (await page.request.get(`${webUrl}${path}`)).status();

  await viewport(DESKTOP);
  await goto(`${webUrl}/`);
  await chapter("Home page", "The carousel without the hidden agencies");
  await check("home-hides", "the carousel has only the 6 public agencies", () => listsOnlyShown('ul[aria-label="Agencies"]'));
  await check("home-silent", "the home page names no hidden agency", async () => !(await mentionsHidden()));
  await shot("home.png");

  await goto(`${webUrl}/agencies`);
  await chapter("Agency list", "/agencies without the hidden agencies");
  await check("list-hides", "/agencies lists only the 6 public agencies", () => listsOnlyShown("main"));
  await check("list-silent", "/agencies names no hidden agency", async () => !(await mentionsHidden()));
  await shot("agencies.png");

  for (const { slug, name } of HIDDEN) {
    await chapter(`Open ${name}`, "By its direct link, signed out");
    await check(`${slug}-page`, `the ${name} page is not found`, async () => {
      const status = await unhydratedStatus(`/agencies/${slug}`);
      return { ok: status === 404, detail: String(status) };
    });
    await check(`${slug}-feed`, `the ${name} RSS feed is not found`, async () => {
      const status = await unhydratedStatus(`/agencies/${slug}/feed.xml`);
      return { ok: status === 404, detail: String(status) };
    });
    await goto(`${webUrl}/agencies/${slug}`);
    await check(`${slug}-silent`, `the not-found page does not name ${name}`, async () => !(await mentionsHidden()));
    await shot(`${slug}.png`);
  }

  await goto(`${webUrl}/agencies/la-metro`);
  await chapter("Open LA Metro", "A public agency still opens");
  await check("public-opens", "the LA Metro page opens with its RSS link", async () =>
    (await page.getByRole("heading", { level: 1, name: "LA Metro", exact: true }).isVisible()) &&
    (await page.getByRole("link", { name: /RSS feed/ }).isVisible()),
  );

  await viewport(PHONE);
  await goto(`${webUrl}/agencies`);
  await chapter("Phone", "/agencies at 390 px");
  await check("phone-hides", "at 390px /agencies lists only the 6 public agencies", () => listsOnlyShown("main"));
  await shot("phone.png");
});
