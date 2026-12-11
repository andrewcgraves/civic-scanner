import "server-only";

import { workosCookieName } from "./config";

const DEFAULT_SESSION_COOKIE = "wos-session";

export const SESSION_STATE_HEADER = "x-civic-session-state";

export type ProxySessionState = "refreshed" | "unverified";

export function sessionCookieName(): string {
  const configured = workosCookieName();
  return configured === "" ? DEFAULT_SESSION_COOKIE : configured;
}
