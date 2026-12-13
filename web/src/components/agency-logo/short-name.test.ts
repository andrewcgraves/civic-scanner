import { describe, expect, it } from "vitest";

import { agencyShortName } from "./short-name";

describe("agencyShortName", () => {
  it("uses the acronym riders know for agencies with long names", () => {
    expect(
      agencyShortName({
        slug: "sbcta",
        name: "San Bernardino County Transportation Authority",
      }),
    ).toBe("SBCTA");
  });

  it("falls back to the agency's name", () => {
    expect(agencyShortName({ slug: "metrolink", name: "Metrolink" })).toBe(
      "Metrolink",
    );
  });
});
