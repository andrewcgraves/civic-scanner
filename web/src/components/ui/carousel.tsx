"use client";

import { SECONDARY_BUTTON_CLASS } from "@andrewcgraves/a-theme/recipes";
import {
  Children,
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

const FADE_CLASS =
  "[mask-image:linear-gradient(to_right,transparent,black_1rem,black_85%,transparent)] sm:[mask-image:linear-gradient(to_right,transparent,black_1.5rem,black_85%,transparent)]";

function itemAt(track: HTMLElement, index: number): HTMLElement | null {
  return track.children.item(index) as HTMLElement | null;
}

function overflows(track: HTMLElement, itemCount: number): boolean {
  const first = itemAt(track, 0);
  const last = itemAt(track, itemCount - 1);
  return (
    first !== null &&
    last !== null &&
    last.offsetLeft + last.offsetWidth + first.offsetLeft > track.clientWidth
  );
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
  repeatedChildren,
}: {
  title: string;
  listLabel: string;
  children: ReactNode;
  repeatedChildren: ReactNode;
}) {
  const headingId = useId();
  const track = useRef<HTMLUListElement>(null);
  const [loops, setLoops] = useState(false);
  const reducedMotion = useReducedMotion();
  const [chosenPlaying, setChosenPlaying] = useState<boolean | null>(null);
  const playing = chosenPlaying ?? !reducedMotion;
  const itemCount = Children.count(children);

  const loopWidthOf = useCallback(
    (element: HTMLElement) =>
      (itemAt(element, itemCount)?.offsetLeft ?? 0) -
      (itemAt(element, 0)?.offsetLeft ?? 0),
    [itemCount],
  );

  useEffect(() => {
    function measure() {
      if (track.current !== null) {
        setLoops(overflows(track.current, itemCount));
      }
    }
    measure();
    window.addEventListener("resize", measure);
    return () => {
      window.removeEventListener("resize", measure);
    };
  }, [itemCount]);

  useAutoScroll({ track, enabled: loops && playing, loopWidthOf });

  function step(direction: 1 | -1) {
    const element = track.current;
    if (element === null) {
      return;
    }
    setChosenPlaying(false);
    const loopWidth = loopWidthOf(element);
    const itemWidth = loopWidth / itemCount;
    const from = element.scrollLeft % loopWidth;
    const distance = direction * element.clientWidth * STEP_FRACTION;
    const target = Math.round((from + distance) / itemWidth) * itemWidth;
    const wrap = target < 0 ? loopWidth : 0;
    element.scrollLeft = from + wrap;
    element.scrollTo({ left: target + wrap, behavior: "smooth" });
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
            disabled={!loops}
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
            disabled={!loops}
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
            disabled={!loops}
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
        className={`relative -mx-4 flex scroll-px-4 [scrollbar-width:none] gap-3 overflow-x-auto px-4 pb-2 sm:-mx-6 sm:scroll-px-6 sm:px-6 ${loops ? FADE_CLASS : ""}`}
      >
        {children}
        {loops ? (
          <>
            {repeatedChildren}
            {repeatedChildren}
          </>
        ) : null}
      </ul>
    </section>
  );
}
