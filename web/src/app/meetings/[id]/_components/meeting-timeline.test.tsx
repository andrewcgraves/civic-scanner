import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { meetingDisplay } from "@/components/ui/meeting-status-badge";
import type { Agenda, MeetingDetail, Recording } from "@/lib/api/client";

import { meetingTimeline, type TimelineStep } from "./meeting-timeline";
import { MeetingTimeline } from "./meeting-timeline-view";

const NOW = new Date("2027-01-15T12:00:00Z");

const AGENDA: Agenda = {
  version: 1,
  documentUrl: "https://metro.legistar.com/agenda.pdf",
  summary: "Summary.",
  changeNote: null,
  foundAt: "2027-01-02T18:30:00Z",
};

function recording(
  foundAt: string | undefined,
  transcript: Recording["transcript"],
): Recording {
  return {
    sourceUrl: "https://metro.granicus.com/player/clip/1",
    ...(foundAt === undefined ? {} : { foundAt }),
    transcript,
  };
}

const UNAVAILABLE: Recording = {
  ...recording(undefined, null),
  transcriptUnavailable: true,
};

function meeting(overrides: Partial<MeetingDetail> = {}): MeetingDetail {
  return {
    id: "6f1c1d5e-0d6a-4d55-9a53-4c1f2f3c9a10",
    agency: {
      id: "0b0b5a5e-1d1d-4c4c-8a8a-7f7f7f7f7f7f",
      slug: "la-metro",
      name: "LA Metro",
      website: "https://www.metro.net",
    },
    title: "Board of Directors",
    startsAt: "2027-01-08T17:00:00Z",
    status: "held",
    agenda: AGENDA,
    recordings: [],
    ...overrides,
  };
}

function steps(detail: MeetingDetail, transcriptsOn = true) {
  return meetingTimeline(
    detail,
    meetingDisplay(detail.status, detail.startsAt, NOW),
    transcriptsOn,
  ).map((step) => [step.label, step.date ?? step.note, step.state]);
}

describe("meetingTimeline", () => {
  it("dates a first agenda from foundAt when version 1 is the latest", () => {
    expect(steps(meeting(), false)).toEqual([
      ["Agenda found", AGENDA.foundAt, "done"],
      ["Meeting held", "2027-01-08T17:00:00Z", "current"],
    ]);
  });

  it("leaves a revised agenda's first date out when the API does not give it", () => {
    expect(
      steps(meeting({ agenda: { ...AGENDA, version: 2 } }), false),
    ).toEqual([
      ["Agenda found", null, "done"],
      ["Revised, version 2", AGENDA.foundAt, "done"],
      ["Meeting held", "2027-01-08T17:00:00Z", "current"],
    ]);
  });

  it("waits on the agenda and the recording before a scheduled meeting", () => {
    expect(
      steps(
        meeting({
          agenda: null,
          status: "scheduled",
          startsAt: "2027-01-20T17:00:00Z",
        }),
      ),
    ).toEqual([
      ["Agenda", "Not found yet", "upcoming"],
      ["Meeting", "2027-01-20T17:00:00Z", "upcoming"],
      ["Recording", "After the meeting", "upcoming"],
      ["Transcript and summary", "After the recording", "upcoming"],
    ]);
  });

  it("says no agenda was found for a meeting that already took place", () => {
    expect(steps(meeting({ agenda: null }))).toEqual([
      ["Agenda", "None found", "upcoming"],
      ["Meeting held", "2027-01-08T17:00:00Z", "current"],
      ["Recording", "Not found yet", "upcoming"],
      ["Transcript and summary", "After the recording", "upcoming"],
    ]);
  });

  it("says the transcript is being made after a recording is found", () => {
    expect(
      steps(meeting({ recordings: [recording(undefined, null)] })).slice(2),
    ).toEqual([
      ["Recording found", null, "current"],
      ["Transcript", "Being made", "upcoming"],
    ]);
  });

  it("says the transcript is not available when no missing transcript is coming", () => {
    const ready = recording(undefined, { summary: "S.", segments: [] });
    expect(steps(meeting({ recordings: [UNAVAILABLE] })).slice(2)).toEqual([
      ["Recording found", null, "current"],
      ["Transcript", "Not available", "upcoming"],
    ]);
    expect(
      steps(meeting({ recordings: [ready, UNAVAILABLE] })).slice(2),
    ).toEqual([
      ["2 recordings found", null, "current"],
      ["Transcript", "Not available", "upcoming"],
    ]);
  });

  it("says the transcript is being made while one missing transcript is still coming", () => {
    expect(
      steps(
        meeting({ recordings: [UNAVAILABLE, recording(undefined, null)] }),
      ).slice(2),
    ).toEqual([
      ["2 recordings found", null, "current"],
      ["Transcript", "Being made", "upcoming"],
    ]);
  });

  it("names the transcript alone while a summary is still missing", () => {
    expect(
      steps(
        meeting({
          recordings: [
            recording("2027-01-08T23:00:00Z", {
              summary: null,
              readyAt: "2027-01-09T03:00:00Z",
              segments: [],
            }),
          ],
        }),
      ).slice(2),
    ).toEqual([
      ["Recording found", "2027-01-08T23:00:00Z", "done"],
      ["Transcript", "2027-01-09T03:00:00Z", "current"],
    ]);
  });

  it("counts several recordings and dates their transcripts by the last one ready", () => {
    const ready = (readyAt?: string) =>
      recording("2027-01-08T23:00:00Z", {
        summary: "S.",
        ...(readyAt === undefined ? {} : { readyAt }),
        segments: [],
      });
    expect(
      steps(
        meeting({
          recordings: [
            ready("2027-01-10T03:00:00Z"),
            ready(),
            ready("2027-01-09T03:00:00Z"),
          ],
        }),
      ).slice(2),
    ).toEqual([
      ["3 recordings found", "2027-01-08T23:00:00Z", "done"],
      ["Transcript and summary", "2027-01-10T03:00:00Z", "current"],
    ]);
  });

  it("stops at the cancellation and leaves out the recording", () => {
    expect(
      steps(
        meeting({
          status: "cancelled",
          cancelledAt: "2027-01-05T20:00:00Z",
          startsAt: "2027-01-20T17:00:00Z",
        }),
      ),
    ).toEqual([
      ["Agenda found", AGENDA.foundAt, "done"],
      ["Cancelled", "2027-01-05T20:00:00Z", "stopped"],
    ]);
    expect(steps(meeting({ status: "cancelled", agenda: null }))).toEqual([
      ["Cancelled", "Date not recorded", "stopped"],
    ]);
  });

  it("keeps a recording a cancelled meeting has after the cancellation", () => {
    expect(
      steps(
        meeting({
          status: "cancelled",
          recordings: [recording("2027-01-08T23:00:00Z", null)],
        }),
      ),
    ).toEqual([
      ["Agenda found", AGENDA.foundAt, "done"],
      ["Cancelled", "Date not recorded", "done"],
      ["Recording found", "2027-01-08T23:00:00Z", "current"],
      ["Transcript", "Being made", "upcoming"],
    ]);
  });
});

describe("MeetingTimeline", () => {
  const STEPS: TimelineStep[] = [
    {
      key: "agenda",
      label: "Agenda found",
      date: AGENDA.foundAt,
      note: null,
      state: "done",
    },
    {
      key: "meeting",
      label: "Meeting date passed",
      date: "2027-01-08T17:00:00Z",
      note: "Not confirmed",
      state: "current",
    },
    {
      key: "recording",
      label: "Recording",
      date: null,
      note: "Not found yet",
      state: "upcoming",
    },
  ];

  it("lists each step with its date or note and marks where the meeting is", () => {
    render(<MeetingTimeline steps={STEPS} />);

    const list = screen.getByRole("list", { name: "Timeline" });
    const items = within(list).getAllByRole("listitem");
    expect(items.map((item) => item.textContent)).toEqual([
      "Done: Agenda foundSat, Jan 2, 2027",
      "Latest: Meeting date passedFri, Jan 8, 2027. Not confirmed",
      "Not yet: RecordingNot found yet",
    ]);
    expect(items.map((item) => item.getAttribute("aria-current"))).toEqual([
      null,
      "step",
      null,
    ]);
    expect(
      items.map((item) =>
        item.querySelector("[data-reached]")?.getAttribute("data-reached"),
      ),
    ).toEqual(["true", "false", undefined]);
    expect(list).toHaveStyle({ "--steps": "3" });
  });

  it("marks a stopped step with a cross", () => {
    render(
      <MeetingTimeline
        steps={[
          {
            key: "meeting",
            label: "Cancelled",
            date: null,
            note: "Date not recorded",
            state: "stopped",
          },
        ]}
      />,
    );

    const item = screen.getByRole("listitem");
    expect(item).toHaveAttribute("aria-current", "step");
    expect(item).toHaveTextContent("×Stopped: CancelledDate not recorded");
  });
});
