import { describe, expect, it } from "vitest";

import { agency, webhookSubscriptionWithSecret } from "./api";

describe("fixtures", () => {
  it("apply overrides over the defaults", () => {
    expect(agency({ slug: "big-bear" })).toEqual({
      id: "6e37b2a6-08c1-4ac7-9374-a859aa9fb342",
      slug: "big-bear",
      name: "LA Metro",
      website: "https://www.metro.net",
    });
    expect(
      webhookSubscriptionWithSecret({ secret: "whsec_other" }),
    ).toMatchObject({
      agency: "la-metro",
      secret: "whsec_other",
    });
  });
});
