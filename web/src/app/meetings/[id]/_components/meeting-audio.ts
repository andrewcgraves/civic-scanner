import { apiBaseUrl } from "@/lib/api/config";
import type { Recording, TranscriptSegment } from "@/lib/api/client";

import {
  layoutTranscript,
  type Sentence,
  transcriptAnchorPrefix,
} from "./transcript-blocks";

export interface MeetingAudio {
  src: string;
  recordingUrl: string;
  sentences: Sentence[];
  durationMs: number;
}

function lastEndMs(segments: readonly TranscriptSegment[]): number {
  return segments.reduce(
    (latest, { endMs }) =>
      Number.isFinite(endMs) && endMs > latest ? endMs : latest,
    0,
  );
}

export function meetingAudio(recording: Recording | null): MeetingAudio | null {
  const transcript = recording?.transcript ?? null;
  if (transcript === null || !recording?.audioPath) {
    return null;
  }
  const { blocks } = layoutTranscript(
    transcript.segments,
    transcriptAnchorPrefix(1),
  );
  const sentences = blocks.flatMap((block) => block.sentences);
  const last = sentences.at(-1);
  if (last === undefined) {
    return null;
  }
  return {
    src: `${apiBaseUrl}${recording.audioPath}`,
    recordingUrl: recording.sourceUrl,
    sentences,
    durationMs: Math.max(lastEndMs(transcript.segments), last.startMs),
  };
}
