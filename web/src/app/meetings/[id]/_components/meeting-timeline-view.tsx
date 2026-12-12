import type { CSSProperties } from "react";

import { MeetingTime } from "@/components/ui/date-time";

import type { StepState, TimelineStep } from "./meeting-timeline";

const REACHED: ReadonlySet<StepState> = new Set(["done", "current", "stopped"]);

const DOT_CLASS: Record<Exclude<StepState, "stopped">, string> = {
  done: "border-ink bg-ink",
  current:
    "border-ink bg-white shadow-[inset_0_0_0_2px_white,inset_0_0_0_5px_var(--color-ink)]",
  upcoming: "border-ink-faint bg-surface",
};

const STATE_TEXT: Record<StepState, string> = {
  done: "Done",
  current: "Latest",
  upcoming: "Not yet",
  stopped: "Stopped",
};

function Marker({ state }: { state: StepState }) {
  if (state === "stopped") {
    return (
      <span
        aria-hidden="true"
        className="absolute top-0.5 left-0 flex size-[11px] items-center justify-center text-base leading-none text-ink sm:top-0"
      >
        ×
      </span>
    );
  }
  return (
    <span
      aria-hidden="true"
      className={`absolute top-1 left-0 size-[11px] rounded-full border sm:top-px ${DOT_CLASS[state]}`}
    />
  );
}

function Connector({ reached }: { reached: boolean }) {
  return (
    <span
      aria-hidden="true"
      data-reached={reached}
      className={`absolute top-[15px] -bottom-5 left-[5px] w-px sm:top-[6px] sm:right-1.5 sm:bottom-auto sm:left-[18px] sm:h-px sm:w-auto ${reached ? "bg-ink" : "bg-border"}`}
    />
  );
}

export function MeetingTimeline({ steps }: { steps: readonly TimelineStep[] }) {
  const style = { "--steps": String(steps.length) } as CSSProperties;
  return (
    <ol
      aria-label="Timeline"
      style={style}
      className="grid gap-y-4 border-y border-border py-4 sm:grid-cols-[repeat(var(--steps),minmax(0,1fr))]"
    >
      {steps.map((item, index) => {
        const next = steps[index + 1];
        const reached = REACHED.has(item.state);
        return (
          <li
            key={item.key}
            aria-current={
              item.state === "current" || item.state === "stopped"
                ? "step"
                : undefined
            }
            className="relative min-w-0 pl-6 sm:pt-6 sm:pr-3 sm:pl-0"
          >
            {next === undefined ? null : (
              <Connector reached={REACHED.has(next.state)} />
            )}
            <Marker state={item.state} />
            <p className={`t-label ${reached ? "text-ink" : "text-ink-muted"}`}>
              <span className="sr-only">{STATE_TEXT[item.state]}: </span>
              {item.label}
            </p>
            <p className="t-small text-ink-muted">
              {item.date === null ? (
                item.note
              ) : (
                <MeetingTime value={item.date} format="short-date" />
              )}
              {item.date !== null && item.note !== null
                ? `. ${item.note}`
                : null}
            </p>
          </li>
        );
      })}
    </ol>
  );
}
