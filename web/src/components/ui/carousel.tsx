"use client";

import { SECONDARY_BUTTON_CLASS } from "@andrewcgraves/a-theme/recipes";
import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type ReactNode,
} from "react";

import { useAutoScroll } from "./use-auto-scroll";
import { useReducedMotion } from "./use-reduced-motion";

const STEP_BUTTON_CLASS = `${SECONDARY_BUTTON_CLASS} w-8 px-0 pointer-coarse:size-11`;

const STEP_FRACTION = 0.8;

const EDGE_TOLERANCE_PX = 4;

const FADE_CLASS =
  "[mask-image:linear-gradient(to_right,transparent,black_1rem,black_calc(100%-1rem),transparent)] sm:[mask-image:linear-gradient(to_right,transparent,black_1.5rem,black_calc(100%-1.5rem),transparent)]";

interface Edges {
  atStart: boolean;
  atEnd: boolean;
}

function readEdges(track: HTMLElement): Edges {
  return {
    atStart: track.scrollLeft <= EDGE_TOLERANCE_PX,
    atEnd:
      track.scrollLeft + track.clientWidth >=
      track.scrollWidth - EDGE_TOLERANCE_PX,
  };
}

function itemSpacing(track: HTMLElement): number {
  const [first, second] = track.querySelectorAll("li");
  return first === undefined || second === undefined
    ? track.clientWidth
    : second.offsetLeft - first.offsetLeft;
}

function PlaybackIcon({ playing }: { playing: boolean }) {
  return (
    <svg
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
      className="size-3.5 shrink-0"
    >
      <path
        d={playing ? "M4 3h3v10H4zM9 3h3v10H9z" : "M5 2.5v11l8-5.5-8-5.5Z"}
      />
    </svg>
  );
}

export function Carousel({
  title,
  listLabel,
  children,
}: {
  title: string;
  listLabel: string;
  children: ReactNode;
}) {
  const headingId = useId();
  const track = useRef<HTMLUListElement>(null);
  const [edges, setEdges] = useState<Edges>({ atStart: true, atEnd: true });
  const reducedMotion = useReducedMotion();
  const [chosenPlaying, setChosenPlaying] = useState<boolean | null>(null);
  const playing = chosenPlaying ?? !reducedMotion;
  const everythingFits = edges.atStart && edges.atEnd;

  const update = useCallback(() => {
    if (track.current !== null) {
      const next = readEdges(track.current);
      setEdges((current) =>
        current.atStart === next.atStart && current.atEnd === next.atEnd
          ? current
          : next,
      );
    }
  }, []);

  useEffect(() => {
    update();
    window.addEventListener("resize", update);
    return () => {
      window.removeEventListener("resize", update);
    };
  }, [update]);

  useAutoScroll({ track, enabled: playing && !everythingFits });

  function step(direction: 1 | -1) {
    const element = track.current;
    if (element === null) {
      return;
    }
    setChosenPlaying(false);
    const spacing = itemSpacing(element);
    const distance = direction * element.clientWidth * STEP_FRACTION;
    element.scrollTo({
      left: Math.round((element.scrollLeft + distance) / spacing) * spacing,
      behavior: "smooth",
    });
  }

  return (
    <section aria-labelledby={headingId}>
      <div className="mb-4 flex items-center justify-between gap-4">
        <h2 id={headingId} className="t-subhead text-ink">
          {title}
        </h2>
        <div className="flex gap-2">
          <button
            type="button"
            aria-label={playing ? "Pause scrolling" : "Start scrolling"}
            className={STEP_BUTTON_CLASS}
            disabled={everythingFits}
            onClick={() => {
              setChosenPlaying(!playing);
            }}
          >
            <PlaybackIcon playing={playing} />
          </button>
          <button
            type="button"
            aria-label="Scroll back"
            className={STEP_BUTTON_CLASS}
            disabled={edges.atStart}
            onClick={() => {
              step(-1);
            }}
          >
            <span aria-hidden="true">←</span>
          </button>
          <button
            type="button"
            aria-label="Scroll forward"
            className={STEP_BUTTON_CLASS}
            disabled={edges.atEnd}
            onClick={() => {
              step(1);
            }}
          >
            <span aria-hidden="true">→</span>
          </button>
        </div>
      </div>
      <ul
        ref={track}
        aria-label={listLabel}
        onScroll={update}
        className={`relative -mx-4 flex scroll-px-4 [scrollbar-width:none] gap-3 overflow-x-auto px-4 pb-2 sm:-mx-6 sm:scroll-px-6 sm:px-6 ${everythingFits ? "" : FADE_CLASS}`}
      >
        {children}
      </ul>
    </section>
  );
}
