import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { Carousel } from "./carousel";

function renderCarousel() {
  render(
    <Carousel title="Agencies" listLabel="Agency cards">
      <li>One</li>
      <li>Two</li>
    </Carousel>,
  );
  return screen.getByRole("list", { name: "Agency cards" });
}

function setScroll(
  track: HTMLElement,
  { left, client, width }: { left: number; client: number; width: number },
) {
  Object.defineProperty(track, "scrollLeft", {
    value: left,
    configurable: true,
  });
  Object.defineProperty(track, "clientWidth", {
    value: client,
    configurable: true,
  });
  Object.defineProperty(track, "scrollWidth", {
    value: width,
    configurable: true,
  });
}

describe("Carousel", () => {
  it("labels the section with its title", () => {
    renderCarousel();

    expect(screen.getByRole("region", { name: "Agencies" })).toBeVisible();
  });

  it("disables both buttons when everything fits", () => {
    renderCarousel();

    expect(screen.getByRole("button", { name: "Scroll back" })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Scroll forward" }),
    ).toBeDisabled();
  });

  it("enables the buttons that have somewhere to go as the track scrolls", () => {
    const track = renderCarousel();

    setScroll(track, { left: 0, client: 400, width: 1000 });
    fireEvent.scroll(track);
    expect(screen.getByRole("button", { name: "Scroll back" })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Scroll forward" }),
    ).toBeEnabled();

    setScroll(track, { left: 300, client: 400, width: 1000 });
    fireEvent.scroll(track);
    expect(screen.getByRole("button", { name: "Scroll back" })).toBeEnabled();
    expect(
      screen.getByRole("button", { name: "Scroll forward" }),
    ).toBeEnabled();

    setScroll(track, { left: 600, client: 400, width: 1000 });
    fireEvent.scroll(track);
    expect(
      screen.getByRole("button", { name: "Scroll forward" }),
    ).toBeDisabled();
  });

  it("scrolls most of a view at a time in either direction", () => {
    const track = renderCarousel();
    const scrollBy = vi.fn();
    track.scrollBy = scrollBy;
    setScroll(track, { left: 300, client: 400, width: 1000 });
    fireEvent.scroll(track);

    fireEvent.click(screen.getByRole("button", { name: "Scroll forward" }));
    fireEvent.click(screen.getByRole("button", { name: "Scroll back" }));

    expect(scrollBy).toHaveBeenNthCalledWith(1, {
      left: 320,
      behavior: "smooth",
    });
    expect(scrollBy).toHaveBeenNthCalledWith(2, {
      left: -320,
      behavior: "smooth",
    });
  });

  it("rechecks its edges when the window resizes", () => {
    const track = renderCarousel();
    setScroll(track, { left: 0, client: 400, width: 1000 });

    fireEvent(window, new Event("resize"));

    expect(
      screen.getByRole("button", { name: "Scroll forward" }),
    ).toBeEnabled();
  });
});
