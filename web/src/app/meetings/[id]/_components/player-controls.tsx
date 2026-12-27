import { Button } from "@/components/ui/button";
import { ExternalLink, isWebUrl } from "@/components/ui/external-link";
import { Slider } from "@/components/ui/slider";
import { useReducedMotion } from "@/components/ui/use-reduced-motion";
import { formatOffset, formatSpokenOffset } from "@/lib/datetime";

import { useAudioPlayer, usePlayerState } from "./audio-player-context";
import type { AudioPlayerState } from "./audio-player-store";
import { PlayerIcon, type PlayerIconName } from "./player-icon";
import { scrollToLine, shownSentence, useLinePlace } from "./spoken-line";

const SKIPS = {
  back: { label: "Back 15 seconds", ms: -15_000 },
  forward: { label: "Forward 15 seconds", ms: 15_000 },
} as const;

const CONTROL_CLASS =
  "inline-flex shrink-0 cursor-pointer items-center justify-center rounded-(--radius-field) transition-colors duration-200 ease-(--ease-smooth)";

const QUIET_CLASS = `${CONTROL_CLASS} text-ink hover:bg-surface`;

const FOLLOWING_CLASS = `${CONTROL_CLASS} h-8 cursor-default gap-1.5 pr-3.5 pl-2.5 t-action text-ink pointer-coarse:h-11`;

const SIZES = {
  dock: {
    play: "size-9 pointer-coarse:size-11",
    icon: "size-8 pointer-coarse:size-11",
    speed: "h-8 min-w-9 pointer-coarse:h-11 pointer-coarse:min-w-11",
  },
  sheet: { play: "size-13", icon: "size-11", speed: "size-11" },
} as const;

type ControlSize = keyof typeof SIZES;

export function IconButton({
  label,
  icon,
  size,
  onClick,
  className = "",
}: {
  label: string;
  icon: PlayerIconName;
  size: ControlSize;
  onClick: () => void;
  className?: string | undefined;
}) {
  return (
    <Button
      type="button"
      variant="unstyled"
      aria-label={label}
      className={`${QUIET_CLASS} ${SIZES[size].icon} ${className}`}
      onClick={onClick}
    >
      <PlayerIcon name={icon} className="size-5.5" />
    </Button>
  );
}

export function PlayButton({ size }: { size: ControlSize }) {
  const { store } = useAudioPlayer();
  const running = usePlayerState(
    ({ status }) => status === "playing" || status === "loading",
  );
  return (
    <Button
      type="button"
      variant="unstyled"
      aria-label={running ? "Pause" : "Play"}
      className={`relative z-10 ${CONTROL_CLASS} ${SIZES[size].play} bg-primary text-white hover:bg-ink-muted`}
      onClick={store.toggle}
    >
      <PlayerIcon name={running ? "pause" : "play"} className="size-5.5" />
    </Button>
  );
}

export function SkipButton({
  direction,
  size,
  className,
}: {
  direction: keyof typeof SKIPS;
  size: ControlSize;
  className?: string;
}) {
  const { store } = useAudioPlayer();
  const { label, ms } = SKIPS[direction];
  return (
    <IconButton
      label={label}
      icon={direction}
      size={size}
      className={className}
      onClick={() => {
        store.skip(ms);
      }}
    />
  );
}

export function SpeedButton({
  size,
  className = "",
}: {
  size: ControlSize;
  className?: string;
}) {
  const { store } = useAudioPlayer();
  const speed = usePlayerState((state) => state.speed);
  return (
    <Button
      type="button"
      variant="unstyled"
      aria-label={`Speed ${speed} times`}
      className={`${QUIET_CLASS} t-action tabular-nums ${SIZES[size].speed} ${className}`}
      onClick={store.changeSpeed}
    >
      {speed}x
    </Button>
  );
}

function wholeSecond({ positionMs }: AudioPlayerState): number {
  return Math.floor(positionMs / 1000);
}

export function PositionSlider({ className }: { className?: string }) {
  const { store } = useAudioPlayer();
  const second = usePlayerState(wholeSecond);
  const lastSecond = usePlayerState(({ durationMs }) =>
    Math.ceil(durationMs / 1000),
  );
  return (
    <Slider
      label="Position in the meeting"
      value={second}
      max={lastSecond}
      valueText={formatSpokenOffset(second * 1000)}
      onChange={(seconds) => {
        store.seek(seconds * 1000);
      }}
      className={className}
    />
  );
}

export function ProgressLine() {
  const percent = usePlayerState(({ positionMs, durationMs }) =>
    durationMs > 0 ? Math.round((positionMs / durationMs) * 1000) / 10 : 0,
  );
  return (
    <div aria-hidden="true" className="h-0.5 bg-border">
      <div className="h-full bg-ink" style={{ width: `${percent}%` }} />
    </div>
  );
}

export function PlayedTime() {
  const second = usePlayerState(wholeSecond);
  return formatOffset(second * 1000);
}

export function TotalTime() {
  return formatOffset(usePlayerState((state) => state.durationMs));
}

export function SpokenSentence({ className }: { className: string }) {
  const { sentences } = useAudioPlayer();
  const sentence = usePlayerState(shownSentence);
  const spoken = usePlayerState((state) => state.sentence >= 0);
  return (
    <p className={`${className} ${spoken ? "" : "text-ink-muted"}`}>
      {sentences[sentence]?.text}
    </p>
  );
}

export function FailureNote() {
  const { recordingUrl } = useAudioPlayer();
  return (
    <div className="relative z-10 t-small">
      <p role="alert">The audio could not be loaded.</p>
      {isWebUrl(recordingUrl) ? (
        <p>
          <ExternalLink href={recordingUrl}>Watch the recording</ExternalLink>
        </p>
      ) : null}
    </div>
  );
}

function OnScreenLabel({ following }: { following: boolean }) {
  return following ? (
    <>
      <span
        aria-hidden="true"
        className="mx-0.5 size-1.5 rounded-full bg-coral"
      />
      Following
    </>
  ) : (
    "Follow along"
  );
}

export function FollowButton({
  onPress,
  className = "",
}: {
  onPress?: () => void;
  className?: string;
}) {
  const { store } = useAudioPlayer();
  const reducedMotion = useReducedMotion();
  const sentence = usePlayerState(shownSentence);
  const following = usePlayerState((state) => state.following);
  const { side, inTranscript } = useLinePlace(sentence);
  const settled = side === "on-screen" && following;

  function press() {
    onPress?.();
    store.follow();
    scrollToLine(sentence, reducedMotion);
  }

  return (
    <Button
      type="button"
      variant={settled ? "unstyled" : "secondary"}
      className={`${settled ? FOLLOWING_CLASS : "shrink-0"} ${side === "on-screen" ? "" : "pl-2.5"} ${className}`}
      onClick={press}
    >
      {side === "on-screen" ? (
        <OnScreenLabel following={following} />
      ) : (
        <>
          <PlayerIcon
            name={side === "above" ? "up" : "down"}
            className="size-4"
          />
          <span className="tabular-nums">
            Back to <PlayedTime />
            {inTranscript ? null : " in the transcript"}
          </span>
        </>
      )}
    </Button>
  );
}
