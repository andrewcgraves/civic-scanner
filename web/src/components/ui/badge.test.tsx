import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Badge } from "./badge";

describe("Badge", () => {
  it("renders neutral by default", () => {
    render(<Badge>Draft</Badge>);

    expect(screen.getByText("Draft")).toHaveClass("border-border", "text-ink");
  });

  it("uses the tone's colors", () => {
    render(<Badge tone="error">Failed</Badge>);

    expect(screen.getByText("Failed")).toHaveClass("bg-error/8", "text-error");
  });
});
