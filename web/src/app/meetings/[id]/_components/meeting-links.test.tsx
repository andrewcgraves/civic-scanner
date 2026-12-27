import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Agenda, MeetingDetail, Recording } from "@/lib/api/client";

import { MeetingLinks } from "./meeting-links";

const AGENDA: Agenda = {
  version: 1,
  documentUrl: "https://metro.legistar.com/agenda.pdf",
  summary: null,
  changeNote: null,
  foundAt: "2027-01-13T18:30:00Z",
};

const RECORDING: Recording = {
  sourceUrl: "https://metro.granicus.com/player/clip/1",
  transcript: null,
};

const MEETING = {
  sourceUrl: "https://www.metro.net/about/board/",
  agency: { name: "LA Metro" },
  agenda: AGENDA,
  recordings: [] as Recording[],
} as MeetingDetail;

function linkNames(): string[] {
  return screen
    .getAllByRole("link")
    .map((link) => link.textContent.replace(" (leaves Agendawire)", ""));
}

describe("MeetingLinks", () => {
  it("lists the recording, the original agenda and the meeting page on one line", () => {
    render(
      <MeetingLinks
        meeting={{ ...MEETING, recordings: [RECORDING] }}
        transcriptsOn
      />,
    );

    expect(
      screen.getByRole("list", { name: "Links for this meeting" }),
    ).toBeInTheDocument();
    expect(linkNames()).toEqual([
      "Watch the recording↗",
      "Original agenda↗",
      "LA Metro's meeting page↗",
    ]);
    const [recording, agenda, page] = screen.getAllByRole("link");
    expect(recording).toHaveAttribute("href", RECORDING.sourceUrl);
    expect(agenda).toHaveAttribute("href", AGENDA.documentUrl);
    expect(agenda).toHaveAttribute("rel", "external noopener noreferrer");
    expect(page).toHaveAttribute("href", MEETING.sourceUrl);
  });

  it("leaves out the recording while transcripts are off or there are several", () => {
    const { unmount } = render(
      <MeetingLinks
        meeting={{ ...MEETING, recordings: [RECORDING] }}
        transcriptsOn={false}
      />,
    );
    expect(linkNames()).not.toContain("Watch the recording↗");
    unmount();

    render(
      <MeetingLinks
        meeting={{ ...MEETING, recordings: [RECORDING, RECORDING] }}
        transcriptsOn
      />,
    );
    expect(linkNames()).not.toContain("Watch the recording↗");
  });

  it("puts the way to listen first, even without any link", () => {
    const { rerender } = render(
      <MeetingLinks meeting={MEETING} transcriptsOn listen="Listen" />,
    );
    expect(
      screen.getAllByRole("listitem").map((item) => item.textContent)[0],
    ).toBe("Listen");
    expect(screen.getAllByText("·")).toHaveLength(2);

    rerender(
      <MeetingLinks
        meeting={{ ...MEETING, sourceUrl: "", agenda: null }}
        transcriptsOn
        listen="Listen"
      />,
    );
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(screen.queryByText("·")).toBeNull();
  });

  it("names the version of a revised agenda", () => {
    render(
      <MeetingLinks
        meeting={{ ...MEETING, agenda: { ...AGENDA, version: 3 } }}
        transcriptsOn
      />,
    );

    expect(linkNames()).toContain("Original agenda, version 3↗");
  });

  it("shows only the meeting page while there is no agenda", () => {
    render(
      <MeetingLinks meeting={{ ...MEETING, agenda: null }} transcriptsOn />,
    );

    expect(linkNames()).toEqual(["LA Metro's meeting page↗"]);
  });

  it("leaves out an address that is not a web link", () => {
    const { container } = render(
      <MeetingLinks
        meeting={{
          ...MEETING,
          sourceUrl: "javascript:alert(1)",
          agenda: { ...AGENDA, documentUrl: "ftp://example.com/a" },
          recordings: [{ ...RECORDING, sourceUrl: "file:///clip" }],
        }}
        transcriptsOn
      />,
    );

    expect(container).toBeEmptyDOMElement();
  });
});
