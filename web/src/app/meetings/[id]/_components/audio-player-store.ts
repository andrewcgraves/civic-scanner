import { activeSentence, clampPosition } from "./playback-position";

type AudioStatus = "closed" | "loading" | "playing" | "paused" | "failed";

const SPEEDS = [1, 1.5, 2] as const;

type Speed = (typeof SPEEDS)[number];

export interface AudioPlayerState {
  status: AudioStatus;
  positionMs: number;
  durationMs: number;
  sentence: number;
  following: boolean;
  speed: Speed;
  started: boolean;
}

export interface AudioPlayerStore {
  getState: () => AudioPlayerState;
  subscribe: (onChange: () => void) => () => void;
  attach: (element: HTMLAudioElement) => () => void;
  toggle: () => void;
  playFrom: (positionMs: number) => void;
  seek: (positionMs: number) => void;
  skip: (deltaMs: number) => void;
  changeSpeed: () => void;
  follow: () => void;
  stopFollowing: () => void;
  close: () => void;
}

const MEDIA_EVENTS = [
  "play",
  "playing",
  "waiting",
  "pause",
  "timeupdate",
  "seeking",
  "seeked",
  "ended",
  "durationchange",
  "error",
] as const;

function readStatus(
  audio: HTMLAudioElement,
  current: AudioStatus,
): AudioStatus {
  if (current === "closed" && audio.paused) {
    return "closed";
  }
  if (audio.error !== null) {
    return "failed";
  }
  if (audio.paused) {
    return "paused";
  }
  return audio.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA
    ? "playing"
    : "loading";
}

function readDuration(audio: HTMLAudioElement, current: number): number {
  return Number.isFinite(audio.duration) && audio.duration > 0
    ? Math.round(audio.duration * 1000)
    : current;
}

function nextSpeed(speed: Speed): Speed {
  return SPEEDS.find((candidate) => candidate > speed) ?? SPEEDS[0];
}

function errorName(error: unknown): string {
  return error instanceof Error || error instanceof DOMException
    ? error.name
    : "";
}

export function createAudioPlayerStore({
  sentenceStarts,
  durationMs,
}: {
  sentenceStarts: readonly number[];
  durationMs: number;
}): AudioPlayerStore {
  const listeners = new Set<() => void>();
  let audio: HTMLAudioElement | null = null;
  let pendingMs: number | null = null;
  let state: AudioPlayerState = {
    status: "closed",
    positionMs: 0,
    durationMs,
    sentence: activeSentence(sentenceStarts, 0),
    following: false,
    speed: 1,
    started: false,
  };

  function update(changes: Partial<Omit<AudioPlayerState, "sentence">>) {
    const merged = { ...state, ...changes };
    const next = {
      ...merged,
      sentence: activeSentence(sentenceStarts, merged.positionMs),
    };
    const keys = Object.keys(next) as (keyof AudioPlayerState)[];
    if (keys.every((key) => next[key] === state[key])) {
      return;
    }
    state = next;
    for (const listener of listeners) {
      listener();
    }
  }

  function readElement(element: HTMLAudioElement) {
    update({
      status: readStatus(element, state.status),
      positionMs: pendingMs ?? Math.round(element.currentTime * 1000),
      durationMs: readDuration(element, state.durationMs),
    });
  }

  function applyPending(element: HTMLAudioElement) {
    if (pendingMs !== null) {
      element.currentTime = pendingMs / 1000;
      pendingMs = null;
    }
    readElement(element);
  }

  function seek(positionMs: number) {
    if (audio === null) {
      return;
    }
    const target = clampPosition(positionMs, state.durationMs);
    if (audio.readyState < HTMLMediaElement.HAVE_METADATA) {
      pendingMs = target;
    } else {
      audio.currentTime = target / 1000;
    }
    readElement(audio);
  }

  function rejected(error: unknown) {
    const name = errorName(error);
    if (name === "AbortError" || state.status === "closed") {
      return;
    }
    update({ status: name === "NotAllowedError" ? "paused" : "failed" });
  }

  function play() {
    if (audio === null) {
      return;
    }
    if (state.status === "failed" || audio.error !== null) {
      pendingMs = state.positionMs;
      audio.load();
    } else if (state.positionMs >= state.durationMs) {
      seek(0);
    }
    update({
      status:
        audio.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA
          ? "playing"
          : "loading",
      started: true,
    });
    audio.play().catch(rejected);
  }

  return {
    getState: () => state,
    subscribe(onChange) {
      listeners.add(onChange);
      return () => {
        listeners.delete(onChange);
      };
    },
    attach(element) {
      const events = new AbortController();
      audio = element;
      for (const event of MEDIA_EVENTS) {
        element.addEventListener(
          event,
          () => {
            readElement(element);
          },
          { signal: events.signal },
        );
      }
      element.addEventListener(
        "loadedmetadata",
        () => {
          applyPending(element);
        },
        { signal: events.signal },
      );
      return () => {
        events.abort();
        element.pause();
        audio = null;
        update({ status: "closed", following: false });
      };
    },
    toggle() {
      if (state.status === "playing" || state.status === "loading") {
        audio?.pause();
      } else {
        play();
      }
    },
    playFrom(positionMs) {
      seek(positionMs);
      update({ following: true });
      play();
    },
    seek,
    skip(deltaMs) {
      seek(state.positionMs + deltaMs);
    },
    changeSpeed() {
      const speed = nextSpeed(state.speed);
      if (audio !== null) {
        audio.defaultPlaybackRate = speed;
        audio.playbackRate = speed;
      }
      update({ speed });
    },
    follow() {
      update({ following: true });
    },
    stopFollowing() {
      update({ following: false });
    },
    close() {
      audio?.pause();
      update({ status: "closed", following: false });
    },
  };
}
