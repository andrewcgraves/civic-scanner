import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { AgencyLogo, hasAgencyLogo } from "./agency-logo";
import { AgencyMark } from "./agency-mark";

const SLUGS_WITH_MARKS = [
  "la-metro",
  "lossan",
  "metrolink",
  "octa",
  "rctc",
  "sandag",
  "sbcta",
  "vctc",
];

describe("AgencyLogo", () => {
  it.each(SLUGS_WITH_MARKS)("has a mark for %s", (slug) => {
    expect(hasAgencyLogo(slug)).toBe(true);

    const { container } = render(<AgencyLogo slug={slug} />);

    const svg = container.querySelector("svg");
    expect(svg).toHaveAttribute("aria-hidden", "true");
    expect(svg).toHaveAttribute("data-agency-logo", slug);
    expect(svg?.querySelectorAll("path")).toHaveLength(1);
    expect(svg?.querySelector("path")).toHaveAttribute("fill", "currentColor");
  });

  it("renders nothing for an agency without a mark", () => {
    expect(hasAgencyLogo("toString")).toBe(false);

    const { container } = render(<AgencyLogo slug="toString" />);

    expect(container).toBeEmptyDOMElement();
  });

  it("draws without ids, so a hidden earlier page cannot capture a reference", () => {
    const { container } = render(
      <>
        {SLUGS_WITH_MARKS.map((slug) => (
          <AgencyLogo key={slug} slug={slug} />
        ))}
      </>,
    );

    expect(container.querySelector("[id]")).toBeNull();
    expect(container.innerHTML).not.toMatch(/url\(#/);
  });

  it("closes hairline gaps only on marks that need it", () => {
    const { container } = render(
      <>
        <AgencyLogo slug="sbcta" />
        <AgencyLogo slug="la-metro" />
      </>,
    );

    const [sbcta, laMetro] = container.querySelectorAll("path");
    expect(sbcta).toHaveAttribute("stroke", "currentColor");
    expect(laMetro).not.toHaveAttribute("stroke");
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
