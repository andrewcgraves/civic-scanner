import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { Slider } from "./slider";

function renderSlider(value: number, max: number) {
  const onChange = vi.fn();
  render(
    <Slider
      label="Position"
      value={value}
      max={max}
      valueText="25 seconds"
      onChange={onChange}
    />,
  );
  return { slider: screen.getByRole("slider", { name: "Position" }), onChange };
}

describe("Slider", () => {
  it("shows its value, spoken text and filled part", () => {
    const { slider } = renderSlider(25, 100);

    expect(slider).toHaveValue("25");
    expect(slider).toHaveAttribute("aria-valuetext", "25 seconds");
    expect(slider.style.getPropertyValue("--slider-fill")).toBe("25%");
  });

  it("hands over the number it is moved to", () => {
    const { slider, onChange } = renderSlider(25, 100);

    fireEvent.change(slider, { target: { value: "60" } });

    expect(onChange).toHaveBeenCalledWith(60);
  });

  it("is empty when there is no length", () => {
    const { slider } = renderSlider(0, 0);

    expect(slider.style.getPropertyValue("--slider-fill")).toBe("0%");
  });
});
