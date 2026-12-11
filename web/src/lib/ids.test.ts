import { describe, expect, it } from "vitest";

import { isSlug, isUuid } from "./ids";

const ID = "8b0e6c43-3f3b-4f39-9a31-2a1f7c1a9e10";

describe("isSlug", () => {
  it.each(["la-metro", "octa", "a1", "a".repeat(100)])("accepts %s", (slug) => {
    expect(isSlug(slug)).toBe(true);
  });

  it.each([
    "",
    "La Metro",
    "la--metro",
    "-la",
    "la-",
    "la_metro",
    "../admin",
    "a".repeat(101),
  ])("rejects %j", (slug) => {
    expect(isSlug(slug)).toBe(false);
  });
});

describe("isUuid", () => {
  it("accepts a lower-case UUID only", () => {
    expect(isUuid(ID)).toBe(true);
    expect(isUuid(ID.toUpperCase())).toBe(false);
    expect(isUuid(`${ID}0`)).toBe(false);
    expect(isUuid("../me")).toBe(false);
    expect(isUuid("")).toBe(false);
  });
});
