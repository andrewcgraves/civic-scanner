import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ getAuthConfig: vi.fn() }));

vi.mock("@/lib/auth/config", () => ({ getAuthConfig: mocks.getAuthConfig }));

import { onRequestError, register } from "./instrumentation";

describe("register", () => {
  it("checks the WorkOS configuration at startup", () => {
    register();

    expect(mocks.getAuthConfig).toHaveBeenCalledTimes(1);
  });
});

describe("onRequestError", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("logs one structured line without the query, headers or cookies", async () => {
    const logged = vi
      .spyOn(console, "error")
      .mockImplementation(() => undefined);
    const error = Object.assign(new Error("secret detail"), {
      digest: "2735301254",
    });

    await onRequestError(
      error,
      {
        path: "/auth/callback?code=secret-code",
        method: "GET",
        headers: {
          cookie: "wos-session=secret-cookie",
          authorization: "Bearer secret",
        },
      },
      {
        routerKind: "App Router",
        routePath: "/auth/callback",
        routeType: "route",
        revalidateReason: undefined,
      },
    );

    expect(logged).toHaveBeenCalledOnce();
    const [line] = logged.mock.calls[0] as [string];
    expect(JSON.parse(line)).toEqual({
      level: "error",
      msg: "request failed",
      digest: "2735301254",
      method: "GET",
      path: "/auth/callback",
      route: "/auth/callback",
      route_type: "route",
      router_kind: "App Router",
    });
    expect(line).not.toContain("secret");
  });
});
