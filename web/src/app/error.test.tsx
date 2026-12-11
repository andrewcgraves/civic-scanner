import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import ErrorPage from "./error";

describe("ErrorPage", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("explains the failure, logs it and retries on request", () => {
    const logged = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const error = Object.assign(new Error("render failed"), {
      digest: "1234",
    });
    const retry = vi.fn();
    render(<ErrorPage error={error} retry={retry} />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Something went wrong" }),
    ).toBeVisible();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "This page could not be shown.",
    );
    expect(logged).toHaveBeenCalledExactlyOnceWith(
      "Page failed to render",
      error,
    );

    fireEvent.click(screen.getByRole("button", { name: "Try again" }));

    expect(retry).toHaveBeenCalledOnce();
  });
});
