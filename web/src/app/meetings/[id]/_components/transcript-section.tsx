import type { ReactNode } from "react";

import { LINK_CLASS } from "@/components/ui/link-styles";
import { EmptyState } from "@/components/ui/empty-state";
import { ExternalLink, isWebUrl } from "@/components/ui/external-link";
import { Notice } from "@/components/ui/notice";
import type { MeetingDisplayKind } from "@/components/ui/meeting-status-badge";
import { ProseText } from "@/components/ui/prose-text";
import { Section } from "@/components/ui/section";
import type { MeetingDetail, Recording, Transcript } from "@/lib/api/client";

import {
  RECORDING_SECTION_ID,
  WHAT_HAPPENED_ID,
  hasRecordingSection,
  recordingId,
  recordingSectionTitle,
  recordingSummaryId,
  recordingTranscriptId,
} from "./meeting-sections";
import { transcriptAnchorPrefix } from "./transcript-blocks";
import { TranscriptText } from "./transcript-text";

export const COPY = {
  scheduledTitle: "No recording yet",
  scheduledBody:
    "If the agency posts a recording of this meeting and Agendawire finds it, a link to it will appear here, followed by a transcript and a summary.",
  datePassedTitle: "No recording found",
  datePassedBody:
    "The date of this meeting has passed, and Agendawire has no confirmation from the agency's site that it took place. If the agency posts a recording and Agendawire finds it, a link to it will appear here, followed by a transcript and a summary.",
  heldTitle: "No recording available yet",
  heldBody:
    "Agendawire has not found a recording of this meeting. Agencies post recordings after a meeting, if at all. If one is found, a link to it will appear here, followed by a transcript and a summary.",
  recordingLink: "Watch or listen to the recording",
  recordingNotWeb:
    "The agency gave an address for this recording that is not a web link, so it cannot be opened from here.",
  transcriptNotReady:
    "The transcript is not ready yet. It is made from the recording after the recording is found, which can take a while.",
  transcriptUnavailable:
    "Agendawire cannot make a transcript of this recording, because the site that hosts it does not let us download the audio.",
  summaryNotReady:
    "The summary is not ready yet. It is written from the transcript below.",
} as const;

function RecordingLink({ href }: { href: string }) {
  if (!isWebUrl(href)) {
    return <p className="text-ink-muted">{COPY.recordingNotWeb}</p>;
  }
  return (
    <p>
      <ExternalLink href={href}>{COPY.recordingLink}</ExternalLink>
    </p>
  );
}

function MissingTranscript({ recording }: { recording: Recording }) {
  return (
    <Notice>
      {recording.transcriptUnavailable === true
        ? COPY.transcriptUnavailable
        : COPY.transcriptNotReady}
    </Notice>
  );
}

function SummaryText({ transcript }: { transcript: Transcript }) {
  if (transcript.summary === null || transcript.summary.trim() === "") {
    return (
      <p className="max-w-[65ch] text-ink-muted">{COPY.summaryNotReady}</p>
    );
  }
  return <ProseText text={transcript.summary} />;
}

function RecordingBody({
  recording,
  recordingNumber,
  recordingLabel,
  headingLevel,
}: {
  recording: Recording;
  recordingNumber: number;
  recordingLabel: string;
  headingLevel: 3 | 4;
}) {
  const { transcript } = recording;
  return (
    <>
      <RecordingLink href={recording.sourceUrl} />
      {transcript === null ? (
        <div className="mt-4">
          <MissingTranscript recording={recording} />
        </div>
      ) : (
        <>
          <Section
            level={headingLevel}
            id={recordingSummaryId(recordingNumber)}
            title="Summary"
          >
            <SummaryText transcript={transcript} />
          </Section>
          <Section
            level={headingLevel}
            id={recordingTranscriptId(recordingNumber)}
            title="Transcript"
          >
            <TranscriptText
              segments={transcript.segments}
              anchorPrefix={transcriptAnchorPrefix(recordingNumber)}
              recordingLabel={recordingLabel}
            />
          </Section>
        </>
      )}
    </>
  );
}

function SeveralRecordings({ recordings }: { recordings: Recording[] }) {
  const total = recordings.length;
  return (
    <>
      <nav aria-label="Recordings of this meeting">
        <p>This meeting has {total} recordings.</p>
        <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1 t-small">
          {recordings.map((_recording, index) => (
            <li key={index}>
              <a href={`#${recordingId(index + 1)}`} className={LINK_CLASS}>
                Recording {index + 1}
              </a>
            </li>
          ))}
        </ul>
      </nav>
      {recordings.map((recording, index) => {
        const label = `Recording ${index + 1} of ${total}`;
        return (
          <div key={index} className="mt-10 border-t-2 border-border pt-6">
            <Section level={3} id={recordingId(index + 1)} title={label}>
              <RecordingBody
                recording={recording}
                recordingNumber={index + 1}
                recordingLabel={`recording ${index + 1}`}
                headingLevel={4}
              />
            </Section>
          </div>
        );
      })}
    </>
  );
}

function noRecording(display: MeetingDisplayKind): ReactNode {
  if (display === "scheduled") {
    return (
      <EmptyState title={COPY.scheduledTitle}>{COPY.scheduledBody}</EmptyState>
    );
  }
  if (display === "date-passed") {
    return (
      <EmptyState title={COPY.datePassedTitle}>
        {COPY.datePassedBody}
      </EmptyState>
    );
  }
  return <EmptyState title={COPY.heldTitle}>{COPY.heldBody}</EmptyState>;
}

function content(
  meeting: MeetingDetail,
  display: MeetingDisplayKind,
): ReactNode {
  const [first, ...others] = meeting.recordings;
  if (first === undefined) {
    return noRecording(display);
  }
  if (others.length > 0) {
    return <SeveralRecordings recordings={meeting.recordings} />;
  }
  if (first.transcript !== null) {
    return (
      <RecordingBody
        recording={first}
        recordingNumber={1}
        recordingLabel="the recording"
        headingLevel={3}
      />
    );
  }
  return (
    <>
      {first.transcriptUnavailable === true || !isWebUrl(first.sourceUrl) ? (
        <RecordingLink href={first.sourceUrl} />
      ) : null}
      <div className="mt-4 first:mt-0">
        <MissingTranscript recording={first} />
      </div>
    </>
  );
}

export function RecordingSection({
  meeting,
  display,
}: {
  meeting: MeetingDetail;
  display: MeetingDisplayKind;
}) {
  if (!hasRecordingSection(meeting, display)) {
    return null;
  }
  return (
    <Section id={RECORDING_SECTION_ID} title={recordingSectionTitle(meeting)}>
      {content(meeting, display)}
    </Section>
  );
}

export function WhatHappened({
  recording,
  transcript,
  playable = false,
}: {
  recording: Recording;
  transcript: Transcript;
  playable?: boolean;
}) {
  return (
    <>
      <Section id={WHAT_HAPPENED_ID} title="What happened">
        {isWebUrl(recording.sourceUrl) ? null : (
          <div className="mb-4">
            <RecordingLink href={recording.sourceUrl} />
          </div>
        )}
        <SummaryText transcript={transcript} />
      </Section>
      <Section id={recordingTranscriptId(1)} title="Transcript">
        <TranscriptText
          segments={transcript.segments}
          anchorPrefix={transcriptAnchorPrefix(1)}
          recordingLabel="the recording"
          playable={playable}
        />
      </Section>
    </>
  );
}
