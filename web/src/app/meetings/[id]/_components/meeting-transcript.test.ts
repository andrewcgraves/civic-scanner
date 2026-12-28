import { describe, expect, it } from "vitest";

import type { Recording, TranscriptSegment } from "@/lib/api/client";

import {
  type MeetingTranscript,
  meetingTranscript,
  recordingTranscript,
} from "./meeting-transcript";

const MINUTE = 60_000;
const DAY = 24 * 60 * MINUTE;
const ALL_ON = { transcriptsOn: true, audioOn: true };

function seg(startMs: number, text: string): TranscriptSegment {
  return { startMs, endMs: startMs + 5000, text };
}

function recording(segments: TranscriptSegment[]): Recording {
  return {
    sourceUrl: "https://metro.granicus.com/player/clip/1",
    transcript: { summary: "The board met.", segments },
    audioPath: "/recordings/r1/audio",
  };
}

function transcriptOf(value: Recording): MeetingTranscript {
  const transcript = meetingTranscript({ recordings: [value] }, ALL_ON);
  if (transcript === null) {
    throw new Error("needs a transcript");
  }
  return transcript;
}

const SPOKEN = recording([
  { startMs: 61_500, endMs: 64_000, text: " Item\n one. " },
  { startMs: 0, endMs: 4000, text: "Good morning." },
]);

describe("meetingTranscript", () => {
  it("describes the meeting's only recording", () => {
    expect(transcriptOf(SPOKEN)).toMatchObject({
      sectionId: "recording-1-transcript",
      label: "the recording",
      summary: "The board met.",
      sourceUrl: SPOKEN.sourceUrl,
    });
  });

  it.each([
    ["no recording", []],
    ["several recordings", [SPOKEN, SPOKEN]],
    ["no transcript yet", [{ ...SPOKEN, transcript: null }]],
  ])("is nothing with %s", (_case, recordings) => {
    expect(meetingTranscript({ recordings }, ALL_ON)).toBeNull();
  });

  it("is nothing while transcripts are off", () => {
    expect(
      meetingTranscript(
        { recordings: [SPOKEN] },
        { transcriptsOn: false, audioOn: true },
      ),
    ).toBeNull();
  });
});

describe("the layout of a transcript", () => {
  it("groups segments into one-minute blocks named by their first second", () => {
    const { blocks, untimed, jumps } = transcriptOf(
      recording([
        seg(0, "Call to order."),
        seg(20_000, "Roll call."),
        seg(61_500, "Item one."),
        seg(3_723_999, "Adjourned."),
      ]),
    );

    expect(blocks).toMatchObject([
      { startMs: 0, id: "transcript-1-0", text: "Call to order. Roll call." },
      { startMs: 61_500, id: "transcript-1-61", text: "Item one." },
      { startMs: 3_723_999, id: "transcript-1-3723", text: "Adjourned." },
    ]);
    expect(untimed).toBeNull();
    expect(jumps.map((jump) => jump.id)).toEqual([
      "transcript-1-0",
      "transcript-1-3723",
    ]);
  });

  it("gives each block its sentences and the place of the first in the whole", () => {
    const { blocks } = transcriptOf(
      recording([
        seg(61_500, "Item\n one."),
        seg(0, " Call to order. "),
        seg(10_000, "  "),
        seg(20_000, "Roll call."),
      ]),
    );

    expect(
      blocks.map(({ firstSentence, sentences }) => ({
        firstSentence,
        sentences,
      })),
    ).toEqual([
      {
        firstSentence: 0,
        sentences: [
          { startMs: 0, text: "Call to order." },
          { startMs: 20_000, text: "Roll call." },
        ],
      },
      { firstSentence: 2, sentences: [{ startMs: 61_500, text: "Item one." }] },
    ]);
  });

  it("starts a block at exactly one minute after the previous block", () => {
    const { blocks } = transcriptOf(
      recording([seg(0, "a"), seg(MINUTE - 1, "b"), seg(MINUTE, "c")]),
    );

    expect(blocks.map((block) => block.text)).toEqual(["a b", "c"]);
  });

  it("sorts segments that arrive out of order", () => {
    const { blocks } = transcriptOf(
      recording([seg(90_000, "third"), seg(0, "first"), seg(10_000, "second")]),
    );

    expect(blocks.map((block) => block.text)).toEqual([
      "first second",
      "third",
    ]);
  });

  it("drops empty text and collapses whitespace", () => {
    const { blocks } = transcriptOf(
      recording([
        seg(0, "  "),
        seg(1000, ""),
        { startMs: 2000, endMs: 3000, text: null as unknown as string },
        seg(4000, " Public\n comment  opens. "),
      ]),
    );

    expect(blocks).toMatchObject([
      { startMs: 4000, id: "transcript-1-4", text: "Public comment opens." },
    ]);
  });

  it.each([
    ["no segments", []],
    ["only empty segments", [seg(0, " ")]],
  ])("is empty with %s", (_case, segments) => {
    expect(transcriptOf(recording(segments))).toMatchObject({
      blocks: [],
      untimed: null,
      jumps: [],
    });
  });

  it("keeps text with a negative, huge or non-finite start apart, without a time", () => {
    const { blocks, untimed } = transcriptOf(
      recording([
        seg(-5, "negative"),
        seg(DAY + 1, "huge"),
        seg(Number.NaN, "nan"),
        seg(DAY, "last moment"),
      ]),
    );

    expect(blocks).toMatchObject([
      { startMs: DAY, id: "transcript-1-86400", text: "last moment" },
    ]);
    expect(untimed).toEqual({
      id: "transcript-1-untimed",
      text: "negative huge nan",
    });
  });

  it("offers a jump link for the first block of each quarter hour", () => {
    const { jumps } = transcriptOf(
      recording(
        Array.from({ length: 40 }, (_, minute) =>
          seg(minute * MINUTE + 1000, `minute ${String(minute)}`),
        ),
      ),
    );

    expect(jumps.map((jump) => jump.id)).toEqual([
      "transcript-1-1",
      "transcript-1-901",
      "transcript-1-1801",
    ]);
  });

  it("skips quarter hours without speech in the jump links", () => {
    const { jumps } = transcriptOf(
      recording([seg(0, "a"), seg(50 * MINUTE, "b")]),
    );

    expect(jumps.map((jump) => jump.id)).toEqual([
      "transcript-1-0",
      "transcript-1-3000",
    ]);
  });

  it("offers no jump links within a single quarter hour", () => {
    const { jumps } = transcriptOf(
      recording([seg(0, "a"), seg(14 * MINUTE, "b")]),
    );

    expect(jumps).toEqual([]);
  });
});

describe("the audio of a transcript", () => {
  it("has the audio address, the sentences in order and the length", () => {
    expect(transcriptOf(SPOKEN).audio).toEqual({
      src: "http://localhost:8080/v1/recordings/r1/audio",
      recordingUrl: SPOKEN.sourceUrl,
      sentences: [
        { startMs: 0, text: "Good morning." },
        { startMs: 61_500, text: "Item one." },
      ],
      durationMs: 64_000,
    });
  });

  it("numbers its sentences the way the blocks do", () => {
    const { blocks, audio } = transcriptOf(
      recording([
        seg(130_000, "Item two."),
        seg(-1, "Lost."),
        seg(0, "Good morning."),
        seg(5000, " "),
        seg(9000, " Roll\n call. "),
        seg(61_500, "Item one."),
        seg(70_000, "Any questions?"),
      ]),
    );

    expect(blocks.map((block) => block.sentences.length)).toEqual([2, 2, 1]);
    for (const { firstSentence, sentences } of blocks) {
      expect(
        audio?.sentences.slice(firstSentence, firstSentence + sentences.length),
      ).toEqual(sentences);
    }
  });

  it("ends no earlier than its last sentence starts", () => {
    const odd = recording([
      { startMs: 9000, endMs: null as unknown as number, text: "Adjourned." },
    ]);

    expect(transcriptOf(odd).audio?.durationMs).toBe(9000);
  });

  it.each([
    ["an empty audio path", { ...SPOKEN, audioPath: "" }],
    [
      "no audio path",
      { sourceUrl: SPOKEN.sourceUrl, transcript: SPOKEN.transcript },
    ],
    [
      "no timed sentence",
      recording([{ startMs: -1, endMs: 0, text: "Lost." }]),
    ],
  ])("is nothing with %s", (_case, value) => {
    expect(transcriptOf(value).audio).toBeNull();
  });

  it("is nothing while audio is off, leaving the transcript", () => {
    const transcript = meetingTranscript(
      { recordings: [SPOKEN] },
      { transcriptsOn: true, audioOn: false },
    );

    expect(transcript).toEqual({ ...transcriptOf(SPOKEN), audio: null });
  });
});

describe("recordingTranscript", () => {
  it("names everything after the recording's number and has no audio", () => {
    const second = recording([seg(3_723_999, "Adjourned."), seg(-1, "Lost.")]);

    expect(recordingTranscript(second, 2)).toMatchObject({
      sectionId: "recording-2-transcript",
      label: "recording 2",
      blocks: [{ id: "transcript-2-3723", text: "Adjourned." }],
      untimed: { id: "transcript-2-untimed", text: "Lost." },
      audio: null,
    });
  });

  it("is nothing before the recording has a transcript", () => {
    expect(recordingTranscript({ ...SPOKEN, transcript: null }, 2)).toBeNull();
  });
});
