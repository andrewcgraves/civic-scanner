import type { Metadata } from "next";

import type { BreadcrumbItem } from "@/components/ui/breadcrumb";
import { MeetingTime } from "@/components/ui/date-time";
import {
  type MeetingDisplayKind,
  meetingDisplay,
} from "@/components/ui/meeting-status-badge";
import { UnavailableNotice } from "@/components/ui/notice";
import { PageHeader } from "@/components/ui/page-header";
import type { MeetingDetail } from "@/lib/api/client";
import { loadMeeting } from "@/lib/api/load";
import { formatMeetingDate } from "@/lib/datetime";
import { isFlagEnabled, requireFlag } from "@/lib/flags/server";
import { routes } from "@/lib/routes";

import { AgendaSection } from "./_components/agenda-section";
import { AudioPlayer } from "./_components/audio-player";
import { ListenButton } from "./_components/listen-button";
import { MeetingLinks } from "./_components/meeting-links";
import { meetingAudio } from "./_components/meeting-audio";
import { meetingOutline } from "./_components/meeting-outline";
import { aiNote, transcribedRecording } from "./_components/meeting-sections";
import { meetingTimeline } from "./_components/meeting-timeline";
import { MeetingTimeline } from "./_components/meeting-timeline-view";
import { OutlineDisclosure, OutlineRail } from "./_components/outline-rail";
import {
  RecordingSection,
  WhatHappened,
} from "./_components/transcript-section";

const AGENCIES_CRUMB: BreadcrumbItem = {
  label: "Agencies",
  href: routes.agencies,
};

interface MeetingPageProps {
  params: Promise<{ id: string }>;
}

export async function generateMetadata({
  params,
}: MeetingPageProps): Promise<Metadata> {
  await requireFlag("meeting-pages");
  const { id } = await params;
  const meeting = await loadMeeting(id);
  if (!meeting.ok) {
    return { title: "Meeting" };
  }
  const { title, agency, startsAt, status } = meeting.data;
  return {
    title: `${title} — ${agency.name}`,
    description: describeMeeting(
      title,
      agency.name,
      startsAt,
      meetingDisplay(status, startsAt, new Date()).kind,
    ),
  };
}

function describeMeeting(
  title: string,
  agencyName: string,
  startsAt: string,
  kind: MeetingDisplayKind,
): string {
  const date = formatMeetingDate(startsAt);
  if (kind === "cancelled") {
    return `${title}, a meeting of ${agencyName} scheduled for ${date}, has been cancelled.`;
  }
  if (kind === "date-passed") {
    return `${title}, a meeting of ${agencyName} scheduled for ${date}. The date has passed; Agendawire has no confirmation that it took place.`;
  }
  return `${title}, a meeting of ${agencyName} on ${date}.`;
}

function breadcrumbFor(
  meeting: MeetingDetail,
  agencyPagesOn: boolean,
): BreadcrumbItem[] {
  return [
    AGENCIES_CRUMB,
    agencyPagesOn
      ? {
          label: meeting.agency.name,
          href: routes.agency(meeting.agency.slug),
        }
      : { label: meeting.agency.name },
    { label: meeting.title },
  ];
}

export default async function MeetingPage({ params }: MeetingPageProps) {
  await requireFlag("meeting-pages");
  const { id } = await params;
  const [meeting, agencyPagesOn, transcriptsOn, audioOn] = await Promise.all([
    loadMeeting(id),
    isFlagEnabled("agency-pages"),
    isFlagEnabled("meeting-transcripts"),
    isFlagEnabled("meeting-audio"),
  ]);

  if (!meeting.ok) {
    return (
      <>
        <PageHeader
          title="Meeting"
          breadcrumb={[AGENCIES_CRUMB, { label: "Meeting" }]}
        />
        <UnavailableNotice what="This meeting is" />
      </>
    );
  }

  const data = meeting.data;
  const display = meetingDisplay(data.status, data.startsAt, new Date());
  const outline = meetingOutline(data, display.kind, transcriptsOn);
  const showOutline = outline.length > 1;
  const transcribed = transcribedRecording(data, transcriptsOn);
  const note = aiNote(data, transcriptsOn);
  const audio = audioOn ? meetingAudio(transcribed) : null;
  const content = (
    <>
      <PageHeader
        title={data.title}
        eyebrow={data.agency.name}
        breadcrumb={breadcrumbFor(data, agencyPagesOn)}
        after={
          <>
            <div className="pt-1">
              <MeetingTimeline
                steps={meetingTimeline(data, display, transcriptsOn)}
              />
            </div>
            <MeetingLinks
              meeting={data}
              transcriptsOn={transcriptsOn}
              {...(audio === null ? {} : { listen: <ListenButton /> })}
            />
            {note === null ? null : (
              <p className="max-w-[70ch] t-small text-ink-muted">{note}</p>
            )}
          </>
        }
      >
        <MeetingTime value={data.startsAt} />
      </PageHeader>
      {display.kind === "cancelled" ? (
        <p className="mb-10 max-w-[65ch]">
          {data.agency.name} cancelled this meeting. It had been scheduled for{" "}
          <MeetingTime value={data.startsAt} />, and the agenda below is what
          had been planned.
        </p>
      ) : null}
      {display.kind === "date-passed" ? (
        <p className="mb-10 max-w-[65ch]">
          The date of this meeting has passed, and Agendawire has no
          confirmation from {data.agency.name}&apos;s site that it took place.
        </p>
      ) : null}
      {showOutline ? (
        <div className="lg:hidden">
          <OutlineDisclosure entries={outline} />
        </div>
      ) : null}
      <div
        className={
          showOutline
            ? "lg:grid lg:grid-cols-[minmax(0,1fr)_13rem] lg:gap-12"
            : undefined
        }
      >
        <div className="min-w-0">
          {transcribed?.transcript == null ? (
            <>
              <AgendaSection
                agenda={data.agenda}
                agencyName={data.agency.name}
                status={data.status}
              />
              {transcriptsOn ? (
                <RecordingSection meeting={data} display={display.kind} />
              ) : null}
            </>
          ) : (
            <>
              <WhatHappened
                recording={transcribed}
                transcript={transcribed.transcript}
                playable={audio !== null}
              />
              {data.agenda === null ? null : (
                <AgendaSection
                  agenda={data.agenda}
                  agencyName={data.agency.name}
                  status={data.status}
                  folded
                />
              )}
            </>
          )}
        </div>
        {showOutline ? (
          <div className="hidden lg:block">
            <OutlineRail entries={outline} />
          </div>
        ) : null}
      </div>
    </>
  );
  return audio === null ? (
    content
  ) : (
    <AudioPlayer
      key={data.id}
      audio={audio}
      agencyName={data.agency.name}
      title={data.title}
    >
      {content}
    </AudioPlayer>
  );
}
