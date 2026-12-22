import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ headers: vi.fn() }));

vi.mock("next/headers", () => ({ headers: mocks.headers }));

import {
  requestVisitorHeaders,
  VISITOR_ADDRESS_HEADER,
  VISITOR_SECRET_HEADER,
  visitorHeaders,
} from "./visitor";

const SECRET = "0123456789abcdef0123456789abcdef";

afterEach(() => {
  vi.unstubAllEnvs();
  mocks.headers.mockReset();
});

describe("visitorHeaders", () => {
  it("forwards the visitor's address with the secret", () => {
    expect(
      visitorHeaders(new Headers({ "x-real-ip": " 203.0.113.9 " }), SECRET),
    ).toEqual({
      [VISITOR_ADDRESS_HEADER]: "203.0.113.9",
      [VISITOR_SECRET_HEADER]: SECRET,
    });
  });

  it.each([
    ["no secret", { "x-real-ip": "203.0.113.9" }, ""],
    ["no visitor address", {}, SECRET],
    [
      "only a forwarded-for chain",
      { "x-forwarded-for": "198.51.100.1" },
      SECRET,
    ],
  ])("forwards nothing with %s", (_, incoming, secret) => {
    expect(visitorHeaders(new Headers(incoming), secret)).toEqual({});
  });
});

describe("requestVisitorHeaders", () => {
  it("reads the request's headers when the secret is set", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", SECRET);
    mocks.headers.mockResolvedValue(
      new Headers({ "x-real-ip": "2001:db8::1" }),
    );

    expect(await requestVisitorHeaders()).toEqual({
      [VISITOR_ADDRESS_HEADER]: "2001:db8::1",
      [VISITOR_SECRET_HEADER]: SECRET,
    });
  });

  it("does not read the request without a secret", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", "");

    expect(await requestVisitorHeaders()).toEqual({});
    expect(mocks.headers).not.toHaveBeenCalled();
  });

  it("forwards nothing outside a request", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", SECRET);
    mocks.headers.mockRejectedValue(new Error("outside a request scope"));

    expect(await requestVisitorHeaders()).toEqual({});
  });
});
