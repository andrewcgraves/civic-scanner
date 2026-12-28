export function activeSentence(
  starts: readonly number[],
  positionMs: number,
): number {
  let low = 0;
  let high = starts.length;
  while (low < high) {
    const middle = (low + high) >>> 1;
    if ((starts[middle] ?? Infinity) <= positionMs) {
      low = middle + 1;
    } else {
      high = middle;
    }
  }
  return low - 1;
}

export function clampPosition(positionMs: number, durationMs: number): number {
  return Math.min(Math.max(positionMs, 0), durationMs);
}

export type LineSide = "above" | "on-screen" | "below";

const EDGE_PX = 8;

export function lineSide(
  line: { top: number; bottom: number },
  viewBottom: number,
): LineSide {
  if (line.bottom < EDGE_PX) {
    return "above";
  }
  return line.top > viewBottom - EDGE_PX ? "below" : "on-screen";
}

const READING_FRACTION = 0.4;

export function isBeingRead(
  section: { top: number; bottom: number },
  viewportHeight: number,
): boolean {
  const readingLine = viewportHeight * READING_FRACTION;
  return section.top <= readingLine && section.bottom > readingLine;
}
