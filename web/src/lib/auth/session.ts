import "server-only";

import { unsealData } from "iron-session";
import { cookies } from "next/headers";

import { getAuthConfig, workosCookiePassword } from "./config";
import { sessionCookieName } from "./cookie";

interface SealedSession {
  user?: { id?: unknown } | null;
}

export async function hasSessionCookie(): Promise<boolean> {
  return (await cookies()).has(sessionCookieName());
}

async function unsealSession(sealed: string): Promise<SealedSession> {
  try {
    return await unsealData<SealedSession>(sealed, {
      password: workosCookiePassword(),
    });
  } catch {
    return {};
  }
}

export async function signedInUserId(): Promise<string | undefined> {
  if (getAuthConfig().kind !== "on") {
    return undefined;
  }
  const cookie = (await cookies()).get(sessionCookieName());
  if (cookie === undefined) {
    return undefined;
  }
  const id = (await unsealSession(cookie.value)).user?.id;
  return typeof id === "string" && id !== "" ? id : undefined;
}
