import { describe, expect, it } from "vitest";

import { errorDigest } from "./errors";

describe("errorDigest", () => {
  it("reads a string digest and nothing else", () => {
    expect(errorDigest(Object.assign(new Error("x"), { digest: "42" }))).toBe(
      "42",
    );
    expect(errorDigest({ digest: 42 })).toBeUndefined();
    expect(errorDigest(new Error("x"))).toBeUndefined();
    expect(errorDigest("boom")).toBeUndefined();
    expect(errorDigest(null)).toBeUndefined();
  });
});
