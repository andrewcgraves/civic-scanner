import { render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { agency } from "@/test-support/api";

import { AgencyCarousel } from "./agency-carousel";

const SBCTA = agency({
  id: "3c1d7e0a-6f4b-4b8e-8f1a-2d9c5e7b4a03",
  slug: "sbcta",
  name: "San Bernardino County Transportation Authority",
  website: "https://www.gosbcta.com",
});

const NO_WEBSITE = agency({
  id: "9a2b4c6d-1e3f-4a5b-8c7d-0e1f2a3b4c05",
  slug: "no-site",
  name: "Desert Transit",
  website: "ftp://desert.example.org",
});

describe("AgencyCarousel", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it.each([true, false])(
    "keeps the looped copies out of the tab order and accessibility tree (agency pages %s)",
    (linkToAgencyPages) => {
      vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(
        256,
      );
      const { container } = render(
        <AgencyCarousel
          agencies={[SBCTA]}
          linkToAgencyPages={linkToAgencyPages}
        />,
      );

      expect(screen.getAllByRole("link")).toHaveLength(1);
      const copies = container.querySelectorAll("li[aria-hidden] a");
      expect(copies).toHaveLength(2);
      for (const copy of copies) {
        expect(copy).toHaveAttribute("tabindex", "-1");
      }
    },
  );

  it("shows the short name, website and full name on each card", () => {
    render(<AgencyCarousel agencies={[SBCTA]} linkToAgencyPages />);

    const card = screen.getByRole("link", { name: /SBCTA/ });
    expect(card).toHaveAttribute("href", "/agencies/sbcta");
    expect(within(card).getByText("gosbcta.com")).toBeInTheDocument();
    expect(
      within(card).getByText("San Bernardino County Transportation Authority"),
    ).toBeInTheDocument();
  });

  it("shows a monogram and no website for an agency without a logo or web address", () => {
    render(
      <AgencyCarousel agencies={[NO_WEBSITE]} linkToAgencyPages={false} />,
    );

    const item = screen.getByRole("listitem");
    expect(within(item).getByText("Desert Transit")).toBeInTheDocument();
    expect(within(item).queryByRole("link")).not.toBeInTheDocument();
  });

  it("shows the empty state without agencies", () => {
    render(<AgencyCarousel agencies={[]} linkToAgencyPages />);

    expect(screen.getByText("No agencies are covered yet.")).toBeVisible();
  });
});
