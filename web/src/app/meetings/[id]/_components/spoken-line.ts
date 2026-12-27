import { useEffect, useSyncExternalStore } from "react";

import { useReducedMotion } from "@/components/ui/use-reduced-motion";

import { useAudioPlayer, usePlayerState } from "./audio-player-context";
import type { AudioPlayerState } from "./audio-player-store";
import { isBeingRead, type LineSide, lineSide } from "./playback-position";

const LINE_FRACTION = 0.32;

export function shownSentence(state: AudioPlayerState): number {
  return Math.max(state.sentence, 0);
}

function findLine(sentence: number): HTMLElement | null {
  return document.querySelector(`span[data-sentence="${sentence}"]`);
}

function dockTop(): number {
  return (
    document.querySelector("[data-audio-dock]")?.getBoundingClientRect().top ??
    window.innerHeight
  );
}

export function scrollToLine(sentence: number, reducedMotion: boolean) {
  const line = findLine(sentence);
  if (line === null) {
    return;
  }
  const top =
    line.getBoundingClientRect().top +
    window.scrollY -
    window.innerHeight * LINE_FRACTION;
  window.scrollTo({
    top: Math.max(top, 0),
    behavior: reducedMotion ? "auto" : "smooth",
  });
}

function subscribeToViewport(onChange: () => void) {
  const listeners = new AbortController();
  const options = { passive: true, signal: listeners.signal };
  window.addEventListener("scroll", onChange, options);
  window.addEventListener("resize", onChange, options);
  return () => {
    listeners.abort();
  };
}

function readSide(sentence: number): LineSide {
  const line = findLine(sentence);
  return line === null
    ? "on-screen"
    : lineSide(line.getBoundingClientRect(), dockTop());
}

function readTranscriptBeingRead(sentence: number): boolean {
  const section = findLine(sentence)?.closest("section");
  return (
    section != null &&
    isBeingRead(section.getBoundingClientRect(), window.innerHeight)
  );
}

export function useLinePlace(sentence: number) {
  const side = useSyncExternalStore(subscribeToViewport, () =>
    readSide(sentence),
  );
  const inTranscript = useSyncExternalStore(subscribeToViewport, () =>
    readTranscriptBeingRead(sentence),
  );
  return { side, inTranscript };
}

const SCROLL_KEYS: ReadonlySet<string> = new Set([
  "ArrowUp",
  "ArrowDown",
  "PageUp",
  "PageDown",
  "Home",
  "End",
]);

function isInside(target: EventTarget | null, selector: string): boolean {
  return target instanceof Element && target.closest(selector) !== null;
}

function scrollsPage(event: Event): boolean {
  if (isInside(event.target, "dialog, input")) {
    return false;
  }
  if (event instanceof KeyboardEvent) {
    return (
      SCROLL_KEYS.has(event.key) ||
      (event.key === " " && !isInside(event.target, "button, summary"))
    );
  }
  if (event.type === "click") {
    return !event.defaultPrevented && isInside(event.target, 'a[href^="#"]');
  }
  return true;
}

export function useFollowing() {
  const { store } = useAudioPlayer();
  const reducedMotion = useReducedMotion();
  const following = usePlayerState((state) => state.following);
  const sentence = usePlayerState(shownSentence);

  useEffect(() => {
    if (following) {
      scrollToLine(sentence, reducedMotion);
    }
  }, [following, sentence, reducedMotion]);

  useEffect(() => {
    if (!following) {
      return;
    }
    const listeners = new AbortController();
    const letGo = (event: Event) => {
      if (scrollsPage(event)) {
        store.stopFollowing();
      }
    };
    for (const event of ["wheel", "touchmove", "keydown", "click"]) {
      window.addEventListener(event, letGo, {
        passive: true,
        signal: listeners.signal,
      });
    }
    return () => {
      listeners.abort();
    };
  }, [following, store]);
}
