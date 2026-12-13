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

const STEP_BUTTON_CLASS = `${SECONDARY_BUTTON_CLASS} w-8 px-0 pointer-coarse:size-11`;

const EDGE_TOLERANCE_PX = 4;

const STEP_FRACTION = 0.8;

const FADE_CLASS =
  "[mask-image:linear-gradient(to_right,black_85%,transparent)]";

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

  const update = useCallback(() => {
    if (track.current !== null) {
      setEdges(readEdges(track.current));
    }
  }, []);

  useEffect(() => {
    update();
    window.addEventListener("resize", update);
    return () => {
      window.removeEventListener("resize", update);
    };
  }, [update]);

  function step(direction: 1 | -1) {
    const element = track.current;
    element?.scrollBy({
      left: direction * element.clientWidth * STEP_FRACTION,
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
        className={`-mx-4 flex snap-x snap-mandatory scroll-px-4 [scrollbar-width:none] gap-3 overflow-x-auto px-4 pb-2 sm:-mx-6 sm:scroll-px-6 sm:px-6 ${edges.atEnd ? "" : FADE_CLASS}`}
      >
        {children}
      </ul>
    </section>
  );
}
