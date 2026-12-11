import { describe, expect, it } from "vitest";

import { routes } from "./routes";

const ID = "8b0e6c43-3f3b-4f39-9a31-2a1f7c1a9e10";

describe("routes", () => {
  it("encodes agency slugs and meeting ids into their pages", () => {
    expect(routes.agency("la-metro")).toBe("/agencies/la-metro");
    expect(routes.agency("a b/c")).toBe("/agencies/a%20b%2Fc");
    expect(routes.agencyFeed("la-metro")).toBe("/agencies/la-metro/feed.xml");
    expect(routes.meeting("m/1")).toBe("/meetings/m%2F1");
  });

  it("puts subscriptions under the dashboard", () => {
    expect(routes.dashboard).toBe("/dashboard");
    expect(routes.subscriptions).toBe("/dashboard/subscriptions");
    expect(routes.newSubscription).toBe("/dashboard/subscriptions/new");
    expect(routes.subscription(ID)).toBe(`/dashboard/subscriptions/${ID}`);
    expect(routes.editSubscription(ID)).toBe(
      `/dashboard/subscriptions/${ID}/edit`,
    );
  });

  it.each([
    [routes.dashboard, "/auth/sign-in?returnTo=%2Fdashboard"],
    [
      routes.subscriptions,
      "/auth/sign-in?returnTo=%2Fdashboard%2Fsubscriptions",
    ],
    [routes.billing, "/auth/sign-in?returnTo=%2Fbilling"],
    [routes.submitAgency, "/auth/sign-in?returnTo=%2Fsubmit-agency"],
    [
      routes.agencySubmissions,
      "/auth/sign-in?returnTo=%2Fadmin%2Fagency-submissions",
    ],
  ])("signs in and returns to %s", (page, expected) => {
    expect(routes.signIn(page)).toBe(expected);
  });
});
