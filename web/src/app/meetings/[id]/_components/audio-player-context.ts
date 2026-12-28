import {
  createContext,
  type RefObject,
  useContext,
  useSyncExternalStore,
} from "react";

import type { AudioPlayerState, AudioPlayerStore } from "./audio-player-store";
import type { Sentence } from "./meeting-transcript";

export interface AudioPlayerValue {
  store: AudioPlayerStore;
  sentences: readonly Sentence[];
  meetingName: string;
  recordingUrl: string;
  listenButton: RefObject<HTMLButtonElement | null>;
}

export const AudioPlayerContext = createContext<AudioPlayerValue | null>(null);

export function useAudioPlayer(): AudioPlayerValue {
  const value = useContext(AudioPlayerContext);
  if (value === null) {
    throw new Error("Audio controls need an AudioPlayer around them.");
  }
  return value;
}

export function usePlayerState<T extends string | number | boolean>(
  select: (state: AudioPlayerState) => T,
): T {
  const { store } = useAudioPlayer();
  const read = () => select(store.getState());
  return useSyncExternalStore(store.subscribe, read, read);
}
