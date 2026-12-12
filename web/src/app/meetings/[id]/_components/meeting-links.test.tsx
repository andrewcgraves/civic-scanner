import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Agenda, MeetingDetail } from "@/lib/api/client";

import { MeetingLinks } from "./meeting-links";

const AGENDA: Agenda = {
  version: 1,
  documentUrl: "https://metro.legistar.com/agenda.pdf",
  summary: null,
  changeNote: null,
  foundAt: "2027-01-13T18:30:00Z",
};

const MEETING = {
  sourceUrl: "https://www.metro.net/about/board/",
  agency: { name: "LA Metro" },
  agenda: AGENDA,
} as MeetingDetail;

function agendaCard() {
  return screen.getByRole("link", { name: /Read the original agenda/ });
}

function meetingCard() {
  return screen.getByRole("link", {
    name: /View this meeting on LA Metro's site/,
  });
}

describe("MeetingLinks", () => {
  it("makes the agenda and the meeting page two whole-card external links", () => {
    render(<MeetingLinks meeting={MEETING} />);

    expect(agendaCard()).toHaveAttribute("href", AGENDA.documentUrl);
    expect(agendaCard()).toHaveAttribute("rel", "external noopener noreferrer");
    expect(agendaCard()).toHaveTextContent(
      "AgendaRead the original agendaFound on Wednesday, January 13, 2027 at 10:30 AM PST↗ (leaves Civic Scanner)",
    );
    expect(meetingCard()).toHaveAttribute("href", MEETING.sourceUrl);
    expect(meetingCard()).toHaveTextContent(
      "Meeting pageView this meeting on LA Metro's sitemetro.net↗ (leaves Civic Scanner)",
    );
  });

  it("names the version of a revised agenda", () => {
    render(
      <MeetingLinks
        meeting={{ ...MEETING, agenda: { ...AGENDA, version: 3 } }}
      />,
    );

    expect(agendaCard()).toHaveTextContent(/^Agenda, version 3Read/);
  });

  it("shows only the meeting page while there is no agenda", () => {
    render(<MeetingLinks meeting={{ ...MEETING, agenda: null }} />);

    expect(screen.getAllByRole("link")).toEqual([meetingCard()]);
  });

  it("leaves out an address that is not a web link", () => {
    const { container } = render(
      <MeetingLinks
        meeting={{
          ...MEETING,
          sourceUrl: "javascript:alert(1)",
          agenda: { ...AGENDA, documentUrl: "ftp://example.com/a" },
        }}
      />,
    );

    expect(container).toBeEmptyDOMElement();
  });
});
