import { sealData } from "iron-session";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const jar = vi.hoisted(() => new Map<string, string>());

vi.mock("next/headers", () => ({
  cookies: () =>
    Promise.resolve({
      has: (name: string) => jar.has(name),
      get: (name: string) => {
        const value = jar.get(name);
        return value === undefined ? undefined : { name, value };
      },
    }),
}));

import { hasSessionCookie } from "./session";

const PASSWORD = "session-test-cookie-password-0123456789";

function seal(data: unknown, password = PASSWORD) {
  return sealData(data, { password, ttl: 0 });
}

function sessionOf(user: unknown) {
  return { accessToken: "expired", refreshToken: "refresh-1", user };
}

async function loadSignedInUserId(env: Record<string, string | undefined>) {
  for (const [name, value] of Object.entries(env)) {
    vi.stubEnv(name, value);
  }
  vi.resetModules();
  return (await import("./session")).signedInUserId;
}

afterEach(() => {
  jar.clear();
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});

describe("hasSessionCookie", () => {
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

describe("signedInUserId", () => {
  let signedInUserId: () => Promise<string | undefined>;

  beforeEach(async () => {
    signedInUserId = await loadSignedInUserId({
      WORKOS_CLIENT_ID: "client_01TEST",
      WORKOS_COOKIE_PASSWORD: PASSWORD,
      NEXT_PUBLIC_WORKOS_REDIRECT_URI: "https://civic.example/auth/callback",
      WORKOS_COOKIE_NAME: undefined,
    });
  });

  it("is the WorkOS user id sealed in the session cookie", async () => {
    jar.set("wos-session", await seal(sessionOf({ id: "user_01" })));

    expect(await signedInUserId()).toBe("user_01");
  });

  it("follows WORKOS_COOKIE_NAME", async () => {
    vi.stubEnv("WORKOS_COOKIE_NAME", "civic-session");
    jar.set("wos-session", await seal(sessionOf({ id: "user_01" })));
    jar.set("civic-session", await seal(sessionOf({ id: "user_02" })));

    expect(await signedInUserId()).toBe("user_02");
  });

  it("is undefined without the session cookie", async () => {
    expect(await signedInUserId()).toBeUndefined();
  });

  it("is undefined for a cookie that was tampered with", async () => {
    const sealed = await seal(sessionOf({ id: "user_01" }));
    const parts = sealed.split("*");
    const encrypted = parts[4] ?? "";
    parts[4] = `${encrypted.startsWith("A") ? "B" : "A"}${encrypted.slice(1)}`;
    jar.set("wos-session", parts.join("*"));

    expect(await signedInUserId()).toBeUndefined();
  });

  it.each(["", "garbage", "Fe26.2*not*a*real*seal*at*all*~2"])(
    "is undefined for the cookie value %j, which is no seal",
    async (value) => {
      jar.set("wos-session", value);

      expect(await signedInUserId()).toBeUndefined();
    },
  );

  it("is undefined for a cookie sealed with another password", async () => {
    jar.set(
      "wos-session",
      await seal(
        sessionOf({ id: "user_01" }),
        "another-cookie-password-0123456789-abcdef",
      ),
    );

    expect(await signedInUserId()).toBeUndefined();
  });

  it.each([
    ["no user", {}],
    ["a null user", sessionOf(null)],
    ["a user without an id", sessionOf({ email: "person@example.com" })],
    ["an empty id", sessionOf({ id: "" })],
    ["an id that is not a string", sessionOf({ id: 1 })],
  ])("is undefined for a session with %s", async (_case, session) => {
    jar.set("wos-session", await seal(session));

    expect(await signedInUserId()).toBeUndefined();
  });

  it("is undefined when sign-in is not configured, even with a readable cookie", async () => {
    jar.set("wos-session", await seal(sessionOf({ id: "user_01" })));
    const signedOut = await loadSignedInUserId({
      WORKOS_CLIENT_ID: undefined,
      WORKOS_COOKIE_PASSWORD: undefined,
      NEXT_PUBLIC_WORKOS_REDIRECT_URI: undefined,
    });

    expect(await signedOut()).toBeUndefined();
  });

  it("is undefined when sign-in is misconfigured, even with a readable cookie", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    jar.set("wos-session", await seal(sessionOf({ id: "user_01" })));
    const signedOut = await loadSignedInUserId({
      WORKOS_CLIENT_ID: undefined,
    });

    expect(await signedOut()).toBeUndefined();
  });
});
