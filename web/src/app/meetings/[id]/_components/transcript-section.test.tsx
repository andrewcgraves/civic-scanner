import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { MeetingDisplayKind } from "@/components/ui/meeting-status-badge";
import type { MeetingDetail, MeetingStatus, Recording } from "@/lib/api/client";

import { COPY, RecordingSection, WhatHappened } from "./transcript-section";
import { TRANSCRIPT_EMPTY } from "./transcript-text";

function meeting(
  status: MeetingStatus,
  recordings: Recording[] = [],
): MeetingDetail {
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
    status,
    agenda: null,
    recordings,
  };
}

const VIDEO = "https://metro.granicus.com/player/clip/100";

const UNAVAILABLE: Recording = {
  sourceUrl: "https://www.youtube.com/watch?v=made-up-id",
  transcript: null,
  transcriptUnavailable: true,
};

function transcribed(summary: string | null): Recording {
  return {
    sourceUrl: VIDEO,
    transcript: {
      summary,
      segments: [
        { startMs: 0, endMs: 4000, text: "Good morning." },
        { startMs: 75_000, endMs: 80_000, text: "Item one is approved." },
      ],
    },
  };
}

function show(
  detail: MeetingDetail,
  display: MeetingDisplayKind = detail.status,
) {
  return Promise.resolve(
    render(<RecordingSection meeting={detail} display={display} />),
  );
}

function showWhatHappened(recording: Recording) {
  if (recording.transcript === null) {
    throw new Error("needs a transcript");
  }
  return render(
    <WhatHappened recording={recording} transcript={recording.transcript} />,
  );
}

describe("RecordingSection", () => {
  it("says a scheduled meeting has no recording yet without promising one", async () => {
    await show(meeting("scheduled"));

    const region = screen.getByRole("region", {
      name: "Recording and transcript",
    });
    expect(region).toHaveAttribute("id", "transcript");
    expect(within(region).getByText(COPY.scheduledTitle)).toBeVisible();
    expect(within(region).getByText(COPY.scheduledBody)).toBeVisible();
    expect(within(region).queryByRole("link")).toBeNull();
  });

  it("says a scheduled meeting whose date has passed has no recording, without calling it upcoming or held", async () => {
    await show(meeting("scheduled"), "date-passed");

    const region = screen.getByRole("region", {
      name: "Recording and transcript",
    });
    expect(within(region).getByText(COPY.datePassedTitle)).toBeVisible();
    expect(within(region).getByText(COPY.datePassedBody)).toBeVisible();
    expect(within(region).queryByText(COPY.scheduledTitle)).toBeNull();
    expect(region).not.toHaveTextContent(/\bheld\b|\bupcoming\b|will be/i);
  });

  it("uses the general wording for a meeting whose status is not known", async () => {
    await show(meeting("scheduled"), "other");

    expect(screen.getByText(COPY.heldTitle)).toBeVisible();
    expect(screen.queryByText(COPY.scheduledTitle)).toBeNull();
  });

  it("says a held meeting's recording is not available yet", async () => {
    await show(meeting("held"));

    expect(screen.getByText(COPY.heldTitle)).toBeVisible();
    expect(screen.getByText(COPY.heldBody)).toBeVisible();
  });

  it("renders nothing for a cancelled meeting without recordings", async () => {
    const { container } = await show(meeting("cancelled"));

    expect(container).toBeEmptyDOMElement();
  });

  it("still shows a recording that a cancelled meeting has", async () => {
    await show(meeting("cancelled", [{ sourceUrl: VIDEO, transcript: null }]));

    expect(
      screen.getByRole("region", { name: "Recording and transcript" }),
    ).toBeVisible();
    expect(screen.getByText(COPY.transcriptNotReady)).toBeVisible();
  });

  it("says the transcript is not ready without repeating the header's recording link", async () => {
    await show(meeting("held", [{ sourceUrl: VIDEO, transcript: null }]));

    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.getByText(COPY.transcriptNotReady)).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Transcript" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "Summary" })).toBeNull();
  });

  it("says no transcript is coming and links to the recording when its host refuses the download", async () => {
    await show(meeting("held", [UNAVAILABLE]));

    expect(screen.getByText(COPY.transcriptUnavailable)).toBeVisible();
    expect(screen.queryByText(COPY.transcriptNotReady)).toBeNull();
    expect(
      screen.getByRole("link", { name: /Watch or listen to the recording/ }),
    ).toHaveAttribute("href", UNAVAILABLE.sourceUrl);
  });

  it("does not offer a link for a recording address that is not a web link", async () => {
    await show(
      meeting("held", [{ sourceUrl: "javascript:alert(1)", transcript: null }]),
    );

    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.getByText(COPY.recordingNotWeb)).toBeVisible();
    expect(screen.getByText(COPY.transcriptNotReady)).toBeVisible();
  });

  it("shows a single transcribed recording in full if it is ever given one", async () => {
    await show(meeting("held", [transcribed("Part one summary.")]));

    expect(screen.getByRole("region", { name: "Summary" })).toHaveAttribute(
      "id",
      "recording-1-summary",
    );
    expect(screen.getByText("Part one summary.")).toBeVisible();
  });

  it("gives each of several recordings its own labelled block", async () => {
    const second = "https://metro.granicus.com/player/clip/101";
    const { container } = await show(
      meeting("held", [
        transcribed("Part one summary."),
        { sourceUrl: second, transcript: null },
      ]),
    );

    expect(
      screen.getByRole("region", { name: "Recordings and transcripts" }),
    ).toBeVisible();
    expect(screen.getByText("This meeting has 2 recordings.")).toBeVisible();
    const nav = screen.getByRole("navigation", {
      name: "Recordings of this meeting",
    });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toEqual(["#recording-1", "#recording-2"]);

    const first = screen.getByRole("region", { name: "Recording 1 of 2" });
    expect(first).toHaveAttribute("id", "recording-1");
    expect(
      within(first).getByRole("heading", { level: 4, name: "Summary" }),
    ).toBeVisible();
    expect(
      within(first).getByRole("region", { name: "Summary" }),
    ).toHaveAttribute("id", "recording-1-summary");
    expect(within(first).getByText("Part one summary.")).toBeVisible();
    expect(
      within(first).getByRole("link", { name: /Watch or listen/ }),
    ).toHaveAttribute("href", VIDEO);
    expect(container.querySelector("#transcript-1-0")).not.toBeNull();

    const next = screen.getByRole("region", { name: "Recording 2 of 2" });
    expect(
      within(next).getByRole("link", { name: /Watch or listen/ }),
    ).toHaveAttribute("href", second);
    expect(within(next).getByText(COPY.transcriptNotReady)).toBeVisible();
  });

  it("says which of several recordings will have no transcript", async () => {
    await show(
      meeting("held", [{ sourceUrl: VIDEO, transcript: null }, UNAVAILABLE]),
    );

    const pending = screen.getByRole("region", { name: "Recording 1 of 2" });
    expect(within(pending).getByText(COPY.transcriptNotReady)).toBeVisible();
    expect(within(pending).queryByText(COPY.transcriptUnavailable)).toBeNull();

    const refused = screen.getByRole("region", { name: "Recording 2 of 2" });
    expect(within(refused).getByText(COPY.transcriptUnavailable)).toBeVisible();
    expect(within(refused).queryByText(COPY.transcriptNotReady)).toBeNull();
    expect(
      within(refused).getByRole("link", { name: /Watch or listen/ }),
    ).toHaveAttribute("href", UNAVAILABLE.sourceUrl);
  });

  it("keeps anchors apart when two recordings have the same times", async () => {
    const { container } = await show(
      meeting("held", [transcribed(null), transcribed(null)]),
    );

    expect(container.querySelector("#transcript-1-75")).not.toBeNull();
    expect(container.querySelector("#transcript-2-75")).not.toBeNull();
    expect(
      screen.getByRole("navigation", { name: /Recordings of this meeting/ }),
    ).toBeVisible();
  });
});

describe("WhatHappened", () => {
  it("puts the summary under What happened and the transcript after it, with no AI notes", () => {
    const { container } = showWhatHappened(
      transcribed("The board approved item one.\nNo one spoke."),
    );

    const happened = screen.getByRole("region", { name: "What happened" });
    expect(happened).toHaveAttribute("id", "what-happened");
    expect(
      within(happened).getByRole("heading", { level: 2 }),
    ).toHaveTextContent("What happened");
    const summary = within(happened).getByText("The board approved item one.");
    expect(within(happened).getByText("No one spoke.")).toBeVisible();
    expect(container).not.toHaveTextContent(/Written by AI|Made automatically/);
    expect(within(happened).queryByRole("link")).toBeNull();

    const transcript = screen.getByRole("region", { name: "Transcript" });
    expect(transcript).toHaveAttribute("id", "recording-1-transcript");
    expect(
      within(transcript).getByRole("heading", { level: 2 }),
    ).toHaveTextContent("Transcript");
    expect(container.querySelector("#transcript-1-75")).toHaveTextContent(
      "Item one is approved.",
    );
    expect(
      summary.compareDocumentPosition(
        within(transcript).getByText("Good morning."),
      ) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it.each([
    ["missing", null],
    ["blank", "  \n "],
  ])("says a %s summary is not ready", (_name, summary) => {
    showWhatHappened(transcribed(summary));

    expect(screen.getByText(COPY.summaryNotReady)).toBeVisible();
  });

  it("says a transcript without segments has no text", () => {
    showWhatHappened({
      sourceUrl: VIDEO,
      transcript: { summary: null, segments: [] },
    });

    expect(screen.getByText(TRANSCRIPT_EMPTY)).toBeVisible();
  });

  it("explains a recording address that is not a web link", () => {
    showWhatHappened({
      ...transcribed("S."),
      sourceUrl: "javascript:alert(1)",
    });

    expect(screen.getByText(COPY.recordingNotWeb)).toBeVisible();
    expect(screen.queryByRole("link", { name: /Watch/ })).toBeNull();
  });
});
