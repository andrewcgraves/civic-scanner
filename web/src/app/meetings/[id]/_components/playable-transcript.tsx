"use client";

import { Fragment, type MouseEvent, type ReactNode } from "react";

import { Offset } from "@/components/ui/date-time";
import { formatOffset } from "@/lib/datetime";

import { useAudioPlayer, usePlayerState } from "./audio-player-context";
import { BLOCK_CLASS, BLOCK_TEXT_CLASS } from "./transcript-styles";

const ACTIVE_BLOCK_CLASS =
  "relative isolate before:absolute before:inset-y-0 before:-inset-x-4 before:-z-10 before:border-l-2 before:border-ink before:bg-white before:content-[''] sm:before:-inset-x-3 [&>a]:font-semibold";

const SENTENCES_CLASS =
  "*:cursor-pointer *:rounded-xs *:decoration-1 *:underline-offset-4 *:hover:underline";

const SPOKEN_CLASS = "bg-border shadow-[0_0_0_3px_var(--color-border)]";

function isPlainClick(event: MouseEvent): boolean {
  return !(event.metaKey || event.ctrlKey || event.shiftKey || event.altKey);
}

function hasSelectedText(): boolean {
  return (window.getSelection()?.toString() ?? "") !== "";
}

export function PlayableBlocks({
  className,
  children,
}: {
  className: string;
  children: ReactNode;
}) {
  const { store, sentences } = useAudioPlayer();

  function playClicked(event: MouseEvent<HTMLDivElement>) {
    const target = (event.target as Element).closest<HTMLElement>(
      "[data-sentence]",
    );
    const sentence = sentences[Number(target?.dataset.sentence)];
    if (target === null || sentence === undefined) {
      return;
    }
    if (target instanceof HTMLAnchorElement) {
      if (!isPlainClick(event)) {
        return;
      }
      event.preventDefault();
      window.history.replaceState(null, "", target.hash);
    } else if (hasSelectedText()) {
      return;
    }
    store.playFrom(sentence.startMs);
  }

  return (
    <div className={className} onClick={playClicked}>
      {children}
    </div>
  );
}

function sentenceClass(index: number, active: number): string | undefined {
  if (active === -1 || index < active) {
    return undefined;
  }
  return index === active ? SPOKEN_CLASS : "text-ink-muted";
}

export function PlayableBlock({
  id,
  startMs,
  first,
  count,
}: {
  id: string;
  startMs: number;
  first: number;
  count: number;
}) {
  const { sentences } = useAudioPlayer();
  const active = usePlayerState(({ status, sentence }) =>
    status !== "closed" && sentence >= first && sentence < first + count
      ? sentence
      : -1,
  );
  return (
    <div
      id={id}
      className={
        active === -1 ? BLOCK_CLASS : `${BLOCK_CLASS} ${ACTIVE_BLOCK_CLASS}`
      }
    >
      <a href={`#${id}`} data-sentence={first} className="t-small">
        <span className="sr-only">Play from </span>
        <Offset ms={startMs} />
      </a>
      <p className={`${BLOCK_TEXT_CLASS} ${SENTENCES_CLASS}`}>
        {sentences.slice(first, first + count).map((sentence, offset) => {
          const index = first + offset;
          return (
            <Fragment key={index}>
              {offset === 0 ? null : " "}
              <span
                data-sentence={index}
                title={`Play from ${formatOffset(sentence.startMs)}`}
                aria-current={index === active ? "true" : undefined}
                className={sentenceClass(index, active)}
              >
                {sentence.text}
              </span>
            </Fragment>
          );
        })}
      </p>
    </div>
  );
}
