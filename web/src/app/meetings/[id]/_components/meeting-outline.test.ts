import { describe, expect, it } from "vitest";

import type { MeetingDisplayKind } from "@/components/ui/meeting-status-badge";
import type { MeetingDetail, Recording } from "@/lib/api/client";

import { meetingOutline, outlineIds, outlineTrail } from "./meeting-outline";
import { meetingTranscript } from "./meeting-transcript";

const AGENDA = {
  version: 1,
  documentUrl: "https://metro.legistar.com/agenda.pdf",
  summary: "The board will vote on the budget.",
  changeNote: null,
  foundAt: "2027-01-13T18:30:00Z",
};

const MINUTE = 60_000;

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
    startsAt: "2027-01-20T17:00:00Z",
    status: "held",
    agenda: AGENDA,
    recordings: [],
    ...overrides,
  };
}

function transcribed(minutes: number[]): Recording {
  return {
    sourceUrl: "https://metro.granicus.com/player/clip/100",
    transcript: {
      summary: "Summary.",
      segments: minutes.map((minute) => ({
        startMs: minute * MINUTE,
        endMs: minute * MINUTE + 5000,
        text: `Said at minute ${String(minute)}.`,
      })),
    },
  };
}

function outlineOf(
  detail: MeetingDetail,
  display: MeetingDisplayKind,
  transcriptsOn: boolean,
) {
  return meetingOutline(detail, display, {
    transcript: meetingTranscript(detail, { transcriptsOn, audioOn: false }),
    transcriptsOn,
  });
}

describe("meetingOutline", () => {
  it("lists only the agenda when transcripts are off", () => {
    const outline = outlineOf(
      meeting({ recordings: [transcribed([0])] }),
      "held",
      false,
    );

    expect(outline).toEqual([
      { id: "agenda", label: "Agenda", children: [], times: [] },
    ]);
  });

  it("has no agenda parts before an agenda is found", () => {
    const [agenda] = outlineOf(meeting({ agenda: null }), "held", true);

    expect(agenda).toEqual({
      id: "agenda",
      label: "Agenda",
      children: [],
      times: [],
    });
  });

  it.each([
    ["a change note", { changeNote: "Item 14 was added." }],
    ["a later version", { version: 2 }],
  ])("lists what changed for %s", (_name, change) => {
    const [agenda] = outlineOf(
      meeting({ agenda: { ...AGENDA, ...change } }),
      "held",
      false,
    );

    expect(agenda?.children.map((part) => part.id)).toEqual(["agenda-changes"]);
  });

  it("puts what happened and the transcript first, then the agenda, once one recording has a transcript", () => {
    const outline = outlineOf(
      meeting({
        agenda: { ...AGENDA, version: 2 },
        recordings: [transcribed([0, 5, 16, 31, 47])],
      }),
      "held",
      true,
    );

    expect(outline.map((item) => [item.id, item.label])).toEqual([
      ["what-happened", "What happened"],
      ["recording-1-transcript", "Transcript"],
      ["agenda", "Agenda"],
    ]);
    expect(outline[2]?.children).toEqual([]);
    expect(outline[1]?.times).toEqual([
      { id: "transcript-1-0", startMs: 0 },
      { id: "transcript-1-960", startMs: 16 * MINUTE },
      { id: "transcript-1-1860", startMs: 31 * MINUTE },
      { id: "transcript-1-2820", startMs: 47 * MINUTE },
    ]);
  });

  it("leaves the agenda out after the recording when there is none", () => {
    const outline = outlineOf(
      meeting({ agenda: null, recordings: [transcribed([0])] }),
      "held",
      true,
    );

    expect(outline.map((item) => item.id)).toEqual([
      "what-happened",
      "recording-1-transcript",
    ]);
  });

  it("has no recording parts while the transcript is not ready", () => {
    const [, recording] = outlineOf(
      meeting({
        recordings: [{ sourceUrl: "https://x.test/1", transcript: null }],
      }),
      "held",
      true,
    );

    expect(recording?.children).toEqual([]);
  });

  it("lists each of several recordings", () => {
    const [, recordings] = outlineOf(
      meeting({ recordings: [transcribed([0]), transcribed([0])] }),
      "held",
      true,
    );

    expect(recordings?.label).toBe("Recordings and transcripts");
    expect(recordings?.children.map((part) => [part.id, part.label])).toEqual([
      ["recording-1", "Recording 1"],
      ["recording-2", "Recording 2"],
    ]);
  });

  it("lists the recording section with no recording yet", () => {
    const outline = outlineOf(meeting(), "scheduled", true);

    expect(outline.map((item) => item.id)).toEqual(["agenda", "transcript"]);
  });

  it("leaves out the recording section of a cancelled meeting without recordings", () => {
    const outline = outlineOf(meeting(), "cancelled", true);

    expect(outline.map((item) => item.id)).toEqual(["agenda"]);
  });
});

describe("outlineIds and outlineTrail", () => {
  const outline = outlineOf(
    meeting({
      agenda: { ...AGENDA, version: 2 },
      recordings: [transcribed([0]), transcribed([0])],
    }),
    "held",
    true,
  );
  const recordingFirst = outlineOf(
    meeting({ recordings: [transcribed([0, 16])] }),
    "held",
    true,
  );

  it("lists every anchor in page order", () => {
    expect(outlineIds(outline)).toEqual([
      "agenda",
      "agenda-changes",
      "transcript",
      "recording-1",
      "recording-2",
    ]);
    expect(outlineIds(recordingFirst)).toEqual([
      "what-happened",
      "recording-1-transcript",
      "transcript-1-0",
      "transcript-1-960",
      "agenda",
    ]);
  });

  it("leads from a section down to the current part", () => {
    expect(outlineTrail(outline, "recording-2")).toEqual([
      "transcript",
      "recording-2",
    ]);
    expect(outlineTrail(outline, "agenda-changes")).toEqual([
      "agenda",
      "agenda-changes",
    ]);
    expect(outlineTrail(outline, "agenda")).toEqual(["agenda"]);
  });

  it("counts a time as part of its transcript", () => {
    expect(outlineTrail(recordingFirst, "transcript-1-960")).toEqual([
      "recording-1-transcript",
    ]);
  });

  it("is empty with nothing current or an unknown anchor", () => {
    expect(outlineTrail(outline, undefined)).toEqual([]);
    expect(outlineTrail(outline, "elsewhere")).toEqual([]);
  });
});
