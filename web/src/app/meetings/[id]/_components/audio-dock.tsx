import { useRef } from "react";

import { useAudioPlayer, usePlayerState } from "./audio-player-context";
import { AudioSheet } from "./audio-sheet";
import {
  FailureNote,
  FollowButton,
  IconButton,
  PlayButton,
  PlayedTime,
  PositionSlider,
  ProgressLine,
  SkipButton,
  SpeedButton,
  SpokenSentence,
  TotalTime,
} from "./player-controls";
import { useFollowing } from "./spoken-line";

const DOCK_CLASS =
  "fixed inset-x-0 bottom-0 z-40 border-t border-border bg-white pb-[env(safe-area-inset-bottom)] max-sm:inset-x-2 max-sm:bottom-[calc(0.5rem+env(safe-area-inset-bottom))] max-sm:rounded-(--radius-card) max-sm:border max-sm:pb-0 max-sm:shadow-(--shadow-panel)";

const OPEN_CLASS = "after:absolute after:inset-0 after:content-[''] sm:hidden";

const WIDE_ONLY = "max-sm:hidden";

const WIDE_ONLY_ABOVE_SLIDER = `relative z-10 ${WIDE_ONLY}`;

function NowPlaying() {
  const loading = usePlayerState(({ status }) => status === "loading");
  const failed = usePlayerState(({ status }) => status === "failed");
  if (failed) {
    return <FailureNote />;
  }
  return (
    <>
      <p className="t-label text-ink-muted tabular-nums">
        {loading ? (
          "Loading audio…"
        ) : (
          <>
            <PlayedTime /> of <TotalTime />
          </>
        )}
      </p>
      <SpokenSentence className="truncate" />
    </>
  );
}

function OpenDock() {
  const { store, listenButton } = useAudioPlayer();
  const loading = usePlayerState(({ status }) => status === "loading");
  const sheet = useRef<HTMLDialogElement>(null);
  useFollowing();

  function close() {
    sheet.current?.close();
    store.close();
    listenButton.current?.focus({ preventScroll: true });
  }

  return (
    <>
      <section
        aria-label="Audio player"
        aria-busy={loading}
        data-audio-dock=""
        className={DOCK_CLASS}
      >
        <PositionSlider
          className={`absolute inset-x-0 -top-2.5 pointer-coarse:-top-5.5 ${WIDE_ONLY}`}
        />
        <div className="pointer-events-none absolute inset-0 overflow-hidden rounded-[inherit] sm:hidden">
          <ProgressLine />
        </div>
        <div className="mx-auto flex h-16 w-full max-w-4xl items-center gap-3 pr-2 pl-3 sm:px-6">
          <PlayButton size="dock" />
          <SkipButton
            direction="back"
            size="dock"
            className={WIDE_ONLY_ABOVE_SLIDER}
          />
          <SkipButton
            direction="forward"
            size="dock"
            className={WIDE_ONLY_ABOVE_SLIDER}
          />
          <div className="min-w-0 flex-1">
            <NowPlaying />
          </div>
          <FollowButton className={WIDE_ONLY_ABOVE_SLIDER} />
          <SpeedButton size="dock" className={WIDE_ONLY_ABOVE_SLIDER} />
          <IconButton
            label="Close player"
            icon="close"
            size="dock"
            className={WIDE_ONLY_ABOVE_SLIDER}
            onClick={close}
          />
          <IconButton
            label="Open player"
            icon="open"
            size="dock"
            className={OPEN_CLASS}
            onClick={() => {
              sheet.current?.showModal();
            }}
          />
        </div>
      </section>
      <AudioSheet ref={sheet} onClosePlayer={close} />
    </>
  );
}

export function AudioDock() {
  const open = usePlayerState(({ status }) => status !== "closed");
  return open ? <OpenDock /> : null;
}
