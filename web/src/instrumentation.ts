import type { Instrumentation } from "next";

import { getAuthConfig } from "@/lib/auth/config";
import { errorDigest } from "@/lib/errors";

export function register(): void {
  getAuthConfig();
}

export const onRequestError: Instrumentation.onRequestError = (
  error,
  request,
  context,
) => {
  console.error(
    JSON.stringify({
      level: "error",
      msg: "request failed",
      digest: errorDigest(error),
      method: request.method,
      path: request.path.split("?")[0],
      route: context.routePath,
      route_type: context.routeType,
      router_kind: context.routerKind,
      render_source: context.renderSource,
    }),
  );
};
