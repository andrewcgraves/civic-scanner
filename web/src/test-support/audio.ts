import { vi } from "vitest";

export function fakeAudio(element: HTMLAudioElement) {
  const media = {
    paused: true,
    readyState: 0,
    currentTime: 0,
    duration: Number.NaN,
    error: null as MediaError | null,
  };
  const emit = (event: string) => {
    element.dispatchEvent(new Event(event));
  };
  let refusal: DOMException | null = null;

  for (const key of ["paused", "readyState", "duration", "error"] as const) {
    Object.defineProperty(element, key, { get: () => media[key] });
  }
  Object.defineProperty(element, "currentTime", {
    get: () => media.currentTime,
    set: (seconds: number) => {
      media.currentTime = seconds;
      emit("seeking");
    },
  });

  const play = vi.fn(() => {
    if (refusal !== null) {
      const error = refusal;
      refusal = null;
      return Promise.reject(error);
    }
    media.paused = false;
    emit("play");
    return Promise.resolve();
  });
  const pause = vi.fn(() => {
    if (!media.paused) {
      media.paused = true;
      emit("pause");
    }
  });
  const load = vi.fn(() => {
    Object.assign(media, {
      paused: true,
      readyState: 0,
      currentTime: 0,
      duration: Number.NaN,
      error: null,
    });
    emit("timeupdate");
  });
  Object.assign(element, { play, pause, load });

  return {
    element,
    play,
    pause,
    load,
    refuseNextPlay(name: string) {
      refusal = new DOMException("refused", name);
    },
    loaded(durationSeconds: number) {
      media.duration = durationSeconds;
      media.readyState = 4;
      emit("durationchange");
      emit("loadedmetadata");
      if (!media.paused) {
        emit("playing");
      }
    },
    reach(seconds: number) {
      media.currentTime = seconds;
      emit("timeupdate");
    },
    stall() {
      media.readyState = 2;
      emit("waiting");
    },
    finish() {
      media.currentTime = media.duration;
      media.paused = true;
      emit("pause");
      emit("ended");
    },
    fail() {
      media.error = { code: 4, message: "" } as MediaError;
      emit("error");
    },
  };
}
