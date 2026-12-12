import type { MeetingDisplayKind } from "@/components/ui/meeting-status-badge";
import type { Agenda, MeetingDetail } from "@/lib/api/client";

export const AGENDA_SECTION_ID = "agenda";
export const AGENDA_CHANGES_ID = "agenda-changes";
export const AGENDA_SUMMARY_ID = "agenda-summary";
export const RECORDING_SECTION_ID = "transcript";

export function recordingId(recordingNumber: number): string {
  return `recording-${String(recordingNumber)}`;
}

export function recordingSummaryId(recordingNumber: number): string {
  return `${recordingId(recordingNumber)}-summary`;
}

export function recordingTranscriptId(recordingNumber: number): string {
  return `${recordingId(recordingNumber)}-transcript`;
}

export function hasChangeSection(agenda: Agenda): boolean {
  return agenda.changeNote !== null || agenda.version > 1;
}

export function hasRecordingSection(
  meeting: MeetingDetail,
  display: MeetingDisplayKind,
): boolean {
  return meeting.recordings.length > 0 || display !== "cancelled";
}

export function recordingSectionTitle(meeting: MeetingDetail): string {
  return meeting.recordings.length > 1
    ? "Recordings and transcripts"
    : "Recording and transcript";
}
