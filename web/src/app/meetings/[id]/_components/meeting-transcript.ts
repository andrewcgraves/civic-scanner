import { apiBaseUrl } from "@/lib/api/config";
import type {
  MeetingDetail,
  Recording,
  TranscriptSegment,
} from "@/lib/api/client";

import { recordingId } from "./meeting-sections";

const BLOCK_MS = 60_000;
const JUMP_INTERVAL_MS = 15 * 60_000;
const MAX_OFFSET_MS = 24 * 60 * 60_000;

export interface Sentence {
  startMs: number;
  text: string;
}

interface TimedBlock {
  startMs: number;
  id: string;
  text: string;
  firstSentence: number;
  sentences: Sentence[];
}

export interface MeetingAudio {
  src: string;
  recordingUrl: string;
  sentences: Sentence[];
  durationMs: number;
}

interface TranscriptLayout {
  blocks: TimedBlock[];
  untimed: { id: string; text: string } | null;
  jumps: TimedBlock[];
}

export interface MeetingTranscript extends TranscriptLayout {
  sectionId: string;
  label: string;
  summary: string | null;
  sourceUrl: string;
  audio: MeetingAudio | null;
}

function isUsableOffset(ms: number): boolean {
  return Number.isFinite(ms) && ms >= 0 && ms <= MAX_OFFSET_MS;
}

function collapseSpace(text: string): string {
  return text.replace(/\s+/g, " ");
}

function joinText(parts: string[]): string {
  return collapseSpace(parts.join(" "));
}

function layoutSegments(
  segments: readonly TranscriptSegment[],
  prefix: string,
): TranscriptLayout {
  const spoken = segments
    .map((segment) => ({
      startMs: segment.startMs,
      text: typeof segment.text === "string" ? segment.text.trim() : "",
    }))
    .filter((segment) => segment.text !== "");

  const timed = spoken
    .filter((segment) => isUsableOffset(segment.startMs))
    .sort((a, b) => a.startMs - b.startMs);
  const untimedText = spoken
    .filter((segment) => !isUsableOffset(segment.startMs))
    .map((segment) => segment.text);

  const groups: Pick<TimedBlock, "startMs" | "firstSentence" | "sentences">[] =
    [];
  for (const [index, segment] of timed.entries()) {
    const sentence = {
      startMs: segment.startMs,
      text: collapseSpace(segment.text),
    };
    const current = groups.at(-1);
    if (
      current === undefined ||
      segment.startMs >= current.startMs + BLOCK_MS
    ) {
      groups.push({
        startMs: segment.startMs,
        firstSentence: index,
        sentences: [sentence],
      });
    } else {
      current.sentences.push(sentence);
    }
  }

  const blocks = groups.map((group) => ({
    startMs: group.startMs,
    id: `${prefix}-${Math.floor(group.startMs / 1000)}`,
    text: joinText(group.sentences.map((sentence) => sentence.text)),
    firstSentence: group.firstSentence,
    sentences: group.sentences,
  }));

  const jumps: TimedBlock[] = [];
  for (const block of blocks) {
    const previous = jumps.at(-1);
    if (
      previous === undefined ||
      Math.floor(block.startMs / JUMP_INTERVAL_MS) >
        Math.floor(previous.startMs / JUMP_INTERVAL_MS)
    ) {
      jumps.push(block);
    }
  }

  return {
    blocks,
    untimed:
      untimedText.length === 0
        ? null
        : { id: `${prefix}-untimed`, text: joinText(untimedText) },
    jumps: jumps.length < 2 ? [] : jumps,
  };
}

function lastEndMs(segments: readonly TranscriptSegment[]): number {
  return segments.reduce(
    (latest, { endMs }) =>
      Number.isFinite(endMs) && endMs > latest ? endMs : latest,
    0,
  );
}

function recordingAudio(
  { audioPath, sourceUrl }: Recording,
  segments: readonly TranscriptSegment[],
  blocks: readonly TimedBlock[],
): MeetingAudio | null {
  const sentences = blocks.flatMap((block) => block.sentences);
  const last = sentences.at(-1);
  if (!audioPath || last === undefined) {
    return null;
  }
  return {
    src: `${apiBaseUrl}${audioPath}`,
    recordingUrl: sourceUrl,
    sentences,
    durationMs: Math.max(lastEndMs(segments), last.startMs),
  };
}

function buildTranscript(
  recording: Recording,
  recordingNumber: number,
  label: string,
  audioOn: boolean,
): MeetingTranscript | null {
  const { transcript, sourceUrl } = recording;
  if (transcript === null) {
    return null;
  }
  const { summary, segments } = transcript;
  const layout = layoutSegments(
    segments,
    `transcript-${String(recordingNumber)}`,
  );
  return {
    ...layout,
    sectionId: `${recordingId(recordingNumber)}-transcript`,
    label,
    summary,
    sourceUrl,
    audio: audioOn ? recordingAudio(recording, segments, layout.blocks) : null,
  };
}

export function meetingTranscript(
  { recordings }: Pick<MeetingDetail, "recordings">,
  { transcriptsOn, audioOn }: { transcriptsOn: boolean; audioOn: boolean },
): MeetingTranscript | null {
  const [only, ...others] = recordings;
  if (!transcriptsOn || only === undefined || others.length > 0) {
    return null;
  }
  return buildTranscript(only, 1, "the recording", audioOn);
}

export function recordingTranscript(
  recording: Recording,
  recordingNumber: number,
): MeetingTranscript | null {
  return buildTranscript(
    recording,
    recordingNumber,
    `recording ${String(recordingNumber)}`,
    false,
  );
}
