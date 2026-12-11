import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Input } from "./input";

describe("Input", () => {
  it("is a text box its label names", () => {
    render(
      <>
        <label htmlFor="name">Agency name</label>
        <Input id="name" name="name" defaultValue="LA Metro" />
      </>,
    );

    const box = screen.getByRole("textbox", { name: "Agency name" });
    fireEvent.change(box, { target: { value: "OCTA" } });

    expect(box).toHaveAttribute("type", "text");
    expect(box).toHaveValue("OCTA");
    expect(box).toBeValid();
  });

  it("reports an invalid value to assistive technology", () => {
    render(<Input aria-label="Website" aria-invalid />);

    expect(screen.getByRole("textbox", { name: "Website" })).toBeInvalid();
  });

  it("can be a number field", () => {
    render(<Input aria-label="Retries" type="number" defaultValue={3} />);

    const box = screen.getByRole("spinbutton", { name: "Retries" });

    expect(box).toHaveAttribute("type", "number");
    expect(box).toHaveValue(3);
  });

  it("can be read-only", () => {
    render(<Input aria-label="Signing secret" readOnly value="whsec_abc" />);

    const box = screen.getByRole("textbox", { name: "Signing secret" });

    expect(box).toHaveAttribute("readonly");
    expect(box).toHaveValue("whsec_abc");
  });
});
