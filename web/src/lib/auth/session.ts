import "server-only";

import { cookies } from "next/headers";

import { sessionCookieName } from "./cookie";

export async function hasSessionCookie(): Promise<boolean> {
  return (await cookies()).has(sessionCookieName());
}
