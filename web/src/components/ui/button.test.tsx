import { createRef, type SubmitEvent } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { Button } from "./button";

describe("Button", () => {
  it("is a button of the given type that runs its click handler", () => {
    const onClick = vi.fn();
    render(
      <Button type="button" onClick={onClick}>
        Save
      </Button>,
    );

    const button = screen.getByRole("button", { name: "Save" });
    fireEvent.click(button);

    expect(button).toHaveAttribute("type", "button");
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it("submits its form", () => {
    const onSubmit = vi.fn((event: SubmitEvent) => {
      event.preventDefault();
    });
    render(
      <form onSubmit={onSubmit}>
        <Button type="submit" variant="primary">
          Send
        </Button>
      </form>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Send" }));

    expect(onSubmit).toHaveBeenCalledTimes(1);
  });

  it("ignores clicks while disabled", () => {
    const onClick = vi.fn();
    render(
      <Button type="button" variant="danger" disabled onClick={onClick}>
        Delete
      </Button>,
    );

    const button = screen.getByRole("button", { name: "Delete" });
    fireEvent.click(button);

    expect(button).toBeDisabled();
    expect(onClick).not.toHaveBeenCalled();
  });

  it("hands its element to a ref", () => {
    const ref = createRef<HTMLButtonElement>();
    render(
      <Button ref={ref} type="button" variant="unstyled" aria-expanded={false}>
        Account
      </Button>,
    );

    expect(ref.current).toBe(screen.getByRole("button", { name: "Account" }));
  });
});
