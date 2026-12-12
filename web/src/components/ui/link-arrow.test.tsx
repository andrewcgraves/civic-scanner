import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { LinkArrow } from "./link-arrow";

describe("LinkArrow", () => {
  it.each([
    [undefined, "→"],
    ["forward", "→"],
    ["back", "←"],
    ["out", "↗"],
  ] as const)(
    "draws %j as %s and hides it from screen readers",
    (direction, glyph) => {
      const { container } = render(
        direction === undefined ? (
          <LinkArrow />
        ) : (
          <LinkArrow direction={direction} />
        ),
      );

      const arrow = container.querySelector("span");
      expect(arrow).toHaveTextContent(glyph);
      expect(arrow).toHaveAttribute("aria-hidden", "true");
    },
  );
});
