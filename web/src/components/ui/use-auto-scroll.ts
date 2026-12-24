import { useEffect, type RefObject } from "react";

const SPEED_PX_PER_SECOND = 30;

const RESUME_DELAY_MS = 1500;

const LONGEST_FRAME_MS = 100;

const VISITOR_SCROLL_PX = 1;

const HOLD_EVENTS = {
  pointer: { start: "pointerenter", end: "pointerleave" },
  touch: { start: "touchstart", end: "touchend" },
  focus: { start: "focusin", end: "focusout" },
} as const;

export function useAutoScroll({
  track,
  enabled,
}: {
  track: RefObject<HTMLElement | null>;
  enabled: boolean;
}) {
  useEffect(() => {
    const element = track.current;
    if (!enabled || element === null) {
      return;
    }

    const listeners = new AbortController();
    const holds = new Set<string>();
    let position = element.scrollLeft;
    let direction = 1;
    let lastFrame = performance.now();
    let resumeAt = lastFrame + RESUME_DELAY_MS;

    function waitBeforeResuming() {
      resumeAt = performance.now() + RESUME_DELAY_MS;
    }

    function listen(event: string, handler: () => void) {
      element?.addEventListener(event, handler, {
        passive: true,
        signal: listeners.signal,
      });
    }

    for (const [name, { start, end }] of Object.entries(HOLD_EVENTS)) {
      listen(start, () => {
        holds.add(name);
      });
      listen(end, () => {
        holds.delete(name);
        waitBeforeResuming();
      });
    }
    listen("touchcancel", () => {
      holds.delete("touch");
      waitBeforeResuming();
    });
    listen("scroll", () => {
      if (Math.abs(element.scrollLeft - position) > VISITOR_SCROLL_PX) {
        waitBeforeResuming();
      }
    });

    function advance(now: number) {
      if (element === null) {
        return;
      }
      const elapsed = Math.min(Math.max(now - lastFrame, 0), LONGEST_FRAME_MS);
      lastFrame = now;
      if (holds.size > 0 || now < resumeAt) {
        position = element.scrollLeft;
      } else {
        const end = element.scrollWidth - element.clientWidth;
        const next =
          position + (direction * SPEED_PX_PER_SECOND * elapsed) / 1000;
        position = Math.min(Math.max(next, 0), end);
        if (position !== next) {
          direction = -direction;
          waitBeforeResuming();
        }
        element.scrollLeft = position;
      }
      frame = requestAnimationFrame(advance);
    }
    let frame = requestAnimationFrame(advance);

    return () => {
      cancelAnimationFrame(frame);
      listeners.abort();
    };
  }, [track, enabled]);
}
