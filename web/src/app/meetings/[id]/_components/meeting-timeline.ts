import type { MeetingDisplay } from "@/components/ui/meeting-status-badge";
import type { MeetingDetail, Recording } from "@/lib/api/client";

export type StepState = "done" | "current" | "upcoming" | "stopped";

export interface TimelineStep {
  key: string;
  label: string;
  date: string | null;
  note: string | null;
  state: StepState;
}

type Draft = Omit<TimelineStep, "state"> & { reached: boolean };

function step(
  key: string,
  label: string,
  reached: boolean,
  date: string | null,
  note: string | null = null,
): Draft {
  return { key, label, reached, date, note };
}

function hasHappened(display: MeetingDisplay): boolean {
  return display.kind !== "scheduled";
}

function agendaSteps(meeting: MeetingDetail, display: MeetingDisplay): Draft[] {
  const { agenda } = meeting;
  if (agenda === null) {
    if (display.kind === "cancelled") {
      return [];
    }
    return [
      step(
        "agenda",
        "Agenda",
        false,
        null,
        hasHappened(display) ? "None found" : "Not found yet",
      ),
    ];
  }
  const first =
    agenda.firstFoundAt ?? (agenda.version === 1 ? agenda.foundAt : null);
  const steps = [step("agenda", "Agenda found", true, first)];
  if (agenda.version > 1) {
    steps.push(
      step(
        "revision",
        `Revised, version ${String(agenda.version)}`,
        true,
        agenda.foundAt,
      ),
    );
  }
  return steps;
}

function meetingStep(meeting: MeetingDetail, display: MeetingDisplay): Draft {
  const { startsAt } = meeting;
  switch (display.kind) {
    case "scheduled":
      return step("meeting", "Meeting", false, startsAt);
    case "held":
      return step("meeting", "Meeting held", true, startsAt);
    case "date-passed":
      return step(
        "meeting",
        "Meeting date passed",
        true,
        startsAt,
        "Not confirmed",
      );
    case "cancelled":
      return meeting.cancelledAt === undefined
        ? step("meeting", "Cancelled", true, null, "Date not recorded")
        : step("meeting", "Cancelled", true, meeting.cancelledAt);
    case "other":
      return step("meeting", `Meeting: ${display.label}`, true, startsAt);
  }
}

function latest(dates: (string | undefined)[]): string | null {
  let best: string | null = null;
  for (const date of dates) {
    if (
      date !== undefined &&
      (best === null || Date.parse(date) > Date.parse(best))
    ) {
      best = date;
    }
  }
  return best;
}

function transcriptLabel(recordings: Recording[]): string {
  return recordings.every((r) => r.transcript?.summary != null)
    ? "Transcript and summary"
    : "Transcript";
}

function recordingSteps(
  meeting: MeetingDetail,
  display: MeetingDisplay,
): Draft[] {
  const { recordings } = meeting;
  const [first] = recordings;
  if (first === undefined) {
    if (display.kind === "cancelled") {
      return [];
    }
    const waiting = hasHappened(display)
      ? "Not found yet"
      : "After the meeting";
    return [
      step("recording", "Recording", false, null, waiting),
      step(
        "transcript",
        "Transcript and summary",
        false,
        null,
        "After the recording",
      ),
    ];
  }
  const recordingStep = step(
    "recording",
    recordings.length > 1
      ? `${String(recordings.length)} recordings found`
      : "Recording found",
    true,
    first.foundAt ?? null,
  );
  const missing = recordings.filter((r) => r.transcript === null);
  const transcriptStep =
    missing.length === 0
      ? step(
          "transcript",
          transcriptLabel(recordings),
          true,
          latest(recordings.map((r) => r.transcript?.readyAt)),
        )
      : step(
          "transcript",
          "Transcript",
          false,
          null,
          missing.every((r) => r.transcriptUnavailable === true)
            ? "Not available"
            : "Being made",
        );
  return [recordingStep, transcriptStep];
}

function settle(drafts: Draft[], stopped: boolean): TimelineStep[] {
  let lastReached = -1;
  drafts.forEach((draft, index) => {
    if (draft.reached) {
      lastReached = index;
    }
  });
  return drafts.map(({ reached, ...rest }, index) => {
    let state: StepState = reached ? "done" : "upcoming";
    if (index === lastReached) {
      state = stopped && rest.key === "meeting" ? "stopped" : "current";
    }
    return { ...rest, state };
  });
}

export function meetingTimeline(
  meeting: MeetingDetail,
  display: MeetingDisplay,
  transcriptsOn: boolean,
): TimelineStep[] {
  const drafts = [
    ...agendaSteps(meeting, display),
    meetingStep(meeting, display),
    ...(transcriptsOn ? recordingSteps(meeting, display) : []),
  ];
  return settle(drafts, display.kind === "cancelled");
}
