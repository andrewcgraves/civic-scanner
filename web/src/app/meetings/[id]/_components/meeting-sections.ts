import type { MeetingDisplayKind } from "@/components/ui/meeting-status-badge";
import type { Agenda, MeetingDetail, Recording } from "@/lib/api/client";

export const AGENDA_SECTION_ID = "agenda";
export const AGENDA_CHANGES_ID = "agenda-changes";
export const RECORDING_SECTION_ID = "transcript";
export const WHAT_HAPPENED_ID = "what-happened";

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

export function transcribedRecording(
  meeting: MeetingDetail,
  transcriptsOn: boolean,
): Recording | null {
  const [only, ...others] = meeting.recordings;
  if (!transcriptsOn || only === undefined || others.length > 0) {
    return null;
  }
  return only.transcript === null ? null : only;
}

function hasAiText(meeting: MeetingDetail, transcriptsOn: boolean) {
  const agendaText =
    meeting.agenda !== null &&
    (meeting.agenda.summary !== null || meeting.agenda.changeNote !== null);
  const transcriptText =
    transcriptsOn && meeting.recordings.some((r) => r.transcript !== null);
  return { agendaText, transcriptText };
}

export const AI_NOTE = {
  agendaAndRecording:
    "Summaries and transcripts on this page are made by AI from the agency's agenda and the meeting recording. They can get things wrong, especially names and numbers. The agency's own agenda and recording are the official record.",
  recording:
    "Summaries and transcripts on this page are made by AI from the meeting recording. They can get things wrong, especially names and numbers. The recording is the official record.",
  agenda:
    "Summaries on this page are made by AI from the agency's agenda. They can get things wrong; the agency's own agenda is the official record.",
} as const;

export function aiNote(
  meeting: MeetingDetail,
  transcriptsOn: boolean,
): string | null {
  const { agendaText, transcriptText } = hasAiText(meeting, transcriptsOn);
  if (agendaText && transcriptText) {
    return AI_NOTE.agendaAndRecording;
  }
  if (transcriptText) {
    return AI_NOTE.recording;
  }
  return agendaText ? AI_NOTE.agenda : null;
}
