import { afterEach, describe, expect, it, vi } from "vitest";

const jar = vi.hoisted(() => new Map<string, string>());

vi.mock("next/headers", () => ({
  cookies: () => Promise.resolve({ has: (name: string) => jar.has(name) }),
}));

import { hasSessionCookie } from "./session";

describe("hasSessionCookie", () => {
  afterEach(() => {
    jar.clear();
    vi.unstubAllEnvs();
  });

  it("is false without the session cookie", async () => {
    jar.set("other", "x");

    expect(await hasSessionCookie()).toBe(false);
  });

  it("is true with AuthKit's default cookie", async () => {
    vi.stubEnv("WORKOS_COOKIE_NAME", undefined);
    jar.set("wos-session", "sealed");

    expect(await hasSessionCookie()).toBe(true);
  });

  it("follows WORKOS_COOKIE_NAME", async () => {
    vi.stubEnv("WORKOS_COOKIE_NAME", "civic-session");
    jar.set("wos-session", "sealed");

    expect(await hasSessionCookie()).toBe(false);

    jar.set("civic-session", "sealed");

    expect(await hasSessionCookie()).toBe(true);
  });
});
