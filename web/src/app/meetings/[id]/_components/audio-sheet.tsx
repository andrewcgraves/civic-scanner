import type { RefObject } from "react";

import { Button } from "@/components/ui/button";

import { useAudioPlayer, usePlayerState } from "./audio-player-context";
import {
  FailureNote,
  FollowButton,
  IconButton,
  PlayButton,
  PlayedTime,
  PositionSlider,
  SkipButton,
  SpeedButton,
  SpokenSentence,
  TotalTime,
} from "./player-controls";

export function AudioSheet({
  ref,
  onClosePlayer,
}: {
  ref: RefObject<HTMLDialogElement | null>;
  onClosePlayer: () => void;
}) {
  const { meetingName } = useAudioPlayer();
  const failed = usePlayerState(({ status }) => status === "failed");
  const loading = usePlayerState(({ status }) => status === "loading");

  function dismiss() {
    ref.current?.close();
  }

  return (
    <dialog
      ref={ref}
      aria-label="Audio player"
      aria-busy={loading}
      className="mx-0 mt-auto mb-0 w-full max-w-none rounded-t-(--radius-card) border-t border-border bg-white text-ink backdrop:bg-ink/32"
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          dismiss();
        }
      }}
    >
      <div className="px-4 pt-2 pb-[calc(1.5rem+env(safe-area-inset-bottom))]">
        <Button
          type="button"
          variant="unstyled"
          aria-label="Close full controls"
          className="flex h-6 w-full cursor-pointer items-center justify-center pointer-coarse:h-11"
          onClick={dismiss}
        >
          <span
            aria-hidden="true"
            className="h-1 w-9 rounded-(--radius-pill) bg-border"
          />
        </Button>
        <p className="t-label text-ink-muted">{meetingName}</p>
        <div className="mt-1 mb-3 min-h-12">
          {failed ? <FailureNote /> : <SpokenSentence className="" />}
        </div>
        <PositionSlider />
        <div className="flex justify-between t-label text-ink-muted tabular-nums">
          <span>{loading ? "Loading audio…" : <PlayedTime />}</span>
          <span>
            <TotalTime />
          </span>
        </div>
        <div className="mt-2.5 mb-4 flex items-center justify-center gap-5">
          <SpeedButton size="sheet" />
          <SkipButton direction="back" size="sheet" />
          <PlayButton size="sheet" />
          <SkipButton direction="forward" size="sheet" />
          <IconButton
            label="Close player"
            icon="close"
            size="sheet"
            onClick={onClosePlayer}
          />
        </div>
        <div className="flex justify-center">
          <FollowButton onPress={dismiss} />
        </div>
      </div>
    </dialog>
  );
}
