import { render, screen, within } from "@testing-library/react";
import { assert, describe, expect, it } from "vitest";

import { AgencyMeetingList } from "./agency-meeting-list";

const BOARD = {
  id: "11111111-1111-4111-8111-111111111111",
  title: "Board of Directors",
  startsAt: "2027-01-20T17:00:00Z",
  status: "cancelled" as const,
  sourceUrl: "https://metro.legistar.com/m/1",
};
const FINANCE = {
  id: "22222222-2222-4222-8222-222222222222",
  title: "Finance Committee",
  startsAt: "2027-01-08T17:00:00Z",
  status: "held" as const,
};
const MEETINGS = [BOARD, FINANCE];

const NOW = new Date("2027-01-15T12:00:00Z");

describe("AgencyMeetingList", () => {
  it("shows a scheduled meeting whose date has passed as date passed, not scheduled", () => {
    render(
      <AgencyMeetingList
        label="Meetings"
        now={NOW}
        meetings={[
          {
            id: "33333333-3333-4333-8333-333333333333",
            title: "Planning Committee",
            startsAt: "2027-01-15T11:59:59Z",
            status: "scheduled",
          },
          {
            id: "44444444-4444-4444-8444-444444444444",
            title: "Audit Committee",
            startsAt: "2027-01-15T12:00:00Z",
            status: "scheduled",
          },
        ]}
        linkToMeetings
      />,
    );

    const items = within(
      screen.getByRole("list", { name: "Meetings" }),
    ).getAllByRole("listitem");
    expect(items).toHaveLength(2);
    const [passed, upcoming] = items;
    assert(passed && upcoming);
    expect(passed).toHaveTextContent("Planning CommitteeDate passed");
    expect(passed).not.toHaveTextContent("Scheduled");
    expect(within(passed).getByText("Date passed")).toHaveClass(
      "bg-surface-muted",
    );
    expect(upcoming).toHaveTextContent("Audit CommitteeScheduled");
    expect(within(upcoming).getByText("Scheduled")).toHaveClass(
      "bg-scheduled-surface",
    );
  });

  it("links each meeting to its page", () => {
    render(
      <AgencyMeetingList
        label="Upcoming meetings"
        now={NOW}
        meetings={MEETINGS}
        linkToMeetings
      />,
    );

    const list = screen.getByRole("list", { name: "Upcoming meetings" });
    const links = within(list).getAllByRole("link");
    expect(links.map((link) => link.getAttribute("href"))).toEqual([
      "/meetings/11111111-1111-4111-8111-111111111111",
      "/meetings/22222222-2222-4222-8222-222222222222",
    ]);
    expect(links[0]).toHaveTextContent(
      "Board of DirectorsCancelledWednesday, January 20, 2027 at 9:00 AM PST",
    );
    expect(links[0]?.querySelector("time")).toHaveAttribute(
      "dateTime",
      "2027-01-20T17:00:00Z",
    );
  });

  it("lists meetings without links to their pages", () => {
    render(
      <AgencyMeetingList
        label="Past meetings"
        now={NOW}
        meetings={MEETINGS}
        linkToMeetings={false}
      />,
    );

    const items = within(
      screen.getByRole("list", { name: "Past meetings" }),
    ).getAllByRole("listitem");
    expect(items).toHaveLength(2);
    const [cancelled, held] = items;
    assert(cancelled && held);
    expect(cancelled).toHaveTextContent(
      "Board of DirectorsCancelledWednesday, January 20, 2027 at 9:00 AM PST",
    );
    expect(within(cancelled).getByRole("link")).toHaveAttribute(
      "href",
      "https://metro.legistar.com/m/1",
    );
    expect(held).toHaveTextContent("Finance CommitteeHeld");
    expect(within(held).queryByRole("link")).not.toBeInTheDocument();
  });

  it("encodes meeting ids in links", () => {
    render(
      <AgencyMeetingList
        label="Past meetings"
        now={NOW}
        meetings={[{ ...FINANCE, id: "../../evil?x=1#y" }]}
        linkToMeetings
      />,
    );

    expect(screen.getByRole("link")).toHaveAttribute(
      "href",
      "/meetings/..%2F..%2Fevil%3Fx%3D1%23y",
    );
  });

  it("leaves out a meeting's own page when its address is not a web link", () => {
    render(
      <AgencyMeetingList
        label="Past meetings"
        now={NOW}
        meetings={[{ ...BOARD, sourceUrl: "javascript:alert(1)" }]}
        linkToMeetings={false}
      />,
    );

    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(
      screen.queryByText(/Meeting page on the agency/),
    ).not.toBeInTheDocument();
  });
});
