import { renderToStaticMarkup } from "react-dom/server";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import GlobalError from "./global-error";

describe("GlobalError", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("renders its own English document", () => {
    const doc = new DOMParser().parseFromString(
      renderToStaticMarkup(
        <GlobalError error={new Error("layout failed")} retry={vi.fn()} />,
      ),
      "text/html",
    );

    expect(doc.documentElement.lang).toBe("en");
    expect(doc.title).toBe("Something went wrong | Civic Scanner");
    expect(doc.querySelector("main h1")?.textContent).toBe(
      "Something went wrong",
    );
  });

  it("logs the error and retries on request", () => {
    const logged = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const error = new Error("layout failed");
    const retry = vi.fn();
    render(<GlobalError error={error} retry={retry} />, {
      container: document,
    });

    expect(logged).toHaveBeenCalledWith("Page failed to render", error);

    fireEvent.click(screen.getByRole("button", { name: "Try again" }));

    expect(retry).toHaveBeenCalledOnce();
  });
});
