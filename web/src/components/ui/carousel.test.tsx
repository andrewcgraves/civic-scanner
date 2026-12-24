import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { Carousel } from "./carousel";

const PADDING = 10;
const ITEM_WIDTH = 100;
const ITEM_COUNT = 6;
const LOOP_WIDTH = ITEM_WIDTH * ITEM_COUNT;

const scrollTo = vi.fn();
let clientWidth = 400;

function stubLayout() {
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(
    () => clientWidth,
  );
  vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(
    ITEM_WIDTH,
  );
  vi.spyOn(HTMLElement.prototype, "offsetLeft", "get").mockImplementation(
    function (this: HTMLElement) {
      const siblings = [...(this.parentElement?.children ?? [])];
      return PADDING + siblings.indexOf(this) * ITEM_WIDTH;
    },
  );
}

function renderCarousel() {
  const labels = Array.from({ length: ITEM_COUNT }, (_, i) => `Card ${i}`);
  const view = render(
    <Carousel
      title="Agencies"
      listLabel="Agency cards"
      repeatedChildren={labels.map((label) => (
        <li key={label} aria-hidden="true">
          {label}
        </li>
      ))}
    >
      {labels.map((label) => (
        <li key={label}>{label}</li>
      ))}
    </Carousel>,
  );
  const track = screen.getByRole("list", { name: "Agency cards" });
  track.scrollTo = scrollTo;
  return { ...view, track };
}

function button(name: string) {
  return screen.getByRole("button", { name });
}

function pass(milliseconds: number) {
  act(() => {
    vi.advanceTimersByTime(milliseconds);
  });
}

function preferReducedMotion() {
  window.matchMedia = vi.fn(() =>
    Object.assign(new EventTarget(), { matches: true }),
  ) as unknown as typeof window.matchMedia;
}

describe("Carousel", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    clientWidth = 400;
    stubLayout();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    scrollTo.mockReset();
  });

  it("labels the section with its title", () => {
    renderCarousel();

    expect(screen.getByRole("region", { name: "Agencies" })).toBeVisible();
  });

  it("stays still without copies or controls when everything fits", () => {
    clientWidth = LOOP_WIDTH + 2 * PADDING;
    const { track } = renderCarousel();
    pass(10_000);

    expect(track.scrollLeft).toBe(0);
    expect(track.children).toHaveLength(ITEM_COUNT);
    expect(button("Pause scrolling")).toBeDisabled();
    expect(button("Scroll back")).toBeDisabled();
    expect(button("Scroll forward")).toBeDisabled();
  });

  it("starts looping when a resize leaves too little room", () => {
    clientWidth = LOOP_WIDTH + 2 * PADDING;
    const { track } = renderCarousel();

    clientWidth = 400;
    fireEvent(window, new Event("resize"));

    expect(track.children).toHaveLength(3 * ITEM_COUNT);
    expect(button("Scroll forward")).toBeEnabled();
  });

  it("exposes each card once to assistive technology", () => {
    renderCarousel();

    expect(screen.getAllByRole("listitem")).toHaveLength(ITEM_COUNT);
  });

  it("waits, then scrolls at a slow constant speed", () => {
    const { track } = renderCarousel();

    pass(1400);
    expect(track.scrollLeft).toBe(0);

    pass(1100);
    const start = track.scrollLeft;
    pass(5000);
    expect(track.scrollLeft - start).toBeGreaterThan(147);
    expect(track.scrollLeft - start).toBeLessThan(153);
  });

  it("wraps around after the last card", () => {
    const { track } = renderCarousel();
    track.scrollLeft = LOOP_WIDTH - 10;
    pass(3000);

    expect(track.scrollLeft).toBeGreaterThan(0);
    expect(track.scrollLeft).toBeLessThan(50);
  });

  it.each([
    ["the pointer is over it", "pointerenter", "pointerleave"],
    ["a card has focus", "focusin", "focusout"],
    ["a finger is on it", "touchstart", "touchend"],
    ["a finger is on it until cancelled", "touchstart", "touchcancel"],
  ])("holds while %s and resumes after", (_, start, end) => {
    const { track } = renderCarousel();
    pass(3000);

    fireEvent(track, new Event(start));
    const held = track.scrollLeft;
    pass(10_000);
    expect(track.scrollLeft).toBe(held);

    fireEvent(track, new Event(end));
    pass(1400);
    expect(track.scrollLeft).toBe(held);
    pass(1000);
    expect(track.scrollLeft).toBeGreaterThan(held);
  });

  it("waits for a visitor's own scroll to settle and continues from there", () => {
    const { track } = renderCarousel();
    pass(3000);

    track.scrollLeft = 300;
    fireEvent.scroll(track);
    pass(1400);
    expect(track.scrollLeft).toBe(300);
    pass(1000);
    expect(track.scrollLeft).toBeGreaterThan(300);
    expect(track.scrollLeft).toBeLessThan(340);
  });

  it("is not interrupted by its own scroll events", () => {
    const { track } = renderCarousel();
    pass(3000);

    const before = track.scrollLeft;
    fireEvent.scroll(track);
    pass(1000);

    expect(track.scrollLeft).toBeGreaterThan(before);
  });

  it("stops and starts with the pause button", () => {
    const { track } = renderCarousel();
    pass(3000);

    fireEvent.click(button("Pause scrolling"));
    const paused = track.scrollLeft;
    pass(10_000);
    expect(track.scrollLeft).toBe(paused);

    fireEvent.click(button("Start scrolling"));
    pass(3000);
    expect(track.scrollLeft).toBeGreaterThan(paused);
  });

  it("stays still under reduced motion until the visitor starts it", () => {
    preferReducedMotion();
    const { track } = renderCarousel();
    pass(10_000);
    expect(track.scrollLeft).toBe(0);

    fireEvent.click(button("Start scrolling"));
    pass(3000);
    expect(track.scrollLeft).toBeGreaterThan(0);
  });

  it("steps forward to a card edge and stops scrolling by itself", () => {
    const { track } = renderCarousel();
    track.scrollLeft = 130;

    fireEvent.click(button("Scroll forward"));

    expect(scrollTo).toHaveBeenCalledWith({ left: 500, behavior: "smooth" });
    expect(button("Start scrolling")).toBeEnabled();
    pass(10_000);
    expect(track.scrollLeft).toBe(130);
  });

  it("steps back past the first card into the previous loop", () => {
    const { track } = renderCarousel();

    fireEvent.click(button("Scroll back"));

    expect(track.scrollLeft).toBe(LOOP_WIDTH);
    expect(scrollTo).toHaveBeenCalledWith({ left: 300, behavior: "smooth" });
  });

  it("stops its animation when it unmounts", () => {
    const { unmount } = renderCarousel();
    pass(3000);

    unmount();

    expect(vi.getTimerCount()).toBe(0);
  });
});
