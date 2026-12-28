import { unstable_getResponseFromNextConfig } from "next/experimental/testing/server";
import { afterEach, describe, expect, it, vi } from "vitest";

import nextConfig from "../../next.config";
import { contentSecurityPolicy } from "./security-headers";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.resetModules();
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

    expect(directives(contentSecurityPolicy(false)).get("connect-src")).toEqual(
      ["'self'", "https://ph.civic.example"],
    );
  });

  it.each([
    ["without PostHog", "", "https://us.i.posthog.com"],
    ["with a same-site PostHog proxy", "phc_test", "/ingest"],
  ])("lets the browser reach only the site %s", (_case, key, host) => {
    vi.stubEnv("NEXT_PUBLIC_POSTHOG_KEY", key);
    vi.stubEnv("NEXT_PUBLIC_POSTHOG_HOST", host);

    expect(directives(contentSecurityPolicy(false)).get("connect-src")).toEqual(
      ["'self'"],
    );
  });

  it("loads scripts only from the site, and allows eval only in development", () => {
    expect(directives(contentSecurityPolicy(false)).get("script-src")).toEqual([
      "'self'",
      "'unsafe-inline'",
    ]);

    expect(directives(contentSecurityPolicy(true)).get("script-src")).toContain(
      "'unsafe-eval'",
    );
  });

  async function mediaSources(apiBaseUrl: string, development: boolean) {
    vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", apiBaseUrl);
    vi.resetModules();
    const headers = await import("./security-headers");
    return directives(headers.contentSecurityPolicy(development)).get(
      "media-src",
    );
  }

  it("plays audio only from the site, the API and the audio store", async () => {
    expect(await mediaSources("https://api.civic.example/v1", false)).toEqual([
      "'self'",
      "https://api.civic.example",
      "https://*.t3.storageapi.dev",
    ]);
  });

  it("leaves out an API address that is not a full URL", async () => {
    expect(await mediaSources("/api/v1", false)).toEqual([
      "'self'",
      "https://*.t3.storageapi.dev",
    ]);
  });

  it("also plays audio from a local store in development", async () => {
    expect(await mediaSources("http://localhost:8080/v1", true)).toEqual([
      "'self'",
      "http://localhost:8080",
      "https://*.t3.storageapi.dev",
      "http://127.0.0.1:*",
      "http://localhost:*",
    ]);
  });
});
