import type { MeetingDisplayKind } from "@/components/ui/meeting-status-badge";
import type { Agenda, MeetingDetail, Transcript } from "@/lib/api/client";

import {
  AGENDA_CHANGES_ID,
  AGENDA_SECTION_ID,
  RECORDING_SECTION_ID,
  WHAT_HAPPENED_ID,
  hasChangeSection,
  hasRecordingSection,
  recordingId,
  recordingSectionTitle,
  recordingTranscriptId,
  transcribedRecording,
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
  const changes =
    agenda !== null && hasChangeSection(agenda)
      ? [entry(AGENDA_CHANGES_ID, "What changed")]
      : [];
  return entry(AGENDA_SECTION_ID, "Agenda", changes);
}

function transcriptEntry(transcript: Transcript): OutlineEntry {
  const { jumps } = layoutTranscript(
    transcript.segments,
    transcriptAnchorPrefix(1),
  );
  return entry(
    recordingTranscriptId(1),
    "Transcript",
    [],
    jumps.map((jump) => ({ id: jump.id, startMs: jump.startMs })),
  );
}

function recordingEntry(meeting: MeetingDetail): OutlineEntry {
  const children =
    meeting.recordings.length > 1
      ? meeting.recordings.map((_recording, index) =>
          entry(recordingId(index + 1), `Recording ${String(index + 1)}`),
        )
      : [];
  return entry(RECORDING_SECTION_ID, recordingSectionTitle(meeting), children);
}

export function meetingOutline(
  meeting: MeetingDetail,
  display: MeetingDisplayKind,
  transcriptsOn: boolean,
): OutlineEntry[] {
  const transcribed = transcribedRecording(meeting, transcriptsOn);
  if (transcribed?.transcript != null) {
    const entries = [
      entry(WHAT_HAPPENED_ID, "What happened"),
      transcriptEntry(transcribed.transcript),
    ];
    if (meeting.agenda !== null) {
      entries.push(entry(AGENDA_SECTION_ID, "Agenda"));
    }
    return entries;
  }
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
