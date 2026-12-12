import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ProseText, paragraphsOf } from "./prose-text";

describe("ProseText", () => {
  it("renders each line as a paragraph with no box or note", () => {
    const { container } = render(
      <ProseText
        text={
          "First part.\n\nSecond part.\nThis summary covers only the first part of the agenda."
        }
      />,
    );

    expect(container.querySelectorAll(".prose p")).toHaveLength(3);
    expect(container.querySelector(".border")).toBeNull();
  });

  it("escapes markup in the text", () => {
    const { container } = render(<ProseText text="<b>bold</b>" />);

    expect(container.querySelector(".prose b")).toBeNull();
    expect(screen.getByText("<b>bold</b>")).toBeVisible();
  });
});

describe("paragraphsOf", () => {
  it("drops blank lines and trims", () => {
    expect(paragraphsOf("  a \n\n \n b")).toEqual(["a", "b"]);
  });
});
