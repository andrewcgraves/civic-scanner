"use client";

import { Button } from "@/components/ui/button";
import { Offset } from "@/components/ui/date-time";
import { formatOffset } from "@/lib/datetime";

import { useAudioPlayer, usePlayerState } from "./audio-player-context";
import type { AudioPlayerState } from "./audio-player-store";
import { PlayerIcon } from "./player-icon";

const SHORTEST_RESUME_MS = 1000;

function canResume({ started, positionMs, durationMs }: AudioPlayerState) {
  return (
    started &&
    positionMs >= SHORTEST_RESUME_MS &&
    durationMs - positionMs >= SHORTEST_RESUME_MS
  );
}

function listenLabel(state: AudioPlayerState): string {
  if (state.status === "playing" || state.status === "loading") {
    return "Pause";
  }
  return canResume(state)
    ? `Resume from ${formatOffset(state.positionMs)}`
    : "Listen";
}

export function ListenButton() {
  const { store, listenButton } = useAudioPlayer();
  const label = usePlayerState(listenLabel);
  const durationMs = usePlayerState((state) => state.durationMs);
  return (
    <>
      <Button
        ref={listenButton}
        type="button"
        variant="primary"
        className="pl-2.5 tabular-nums"
        onClick={store.toggle}
      >
        <PlayerIcon
          name={label === "Pause" ? "pause" : "play"}
          className="size-4.5"
        />
        {label}
      </Button>
      <span className="font-normal text-ink-muted">
        <span className="sr-only">Length </span>
        <Offset ms={durationMs} />
      </span>
    </>
  );
}
