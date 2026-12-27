import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach, beforeEach, vi } from "vitest";

beforeEach(() => {
  window.matchMedia = vi.fn((query: string) =>
    Object.assign(new EventTarget(), { matches: false, media: query }),
  ) as unknown as typeof window.matchMedia;
});

afterEach(() => {
  cleanup();
});
