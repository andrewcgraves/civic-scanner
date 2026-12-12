import { EmptyState } from "@/components/ui/empty-state";
import { ExternalLink, isWebUrl } from "@/components/ui/external-link";
import { Notice } from "@/components/ui/notice";
import { ProseText } from "@/components/ui/prose-text";
import { Section } from "@/components/ui/section";
import type { Agenda, MeetingStatus } from "@/lib/api/client";

import {
  AGENDA_CHANGES_ID,
  AGENDA_SECTION_ID,
  hasChangeSection,
} from "./meeting-sections";

export const AGENDA_COPY = {
  foldedLead:
    "What was planned before the meeting. The sections above come from the recording.",
  show: "Show agenda",
  hide: "Hide agenda",
  summaryNotReady:
    "The summary of this agenda has not been written yet. Until it is, the original agenda is the place to read what the meeting covers.",
} as const;

function UnopenableAgendaNotice({ agencyName }: { agencyName: string }) {
  return (
    <Notice>
      The address {agencyName} gave for the original agenda is not a web link,
      so it cannot be opened from here.
    </Notice>
  );
}

function WhatChanged({ agenda }: { agenda: Agenda }) {
  if (!hasChangeSection(agenda)) {
    return null;
  }
  const title = `What changed in version ${String(agenda.version)}`;
  return (
    <Section level={3} id={AGENDA_CHANGES_ID} title={title}>
      {agenda.changeNote === null ? (
        <p className="max-w-[65ch] text-ink-muted">
          The agency revised this agenda. No description of what changed from
          version {String(agenda.version - 1)} is available; the original agenda
          shows the current version in full.
        </p>
      ) : (
        <ProseText text={agenda.changeNote} />
      )}
    </Section>
  );
}

function AgendaBody({
  agenda,
  agencyName,
}: {
  agenda: Agenda;
  agencyName: string;
}) {
  return (
    <div>
      {isWebUrl(agenda.documentUrl) ? null : (
        <div className="mb-6">
          <UnopenableAgendaNotice agencyName={agencyName} />
        </div>
      )}
      {agenda.summary === null ? (
        <p className="max-w-[65ch] text-ink-muted">
          {AGENDA_COPY.summaryNotReady}
        </p>
      ) : (
        <ProseText text={agenda.summary} />
      )}
      <WhatChanged agenda={agenda} />
    </div>
  );
}

function NoAgenda({ status }: { status: MeetingStatus }) {
  if (status === "cancelled") {
    return (
      <EmptyState title="No agenda">
        Civic Scanner did not find an agenda for this meeting before it was
        cancelled.
      </EmptyState>
    );
  }
  return (
    <EmptyState title="No agenda yet">
      Civic Scanner has not found an agenda for this meeting. When the agency
      publishes one, a link to it and a summary will appear here.
    </EmptyState>
  );
}

function originalLabel(agenda: Agenda): string {
  return agenda.version > 1
    ? `Original agenda, version ${String(agenda.version)}`
    : "Original agenda";
}

function FoldedAgenda({
  agenda,
  agencyName,
}: {
  agenda: Agenda;
  agencyName: string;
}) {
  return (
    <div className="mt-14 border-t border-border pt-6">
      <Section
        id={AGENDA_SECTION_ID}
        level={3}
        title="Agenda"
        actions={
          <ExternalLink href={agenda.documentUrl}>
            {originalLabel(agenda)}
          </ExternalLink>
        }
      >
        <p className="-mt-2 max-w-[65ch] text-ink-muted">
          {AGENDA_COPY.foldedLead}
        </p>
        <details className="group mt-2">
          <summary className="inline-flex min-h-8 cursor-pointer list-none items-center gap-1.5 t-action text-ink [&::-webkit-details-marker]:hidden">
            <span className="group-open:hidden">{AGENDA_COPY.show}</span>
            <span className="hidden group-open:inline">{AGENDA_COPY.hide}</span>
            <svg
              aria-hidden="true"
              width="12"
              height="12"
              viewBox="0 0 12 12"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.4"
              className="transition-transform group-open:rotate-180"
            >
              <path d="M3 4.5l3 3 3-3" />
            </svg>
          </summary>
          <div className="mt-4">
            <AgendaBody agenda={agenda} agencyName={agencyName} />
          </div>
        </details>
      </Section>
    </div>
  );
}

export function AgendaSection({
  agenda,
  agencyName,
  status,
  folded = false,
}: {
  agenda: Agenda | null;
  agencyName: string;
  status: MeetingStatus;
  folded?: boolean;
}) {
  if (folded && agenda !== null) {
    return <FoldedAgenda agenda={agenda} agencyName={agencyName} />;
  }
  return (
    <Section id={AGENDA_SECTION_ID} title="Agenda">
      {agenda === null ? (
        <NoAgenda status={status} />
      ) : (
        <AgendaBody agenda={agenda} agencyName={agencyName} />
      )}
    </Section>
  );
}
