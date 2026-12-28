import { describe, expect, it } from "vitest";

import {
  activeSentence,
  clampPosition,
  isBeingRead,
  lineSide,
} from "./playback-position";

describe("activeSentence", () => {
  const starts = [1000, 5000, 5000, 9000];

  it.each([
    [0, -1],
    [999, -1],
    [1000, 0],
    [4999, 0],
    [5000, 2],
    [8999, 2],
    [9000, 3],
    [1_000_000, 3],
  ])("at %i ms is the last sentence that has started", (position, index) => {
    expect(activeSentence(starts, position)).toBe(index);
  });

  it("is none for a transcript without sentences", () => {
    expect(activeSentence([], 1000)).toBe(-1);
  });
});

describe("clampPosition", () => {
  it.each([
    [-15_000, 0],
    [30_000, 30_000],
    [70_000, 60_000],
  ])("keeps %i ms inside the recording", (position, clamped) => {
    expect(clampPosition(position, 60_000)).toBe(clamped);
  });
});

describe("lineSide", () => {
  it.each([
    [{ top: -40, bottom: 7 }, "above"],
    [{ top: -10, bottom: 18 }, "on-screen"],
    [{ top: 592, bottom: 620 }, "on-screen"],
    [{ top: 593, bottom: 621 }, "below"],
  ] as const)("of %o against a dock at 600 is %s", (line, side) => {
    expect(lineSide(line, 600)).toBe(side);
  });
});

describe("isBeingRead", () => {
  it.each([
    [{ top: 401, bottom: 5000 }, false],
    [{ top: 400, bottom: 5000 }, true],
    [{ top: -3000, bottom: 401 }, true],
    [{ top: -3000, bottom: 400 }, false],
  ])("of a section at %o is %s", (section, reading) => {
    expect(isBeingRead(section, 1000)).toBe(reading);
  });
});
