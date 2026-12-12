import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { AgencyLogo, hasAgencyLogo } from "./agency-logo";
import { AgencyMark } from "./agency-mark";

const SEEDED_SLUGS = ["la-metro", "metrolink", "octa", "rctc", "sbcta", "vctc"];

describe("AgencyLogo", () => {
  it.each(SEEDED_SLUGS)("has a mark for %s", (slug) => {
    expect(hasAgencyLogo(slug)).toBe(true);

    const { container } = render(<AgencyLogo slug={slug} />);

    const svg = container.querySelector("svg");
    expect(svg).toHaveAttribute("aria-hidden", "true");
    expect(svg).toHaveAttribute("data-agency-logo", slug);
    expect(svg?.querySelector("rect")).toHaveAttribute("fill", "currentColor");
    expect(svg?.querySelectorAll("mask path").length).toBeGreaterThan(0);
  });

  it("renders nothing for an agency without a mark", () => {
    expect(hasAgencyLogo("toString")).toBe(false);

    const { container } = render(<AgencyLogo slug="toString" />);

    expect(container).toBeEmptyDOMElement();
  });

  it("gives each rendered logo its own mask", () => {
    const { container } = render(
      <>
        <AgencyLogo slug="la-metro" />
        <AgencyLogo slug="la-metro" />
      </>,
    );

    const ids = Array.from(container.querySelectorAll("mask")).map(
      (mask) => mask.id,
    );
    expect(new Set(ids).size).toBe(2);
    for (const rect of container.querySelectorAll("rect")) {
      expect(ids).toContain(
        rect.getAttribute("mask")?.replace(/^url\(#(.*)\)$/, "$1"),
      );
    }
  });
});

describe("AgencyMark", () => {
  it("shows the logo when the agency has one", () => {
    const { container } = render(
      <AgencyMark slug="octa" name="Orange County" size="row" />,
    );

    expect(container.querySelector("[data-agency-logo='octa']")).not.toBeNull();
  });

  it("falls back to a monogram of the name's initials", () => {
    const { container } = render(
      <AgencyMark
        slug="new-agency"
        name="Port of Long Beach Harbor Commission"
        size="header"
      />,
    );

    expect(container.querySelector("svg")).toBeNull();
    const monogram = container.querySelector("[aria-hidden='true']");
    expect(monogram).toHaveTextContent(/^PLB$/);
  });

  it("splits hyphenated names into words", () => {
    const { container } = render(
      <AgencyMark slug="x" name="Gold Coast-transit" size="row" />,
    );

    expect(container).toHaveTextContent(/^GCT$/);
  });
});
