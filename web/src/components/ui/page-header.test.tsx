import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PageHeader } from "./page-header";

describe("PageHeader", () => {
  it("renders only the title when nothing else is given", () => {
    const { container } = render(<PageHeader title="Agencies" />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Agencies" }),
    ).toBeVisible();
    expect(container.querySelector("header")?.children).toHaveLength(1);
  });

  it("renders breadcrumb, eyebrow, description and extra content", () => {
    render(
      <PageHeader
        title="Board meeting"
        eyebrow="LA Metro"
        description="The regular monthly meeting."
        breadcrumb={[
          { label: "Agencies", href: "/agencies" },
          { label: "Board meeting" },
        ]}
      >
        <span>Held</span>
      </PageHeader>,
    );

    expect(
      screen.getByRole("navigation", { name: "Breadcrumb" }),
    ).toBeVisible();
    expect(screen.getByText("LA Metro")).toBeVisible();
    expect(screen.getByText("The regular monthly meeting.")).toBeVisible();
    expect(screen.getByText("Held")).toBeVisible();
  });

  it("puts a mark beside a smaller title with the links under it", () => {
    render(
      <PageHeader title="LA Metro" mark={<span>logo</span>}>
        <span>Agency website</span>
      </PageHeader>,
    );

    const heading = screen.getByRole("heading", { level: 1, name: "LA Metro" });
    expect(heading.className).toMatch(/text-\[length:clamp/);
    const row = heading.parentElement?.parentElement;
    expect(row).toContainElement(screen.getByText("logo"));
    expect(heading.parentElement).toContainElement(
      screen.getByText("Agency website"),
    );
  });

  it("keeps the full-size title without a mark", () => {
    render(<PageHeader title="Agencies" />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Agencies" }).className,
    ).not.toMatch(/clamp/);
  });

  it("puts content after the meta row inside the header", () => {
    render(
      <PageHeader title="Meeting" after={<p>timeline</p>}>
        <span>date</span>
      </PageHeader>,
    );

    const header = screen.getByRole("banner");
    expect(header).toContainElement(screen.getByText("timeline"));
    expect(
      screen
        .getByText("date")
        .compareDocumentPosition(screen.getByText("timeline")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });
});
