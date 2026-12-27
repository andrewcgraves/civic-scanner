import { describe, expect, it, vi } from "vitest";

import { fakeAudio } from "@/test-support/audio";

import { createAudioPlayerStore } from "./audio-player-store";

const STARTS = [1000, 5000, 64_000];

function setup() {
  const store = createAudioPlayerStore({
    sentenceStarts: STARTS,
    durationMs: 100_000,
  });
  const audio = fakeAudio(document.createElement("audio"));
  const detach = store.attach(audio.element);
  return { store, audio, detach };
}

function playing() {
  const player = setup();
  player.store.toggle();
  player.audio.loaded(102.4);
  return player;
}

async function settle() {
  await Promise.resolve();
  await Promise.resolve();
}

describe("audio player store", () => {
  it("starts closed, never started, before the first sentence", () => {
    expect(setup().store.getState()).toEqual({
      status: "closed",
      positionMs: 0,
      durationMs: 100_000,
      sentence: -1,
      following: false,
      speed: 1,
      started: false,
    });
  });

  it("does nothing without an audio element", () => {
    const store = createAudioPlayerStore({
      sentenceStarts: STARTS,
      durationMs: 100_000,
    });

    store.toggle();
    store.seek(5000);
    store.close();

    expect(store.getState()).toMatchObject({ status: "closed", positionMs: 0 });
  });

  it("plays in the same call, and is loading until the element can play", () => {
    const { store, audio } = setup();

    store.toggle();

    expect(audio.play).toHaveBeenCalledTimes(1);
    expect(store.getState()).toMatchObject({
      status: "loading",
      started: true,
      following: false,
    });

    audio.loaded(102.4);

    expect(store.getState()).toMatchObject({
      status: "playing",
      durationMs: 102_400,
    });
  });

  it("follows the element's own position, waiting and pausing", () => {
    const { store, audio } = playing();

    audio.reach(5.2);
    expect(store.getState()).toMatchObject({ positionMs: 5200, sentence: 1 });

    audio.stall();
    expect(store.getState().status).toBe("loading");

    audio.element.pause();
    expect(store.getState().status).toBe("paused");
  });

  it("pauses and resumes in place", () => {
    const { store, audio } = playing();
    audio.reach(41);

    store.toggle();
    expect(store.getState()).toMatchObject({
      status: "paused",
      positionMs: 41_000,
    });

    store.toggle();
    expect(store.getState()).toMatchObject({
      status: "playing",
      positionMs: 41_000,
    });
    expect(audio.load).not.toHaveBeenCalled();
  });

  it("keeps a position chosen before the metadata is there and applies it then", () => {
    const { store, audio } = setup();

    store.playFrom(64_000);

    expect(audio.element.currentTime).toBe(0);
    expect(store.getState()).toMatchObject({
      status: "loading",
      positionMs: 64_000,
      sentence: 2,
      following: true,
    });

    audio.loaded(102.4);

    expect(audio.element.currentTime).toBe(64);
    expect(store.getState()).toMatchObject({
      status: "playing",
      positionMs: 64_000,
    });
  });

  it("skips within the recording without starting it", () => {
    const { store, audio } = playing();
    store.toggle();
    audio.reach(10);

    store.skip(-15_000);
    expect(audio.element.currentTime).toBe(0);
    store.skip(15_000);
    expect(audio.element.currentTime).toBe(15);
    store.seek(500_000);
    expect(audio.element.currentTime).toBe(102.4);
    expect(store.getState().status).toBe("paused");
  });

  it("stays open at the end and starts again from the beginning", () => {
    const { store, audio } = playing();

    audio.finish();
    expect(store.getState()).toMatchObject({
      status: "paused",
      positionMs: 102_400,
    });

    store.toggle();
    expect(audio.element.currentTime).toBe(0);
    expect(store.getState()).toMatchObject({
      status: "playing",
      positionMs: 0,
    });
  });

  it("plays from a chosen sentence after the end", () => {
    const { store, audio } = playing();
    audio.finish();

    store.playFrom(5000);

    expect(audio.element.currentTime).toBe(5);
  });

  it("reports a failure and retries by loading again at the same position", () => {
    const { store, audio } = playing();
    audio.reach(41);

    audio.fail();
    expect(store.getState()).toMatchObject({
      status: "failed",
      positionMs: 41_000,
    });

    store.toggle();
    expect(audio.load).toHaveBeenCalledTimes(1);
    expect(audio.play).toHaveBeenCalledTimes(2);
    expect(store.getState()).toMatchObject({
      status: "loading",
      positionMs: 41_000,
    });

    audio.loaded(102.4);
    expect(audio.element.currentTime).toBe(41);
    expect(store.getState().status).toBe("playing");
  });

  it("loads again when a failure is closed and resumed later", () => {
    const { store, audio } = playing();
    audio.reach(41);
    audio.fail();
    store.close();
    expect(store.getState().status).toBe("closed");

    store.toggle();

    expect(audio.load).toHaveBeenCalledTimes(1);
    expect(store.getState().positionMs).toBe(41_000);
  });

  it.each([
    ["AbortError", "loading"],
    ["NotAllowedError", "paused"],
    ["NotSupportedError", "failed"],
  ])("after a play refused with %s is %s", async (name, status) => {
    const { store, audio } = setup();
    audio.refuseNextPlay(name);

    store.toggle();
    await settle();

    expect(store.getState().status).toBe(status);
  });

  it("treats a refusal that is not an error object as a failure", async () => {
    const { store, audio } = setup();
    audio.play.mockReturnValueOnce(Promise.reject(new Error("odd")));

    store.toggle();
    await settle();
    expect(store.getState().status).toBe("failed");

    store.toggle();
    expect(audio.load).toHaveBeenCalledTimes(1);
  });

  it("stays closed when a play is refused after closing", async () => {
    const { store, audio } = setup();
    audio.refuseNextPlay("NotSupportedError");

    store.toggle();
    store.close();
    await settle();

    expect(store.getState().status).toBe("closed");
  });

  it("closes by pausing, keeps the position and stops following", () => {
    const { store, audio } = setup();
    store.playFrom(5000);
    audio.loaded(102.4);
    audio.reach(41);

    store.close();

    expect(audio.element.paused).toBe(true);
    expect(store.getState()).toMatchObject({
      status: "closed",
      positionMs: 41_000,
      following: false,
      started: true,
    });
  });

  it("opens again when the browser's own media controls start the audio", () => {
    const { store, audio } = playing();
    store.close();

    void audio.element.play();

    expect(store.getState().status).toBe("playing");
  });

  it("goes round the speeds and keeps the speed for a reload", () => {
    const { store, audio } = playing();
    const speeds = [1, 2, 3].map(() => {
      store.changeSpeed();
      return [audio.element.playbackRate, audio.element.defaultPlaybackRate];
    });

    expect(speeds).toEqual([
      [1.5, 1.5],
      [2, 2],
      [1, 1],
    ]);
  });

  it("follows and stops following on request", () => {
    const { store } = playing();

    store.follow();
    expect(store.getState().following).toBe(true);
    store.stopFollowing();
    expect(store.getState().following).toBe(false);
  });

  it("tells subscribers only about changes", () => {
    const { store, audio } = playing();
    const onChange = vi.fn();
    const unsubscribe = store.subscribe(onChange);

    audio.reach(5);
    audio.reach(5);
    expect(onChange).toHaveBeenCalledTimes(1);

    unsubscribe();
    audio.reach(6);
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it("pauses and stops listening when it is detached", () => {
    const { store, audio, detach } = playing();

    detach();
    expect(audio.element.paused).toBe(true);
    expect(store.getState().status).toBe("closed");

    audio.reach(50);
    store.toggle();
    expect(store.getState().positionMs).toBe(0);
    expect(audio.play).toHaveBeenCalledTimes(1);
  });
});
