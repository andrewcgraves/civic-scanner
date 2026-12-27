import { describe, expect, it } from "vitest";

import type { Recording, TranscriptSegment } from "@/lib/api/client";

import { meetingAudio } from "./meeting-audio";

function recording(segments: TranscriptSegment[]): Recording {
  return {
    sourceUrl: "https://metro.granicus.com/player/clip/1",
    transcript: { summary: null, segments },
    audioPath: "/recordings/r1/audio",
  };
}

const SPOKEN = recording([
  { startMs: 61_500, endMs: 64_000, text: " Item\n one. " },
  { startMs: 0, endMs: 4000, text: "Good morning." },
]);

describe("meetingAudio", () => {
  it("has the audio address, the sentences in order and the length", () => {
    expect(meetingAudio(SPOKEN)).toEqual({
      src: "http://localhost:8080/v1/recordings/r1/audio",
      recordingUrl: SPOKEN.sourceUrl,
      sentences: [
        { startMs: 0, text: "Good morning." },
        { startMs: 61_500, text: "Item one." },
      ],
      durationMs: 64_000,
    });
  });

  it("ends no earlier than its last sentence starts", () => {
    const odd = recording([
      { startMs: 9000, endMs: null as unknown as number, text: "Adjourned." },
    ]);

    expect(meetingAudio(odd)?.durationMs).toBe(9000);
  });

  it.each([
    ["no recording", null],
    ["no transcript", { ...SPOKEN, transcript: null }],
    ["an empty audio path", { ...SPOKEN, audioPath: "" }],
    [
      "no timed sentence",
      recording([{ startMs: -1, endMs: 0, text: "Lost." }]),
    ],
  ])("is nothing with %s", (_case, value) => {
    expect(meetingAudio(value)).toBeNull();
  });

  it("is nothing without an audio path", () => {
    const { sourceUrl, transcript } = SPOKEN;

    expect(meetingAudio({ sourceUrl, transcript })).toBeNull();
  });
});
