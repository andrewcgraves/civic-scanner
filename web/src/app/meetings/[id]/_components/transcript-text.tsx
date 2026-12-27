import { LINK_CLASS } from "@/components/ui/link-styles";
import { Offset } from "@/components/ui/date-time";
import { Notice } from "@/components/ui/notice";
import type { TranscriptSegment } from "@/lib/api/client";

import { PlayableBlock, PlayableBlocks } from "./playable-transcript";
import { layoutTranscript } from "./transcript-blocks";
import {
  BLOCK_CLASS,
  BLOCK_TEXT_CLASS,
  BLOCKS_CLASS,
} from "./transcript-styles";

export const TRANSCRIPT_EMPTY =
  "This transcript has no text. The recording may have no speech, or the transcription found none.";

export function TranscriptText({
  segments,
  anchorPrefix,
  recordingLabel,
  playable = false,
}: {
  segments: readonly TranscriptSegment[];
  anchorPrefix: string;
  recordingLabel: string;
  playable?: boolean;
}) {
  const { blocks, untimed, jumps } = layoutTranscript(segments, anchorPrefix);

  if (blocks.length === 0 && untimed === null) {
    return <Notice>{TRANSCRIPT_EMPTY}</Notice>;
  }

  const untimedBlock =
    untimed === null ? null : (
      <div id={untimed.id} className={BLOCK_CLASS}>
        <p className="t-small text-ink-muted">No usable time</p>
        <p className={BLOCK_TEXT_CLASS}>{untimed.text}</p>
      </div>
    );

  return (
    <div>
      {jumps.length === 0 ? null : (
        <nav
          aria-label={`Jump to a time in ${recordingLabel}`}
          className="mb-4 t-small"
        >
          <p className="mb-1 text-ink-muted">Jump to</p>
          <ul className="flex flex-wrap gap-x-4 gap-y-1">
            {jumps.map((jump) => (
              <li key={jump.id}>
                <a href={`#${jump.id}`} className={LINK_CLASS}>
                  <Offset ms={jump.startMs} />
                </a>
              </li>
            ))}
          </ul>
        </nav>
      )}
      {playable ? (
        <PlayableBlocks className={BLOCKS_CLASS}>
          {blocks.map((block) => (
            <PlayableBlock
              key={block.id}
              id={block.id}
              startMs={block.startMs}
              first={block.firstSentence}
              count={block.sentences.length}
            />
          ))}
          {untimedBlock}
        </PlayableBlocks>
      ) : (
        <div className={BLOCKS_CLASS}>
          {blocks.map((block) => (
            <div key={block.id} id={block.id} className={BLOCK_CLASS}>
              <a href={`#${block.id}`} className="t-small">
                <span className="sr-only">Link to </span>
                <Offset ms={block.startMs} />
              </a>
              <p className={BLOCK_TEXT_CLASS}>{block.text}</p>
            </div>
          ))}
          {untimedBlock}
        </div>
      )}
    </div>
  );
}
