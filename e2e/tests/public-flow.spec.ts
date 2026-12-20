import { expect, test } from "@playwright/test";

test("visitor goes from the home page to a meeting's transcript section", async ({
  page,
}) => {
  await test.step("home page lists the agencies", async () => {
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toContainText(
      "board meetings",
    );
    await expect(
      page.getByRole("list", { name: "Agencies" }).getByRole("listitem"),
    ).toHaveCount(6);
  });

  const vctc = page.getByRole("link", { name: /VCTC/ });

  await test.step("carousel scrolls VCTC into view", async () => {
    await page.getByRole("button", { name: "Scroll forward" }).click();
    await expect(vctc).toBeInViewport();
  });

  await test.step("agency page opens from the card", async () => {
    await vctc.click();
    await expect(page).toHaveURL(/\/agencies\/vctc$/);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      "Ventura County Transportation Commission",
    );
  });

  await test.step("latest past meeting opens", async () => {
    await page
      .getByRole("list", { name: "Past meetings" })
      .getByRole("link")
      .first()
      .click();
    await expect(page).toHaveURL(/\/meetings\/[0-9a-f-]{36}$/);
    await expect(page.getByRole("region", { name: "Agenda" })).toBeVisible();
  });

  await test.step("on-page link jumps to the transcript section", async () => {
    await page
      .getByRole("navigation", { name: "On this page" })
      .getByRole("link", { name: "Recording and transcript" })
      .click();
    await expect(page).toHaveURL(/#transcript$/);
    await expect(
      page.getByRole("region", { name: "Recording and transcript" }),
    ).toBeInViewport();
    await page.waitForTimeout(1500);
  });
});
