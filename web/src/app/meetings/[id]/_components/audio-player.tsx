"use client";

import { type ReactNode, useEffect, useMemo, useRef, useState } from "react";

import { AudioDock } from "./audio-dock";
import { AudioPlayerContext } from "./audio-player-context";
import { createAudioPlayerStore } from "./audio-player-store";
import type { MeetingAudio } from "./meeting-transcript";

export function AudioPlayer({
  audio,
  agencyName,
  title,
  children,
}: {
  audio: MeetingAudio;
  agencyName: string;
  title: string;
  children: ReactNode;
}) {
  const { src, recordingUrl, sentences, durationMs } = audio;
  const element = useRef<HTMLAudioElement>(null);
  const listenButton = useRef<HTMLButtonElement>(null);
  const [store] = useState(() =>
    createAudioPlayerStore({
      sentenceStarts: sentences.map((sentence) => sentence.startMs),
      durationMs,
    }),
  );
  const value = useMemo(
    () => ({
      store,
      sentences,
      meetingName: `${agencyName} · ${title}`,
      recordingUrl,
      listenButton,
    }),
    [store, sentences, agencyName, title, recordingUrl],
  );

  useEffect(
    () =>
      element.current === null ? undefined : store.attach(element.current),
    [store],
  );

  return (
    <AudioPlayerContext value={value}>
      {children}
      <audio ref={element} src={src} preload="none" />
      <AudioDock />
    </AudioPlayerContext>
  );
}
