import type { MeetingDisplayKind } from "@/components/ui/meeting-status-badge";
import type { Agenda, MeetingDetail, Recording } from "@/lib/api/client";

import {
  AGENDA_CHANGES_ID,
  AGENDA_SECTION_ID,
  AGENDA_SUMMARY_ID,
  RECORDING_SECTION_ID,
  hasChangeSection,
  hasRecordingSection,
  recordingId,
  recordingSectionTitle,
  recordingSummaryId,
  recordingTranscriptId,
} from "./meeting-sections";
import { layoutTranscript, transcriptAnchorPrefix } from "./transcript-blocks";

export interface OutlineTime {
  id: string;
  startMs: number;
}

export interface OutlineEntry {
  id: string;
  label: string;
  children: OutlineEntry[];
  times: OutlineTime[];
}

function entry(
  id: string,
  label: string,
  children: OutlineEntry[] = [],
  times: OutlineTime[] = [],
): OutlineEntry {
  return { id, label, children, times };
}

function agendaEntry(agenda: Agenda | null): OutlineEntry {
  if (agenda === null) {
    return entry(AGENDA_SECTION_ID, "Agenda");
  }
  const changes = hasChangeSection(agenda)
    ? [entry(AGENDA_CHANGES_ID, "What changed")]
    : [];
  return entry(AGENDA_SECTION_ID, "Agenda", [
    ...changes,
    entry(AGENDA_SUMMARY_ID, "Summary"),
  ]);
}

function recordingParts(recording: Recording): OutlineEntry[] {
  if (recording.transcript === null) {
    return [];
  }
  const { jumps } = layoutTranscript(
    recording.transcript.segments,
    transcriptAnchorPrefix(1),
  );
  return [
    entry(recordingSummaryId(1), "Summary"),
    entry(
      recordingTranscriptId(1),
      "Transcript",
      [],
      jumps.map((jump) => ({ id: jump.id, startMs: jump.startMs })),
    ),
  ];
}

function recordingEntry(meeting: MeetingDetail): OutlineEntry {
  const [first, ...others] = meeting.recordings;
  let children: OutlineEntry[] = [];
  if (first !== undefined && others.length === 0) {
    children = recordingParts(first);
  } else if (first !== undefined) {
    children = meeting.recordings.map((_recording, index) =>
      entry(recordingId(index + 1), `Recording ${String(index + 1)}`),
    );
  }
  return entry(RECORDING_SECTION_ID, recordingSectionTitle(meeting), children);
}

export function meetingOutline(
  meeting: MeetingDetail,
  display: MeetingDisplayKind,
  transcriptsOn: boolean,
): OutlineEntry[] {
  const entries = [agendaEntry(meeting.agenda)];
  if (transcriptsOn && hasRecordingSection(meeting, display)) {
    entries.push(recordingEntry(meeting));
  }
  return entries;
}

export function outlineIds(entries: readonly OutlineEntry[]): string[] {
  return entries.flatMap((item) => [
    item.id,
    ...outlineIds(item.children),
    ...item.times.map((time) => time.id),
  ]);
}

export function outlineTrail(
  entries: readonly OutlineEntry[],
  current: string | undefined,
): string[] {
  if (current === undefined) {
    return [];
  }
  for (const item of entries) {
    if (item.id === current || item.times.some((time) => time.id === current)) {
      return [item.id];
    }
    const below = outlineTrail(item.children, current);
    if (below.length > 0) {
      return [item.id, ...below];
    }
  }
  return [];
}
