import { act, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { OutlineEntry } from "./meeting-outline";
import {
  OutlineDisclosure,
  OutlineRail,
  READING_LINE_PX,
  currentOutlineId,
} from "./outline-rail";

const OUTLINE: OutlineEntry[] = [
  {
    id: "agenda",
    label: "Agenda",
    children: [
      { id: "agenda-summary", label: "Summary", children: [], times: [] },
    ],
    times: [],
  },
  {
    id: "transcript",
    label: "Recording and transcript",
    children: [
      {
        id: "recording-1-transcript",
        label: "Transcript",
        children: [],
        times: [
          { id: "transcript-1-0", startMs: 0 },
          { id: "transcript-1-4515", startMs: 4_515_000 },
        ],
      },
    ],
    times: [],
  },
];

const IDS = [
  "agenda",
  "agenda-summary",
  "transcript",
  "recording-1-transcript",
  "transcript-1-0",
  "transcript-1-4515",
];

function placeTargets(tops: Record<string, number>) {
  for (const id of IDS) {
    const target = document.getElementById(id) ?? document.createElement("div");
    target.id = id;
    target.getBoundingClientRect = () =>
      ({ top: tops[id] ?? 10_000 }) as DOMRect;
    document.body.append(target);
  }
}

describe("currentOutlineId", () => {
  afterEach(() => {
    document.body.innerHTML = "";
  });

  it("is the last anchor at or above the reading line", () => {
    placeTargets({
      agenda: -900,
      "agenda-summary": READING_LINE_PX,
      transcript: READING_LINE_PX + 1,
    });

    expect(currentOutlineId(IDS, document)).toBe("agenda-summary");
  });

  it("is nothing above the first section and skips missing anchors", () => {
    placeTargets({ agenda: 400 });

    expect(currentOutlineId([...IDS, "missing"], document)).toBeUndefined();
  });
});

describe("OutlineRail", () => {
  let frames: FrameRequestCallback[] = [];

  beforeEach(() => {
    frames = [];
    vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) => {
      frames.push(callback);
      return frames.length;
    });
    vi.stubGlobal("cancelAnimationFrame", vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    document.body.innerHTML = "";
  });

  function runFrames() {
    act(() => {
      const pending = frames;
      frames = [];
      for (const callback of pending) {
        callback(0);
      }
    });
  }

  it("links every section, part and time in page order", () => {
    render(<OutlineRail entries={OUTLINE} />);

    const rail = screen.getByRole("navigation", { name: "On this page" });
    expect(
      within(rail)
        .getAllByRole("link")
        .map((link) => [link.textContent, link.getAttribute("href")]),
    ).toEqual([
      ["Agenda", "#agenda"],
      ["Summary", "#agenda-summary"],
      ["Recording and transcript", "#transcript"],
      ["Transcript", "#recording-1-transcript"],
      ["0:00", "#transcript-1-0"],
      ["1:15:15", "#transcript-1-4515"],
      ["Back to top", "#main"],
    ]);
    expect(
      within(rail).getByRole("list", { name: "Times in the transcript" }),
    ).toBeVisible();
  });

  it("marks the time being read and its sections as the reader scrolls", () => {
    placeTargets({ agenda: -2000, "agenda-summary": 40 });
    render(<OutlineRail entries={OUTLINE} />);
    runFrames();

    const summary = screen.getByRole("link", { name: "Summary" });
    expect(summary).toHaveAttribute("aria-current", "location");
    expect(screen.getByRole("link", { name: "Agenda" })).toHaveClass(
      "text-ink",
    );
    expect(
      screen.getByRole("link", { name: "Recording and transcript" }),
    ).toHaveClass("text-ink-muted");

    placeTargets({
      agenda: -5000,
      "agenda-summary": -4000,
      transcript: -3000,
      "recording-1-transcript": -2000,
      "transcript-1-0": -1000,
      "transcript-1-4515": 0,
    });
    act(() => {
      window.dispatchEvent(new Event("scroll"));
      window.dispatchEvent(new Event("scroll"));
    });
    expect(frames).toHaveLength(1);
    runFrames();

    expect(screen.getByRole("link", { name: "1:15:15" })).toHaveAttribute(
      "aria-current",
      "location",
    );
    expect(summary).not.toHaveAttribute("aria-current");
    expect(screen.getByRole("link", { name: "Transcript" })).toHaveClass(
      "text-ink",
    );
    expect(screen.getByRole("link", { name: "Agenda" })).toHaveClass(
      "text-ink-muted",
    );
  });

  it("stops following the page once removed", () => {
    const remove = vi.spyOn(window, "removeEventListener");
    const { unmount } = render(<OutlineRail entries={OUTLINE} />);

    unmount();

    expect(remove).toHaveBeenCalledWith("scroll", expect.any(Function));
    expect(cancelAnimationFrame).toHaveBeenCalledWith(1);
  });
});

describe("OutlineDisclosure", () => {
  it("folds the sections and parts into a closed list", () => {
    const { container } = render(<OutlineDisclosure entries={OUTLINE} />);

    expect(container.querySelector("details")).not.toHaveAttribute("open");
    expect(screen.getByText("On this page", { selector: "summary" })).toBe(
      container.querySelector("summary"),
    );
    const nav = screen.getByRole("navigation", {
      name: "On this page",
      hidden: true,
    });
    expect(
      within(nav)
        .getAllByRole("link", { hidden: true })
        .map((link) => link.getAttribute("href")),
    ).toEqual([
      "#agenda",
      "#agenda-summary",
      "#transcript",
      "#recording-1-transcript",
    ]);
  });
});
