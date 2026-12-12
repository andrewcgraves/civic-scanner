import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Agenda, MeetingStatus } from "@/lib/api/client";

import { AGENDA_COPY, AgendaSection } from "./agenda-section";
import { AGENDA_CHANGES_ID, AGENDA_SECTION_ID } from "./meeting-sections";

const AGENDA: Agenda = {
  version: 1,
  documentUrl: "https://metro.legistar.com/agenda.pdf",
  summary:
    "The board will vote on the budget.\n\nIt will also hear public comment.",
  changeNote: null,
  foundAt: "2027-01-13T18:30:00Z",
};

function renderAgenda(
  agenda: Agenda | null,
  status: MeetingStatus = "scheduled",
  folded = false,
) {
  render(
    <AgendaSection
      agenda={agenda}
      agencyName="LA Metro"
      status={status}
      folded={folded}
    />,
  );
  return screen.getByRole("region", { name: "Agenda" });
}

describe("AgendaSection", () => {
  it("says no agenda has been found when there is none", () => {
    const section = renderAgenda(null);

    expect(section).toHaveAttribute("id", AGENDA_SECTION_ID);
    expect(within(section).getByText("No agenda yet")).toBeInTheDocument();
    expect(
      within(section).getByText(
        /Civic Scanner has not found an agenda for this meeting\./,
      ),
    ).toBeInTheDocument();
    expect(within(section).queryByRole("link")).not.toBeInTheDocument();
  });

  it("does not promise an agenda for a cancelled meeting without one", () => {
    const section = renderAgenda(null, "cancelled");

    expect(within(section).getByText("No agenda")).toBeInTheDocument();
    expect(
      within(section).getByText(
        "Civic Scanner did not find an agenda for this meeting before it was cancelled.",
      ),
    ).toBeInTheDocument();
    expect(within(section).queryByText(/will appear here/)).toBeNull();
  });

  it("shows the summary as plain text with no AI note or box of its own", () => {
    const section = renderAgenda(AGENDA);

    expect(
      within(section).getByText("The board will vote on the budget."),
    ).toBeInTheDocument();
    expect(
      within(section).getByText("It will also hear public comment."),
    ).toBeInTheDocument();
    expect(within(section).queryByText(/Written by AI/)).toBeNull();
    expect(within(section).queryByRole("link")).toBeNull();
    expect(within(section).queryByText(/is not a web link/)).toBeNull();
    expect(
      screen.queryByRole("region", { name: /What changed/ }),
    ).not.toBeInTheDocument();
  });

  it("keeps the truncation line of a summary of a long agenda", () => {
    renderAgenda({
      ...AGENDA,
      summary:
        "The board will vote on the budget.\nThis summary covers only the first part of the agenda.",
    });

    expect(
      screen.getByText(
        "This summary covers only the first part of the agenda.",
      ),
    ).toBeInTheDocument();
  });

  it("says so while the summary is not written yet", () => {
    renderAgenda({ ...AGENDA, summary: null });

    const section = screen.getByRole("region", { name: "Agenda" });
    expect(
      within(section).getByText(AGENDA_COPY.summaryNotReady),
    ).toBeInTheDocument();
  });

  it("shows the change note of a revised agenda apart from the summary", () => {
    renderAgenda({
      ...AGENDA,
      version: 3,
      changeNote: "Item 14 was added.",
    });

    const changes = screen.getByRole("region", {
      name: "What changed in version 3",
    });
    expect(changes).toHaveAttribute("id", AGENDA_CHANGES_ID);
    expect(within(changes).getByText("Item 14 was added.")).toBeInTheDocument();
    expect(within(changes).queryByText(/Written automatically/)).toBeNull();
    expect(
      within(changes).queryByText("The board will vote on the budget."),
    ).toBeNull();
  });

  it("says no description of the change is available without claiming nothing changed", () => {
    renderAgenda({ ...AGENDA, version: 2, changeNote: null });

    const changes = screen.getByRole("region", {
      name: "What changed in version 2",
    });
    expect(changes).toHaveAttribute("id", AGENDA_CHANGES_ID);
    expect(changes).toHaveTextContent(
      "The agency revised this agenda. No description of what changed from version 1 is available; the original agenda shows the current version in full.",
    );
    expect(changes).not.toHaveTextContent(/nothing changed/i);
  });

  it("does not link a document URL that is not a web address", () => {
    const section = renderAgenda({
      ...AGENDA,
      documentUrl: "javascript:alert(1)",
    });

    expect(within(section).queryByRole("link")).not.toBeInTheDocument();
    expect(
      within(section).getByText(
        "The address LA Metro gave for the original agenda is not a web link, so it cannot be opened from here.",
      ),
    ).toBeInTheDocument();
  });

  it("folds the agenda behind a button and links the original once a recording leads the page", () => {
    const section = renderAgenda(
      { ...AGENDA, version: 3, changeNote: "Item 14 was added." },
      "held",
      true,
    );

    expect(section).toHaveAttribute("id", AGENDA_SECTION_ID);
    expect(
      within(section).getByRole("heading", { level: 3, name: "Agenda" }),
    ).toBeInTheDocument();
    expect(
      within(section).getByRole("link", {
        name: /Original agenda, version 3/,
      }),
    ).toHaveAttribute("href", AGENDA.documentUrl);
    expect(within(section).getByText(AGENDA_COPY.foldedLead)).toBeVisible();
    const details = section.querySelector("details");
    expect(details).not.toBeNull();
    expect(details).not.toHaveAttribute("open");
    expect(within(section).getByText(AGENDA_COPY.show)).toBeInTheDocument();
    expect(
      within(section).getByText("The board will vote on the budget."),
    ).not.toBeVisible();
    expect(within(section).getByText("Item 14 was added.")).not.toBeVisible();
  });

  it("names an unversioned original agenda plainly when folded", () => {
    const section = renderAgenda(AGENDA, "held", true);

    expect(
      within(section).getByRole("link", { name: /^Original agenda/ }),
    ).toHaveTextContent(/^Original agenda(?!,)/);
  });

  it("falls back to the full section when folded without an agenda", () => {
    const section = renderAgenda(null, "held", true);

    expect(within(section).getByText("No agenda yet")).toBeInTheDocument();
    expect(section.querySelector("details")).toBeNull();
  });
});
