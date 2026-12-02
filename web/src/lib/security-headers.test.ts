import { unstable_getResponseFromNextConfig } from "next/experimental/testing/server";
import { afterEach, describe, expect, it, vi } from "vitest";

import nextConfig from "../../next.config";
import { contentSecurityPolicy } from "./security-headers";

afterEach(() => {
  vi.unstubAllEnvs();
});

function directives(policy: string): Map<string, string[]> {
  return new Map(
    policy.split(";").map((directive) => {
      const [name = "", ...sources] = directive.trim().split(/\s+/);
      return [name, sources];
    }),
  );
}

describe("security headers", () => {
  it.each([
    ["a public page", "https://civic.example/", {}],
    [
      "a signed-in page",
      "https://civic.example/dashboard",
      { "wos-session": "sealed" },
    ],
  ])("are sent on %s", async (_page, url, cookies) => {
    const response = await unstable_getResponseFromNextConfig({
      url,
      nextConfig,
      cookies,
    });

    const policy = directives(
      response.headers.get("content-security-policy") ?? "",
    );
    expect(policy.get("frame-ancestors")).toEqual(["'none'"]);
    expect(policy.get("default-src")).toEqual(["'self'"]);
    expect(response.headers.get("referrer-policy")).toBe(
      "strict-origin-when-cross-origin",
    );
    expect(response.headers.get("permissions-policy")).toContain("camera=()");
  });

  it("lets the browser reach only the site and the PostHog ingest host", () => {
    vi.stubEnv("NEXT_PUBLIC_POSTHOG_KEY", "phc_test");
    vi.stubEnv("NEXT_PUBLIC_POSTHOG_HOST", "https://ph.civic.example/ingest");

    expect(directives(contentSecurityPolicy()).get("connect-src")).toEqual([
      "'self'",
      "https://ph.civic.example",
    ]);
  });

  it.each([
    ["without PostHog", "", "https://us.i.posthog.com"],
    ["with a same-site PostHog proxy", "phc_test", "/ingest"],
  ])("lets the browser reach only the site %s", (_case, key, host) => {
    vi.stubEnv("NEXT_PUBLIC_POSTHOG_KEY", key);
    vi.stubEnv("NEXT_PUBLIC_POSTHOG_HOST", host);

    expect(directives(contentSecurityPolicy()).get("connect-src")).toEqual([
      "'self'",
    ]);
  });

  it("loads scripts only from the site, and allows eval only in development", () => {
    vi.stubEnv("NODE_ENV", "production");
    expect(directives(contentSecurityPolicy()).get("script-src")).toEqual([
      "'self'",
      "'unsafe-inline'",
    ]);

    vi.stubEnv("NODE_ENV", "development");
    expect(directives(contentSecurityPolicy()).get("script-src")).toContain(
      "'unsafe-eval'",
    );
  });
});
