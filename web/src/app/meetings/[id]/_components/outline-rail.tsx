"use client";

import { CARD_CLASS } from "@andrewcgraves/a-theme/recipes";
import { useEffect, useMemo, useState } from "react";

import { Offset } from "@/components/ui/date-time";

import {
  type OutlineEntry,
  type OutlineTime,
  outlineIds,
  outlineTrail,
} from "./meeting-outline";

const OUTLINE_LABEL = "On this page";

export const READING_LINE_PX = 96;

const RAIL_LINK_CLASS =
  "t-action -ml-px block border-l border-transparent py-1 pr-2 transition-colors duration-200 ease-(--ease-smooth) hover:text-ink aria-[current=location]:border-coral aria-[current=location]:text-ink";

const TIME_LINK_CLASS =
  "inline-flex h-6 items-center rounded-(--radius-field) px-1.5 font-mono text-xs text-ink-muted transition-colors duration-200 ease-(--ease-smooth) hover:text-ink aria-[current=location]:bg-white aria-[current=location]:text-ink aria-[current=location]:inset-ring aria-[current=location]:inset-ring-border";

const DISCLOSURE_LINK_CLASS = "t-action block py-1.5 text-ink hover:underline";

export function currentOutlineId(
  ids: readonly string[],
  root: Document,
): string | undefined {
  let current: string | undefined;
  for (const id of ids) {
    const element = root.getElementById(id);
    if (
      element !== null &&
      element.getBoundingClientRect().top <= READING_LINE_PX
    ) {
      current = id;
    }
  }
  return current;
}

function useCurrentOutlineId(ids: readonly string[]): string | undefined {
  const [current, setCurrent] = useState<string | undefined>(undefined);
  useEffect(() => {
    let frame = 0;
    const update = () => {
      frame = 0;
      setCurrent(currentOutlineId(ids, document));
    };
    const schedule = () => {
      if (frame === 0) {
        frame = requestAnimationFrame(update);
      }
    };
    schedule();
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", schedule);
    window.addEventListener("hashchange", schedule);
    return () => {
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", schedule);
      window.removeEventListener("hashchange", schedule);
      if (frame !== 0) {
        cancelAnimationFrame(frame);
      }
    };
  }, [ids]);
  return current;
}

function currentMark(id: string, current: string | undefined) {
  return id === current ? "location" : undefined;
}

function TimeList({
  times,
  current,
}: {
  times: readonly OutlineTime[];
  current: string | undefined;
}) {
  return (
    <ul
      aria-label="Times in the transcript"
      className="flex flex-wrap gap-0.5 py-1 pl-6"
    >
      {times.map((time) => (
        <li key={time.id}>
          <a
            href={`#${time.id}`}
            aria-current={currentMark(time.id, current)}
            className={TIME_LINK_CLASS}
          >
            <Offset ms={time.startMs} />
          </a>
        </li>
      ))}
    </ul>
  );
}

function RailList({
  entries,
  depth,
  current,
  trail,
}: {
  entries: readonly OutlineEntry[];
  depth: number;
  current: string | undefined;
  trail: ReadonlySet<string>;
}) {
  return (
    <ul className={depth === 0 ? "border-l border-border" : undefined}>
      {entries.map((item) => (
        <li key={item.id}>
          <a
            href={`#${item.id}`}
            aria-current={currentMark(item.id, current)}
            className={`${RAIL_LINK_CLASS} ${depth === 0 ? "pl-3.5" : "pl-7"} ${trail.has(item.id) ? "text-ink" : "text-ink-muted"}`}
          >
            {item.label}
          </a>
          {item.children.length === 0 ? null : (
            <RailList
              entries={item.children}
              depth={depth + 1}
              current={current}
              trail={trail}
            />
          )}
          {item.times.length === 0 ? null : (
            <TimeList times={item.times} current={current} />
          )}
        </li>
      ))}
    </ul>
  );
}

export function OutlineRail({ entries }: { entries: readonly OutlineEntry[] }) {
  const ids = useMemo(() => outlineIds(entries), [entries]);
  const current = useCurrentOutlineId(ids);
  const trail = new Set(outlineTrail(entries, current));
  return (
    <nav
      aria-label={OUTLINE_LABEL}
      className="sticky top-6 max-h-[calc(100dvh-3rem)] overflow-y-auto pb-2"
    >
      <p className="mb-2.5 t-label text-ink-muted">{OUTLINE_LABEL}</p>
      <RailList entries={entries} depth={0} current={current} trail={trail} />
      <p className="mt-4 border-t border-border pt-3">
        <a
          href="#main"
          className="t-action text-ink-muted transition-colors duration-200 ease-(--ease-smooth) hover:text-ink"
        >
          Back to top
        </a>
      </p>
    </nav>
  );
}

function DisclosureList({ entries }: { entries: readonly OutlineEntry[] }) {
  return (
    <ul>
      {entries.map((item) => (
        <li key={item.id}>
          <a href={`#${item.id}`} className={DISCLOSURE_LINK_CLASS}>
            {item.label}
          </a>
          {item.children.length === 0 ? null : (
            <div className="pl-4">
              <DisclosureList entries={item.children} />
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}

export function OutlineDisclosure({
  entries,
}: {
  entries: readonly OutlineEntry[];
}) {
  return (
    <details className={`${CARD_CLASS} group mb-10`}>
      <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-4 px-4 t-action text-ink [&::-webkit-details-marker]:hidden">
        {OUTLINE_LABEL}
        <svg
          aria-hidden="true"
          viewBox="0 0 12 12"
          className="size-3 text-ink-muted transition-transform duration-200 ease-(--ease-smooth) group-open:rotate-180"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.4"
        >
          <path d="M3 4.5l3 3 3-3" />
        </svg>
      </summary>
      <nav
        aria-label={OUTLINE_LABEL}
        className="border-t border-border px-4 py-2"
      >
        <DisclosureList entries={entries} />
      </nav>
    </details>
  );
}
