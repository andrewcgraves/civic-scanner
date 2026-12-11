import { withAuth } from "@workos-inc/authkit-nextjs";
import { headers } from "next/headers";

import { callApiAsUser } from "@/lib/auth/api";
import { parseUser, type User } from "@/lib/api/guards";
import { SESSION_STATE_HEADER } from "@/lib/auth/cookie";
import { isSignInEnabled, notFound } from "@/lib/auth/server";
import { hasSessionCookie } from "@/lib/auth/session";
import type {
  SessionState,
  UserPlan,
  UserRole,
} from "@/lib/auth/session-state";

export const dynamic = "force-dynamic";

function sessionResponse(state: SessionState): Response {
  return Response.json(state, {
    headers: { "cache-control": "private, no-store", vary: "Cookie" },
  });
}

function sessionPlan(user: User): UserPlan | null {
  if (user.planGranted) {
    return "granted";
  }
  return user.plan === "unknown" ? null : user.plan;
}

function sessionRole(user: User): UserRole | null {
  return user.role === "unknown" ? null : user.role;
}

export async function GET(): Promise<Response> {
  if (!(await isSignInEnabled())) {
    return notFound();
  }
  if (!(await hasSessionCookie())) {
    return sessionResponse({ signedIn: false });
  }
  const { user } = await withAuth();
  if (user === null) {
    const unverified =
      (await headers()).get(SESSION_STATE_HEADER) === "unverified";
    return sessionResponse(
      unverified
        ? { signedIn: true, email: null, role: null, plan: null }
        : { signedIn: false },
    );
  }

  const me = await callApiAsUser((api) => api.GET("/me"), parseUser);
  if (me.status === "signed-out") {
    return sessionResponse({ signedIn: false });
  }
  return sessionResponse({
    signedIn: true,
    email: me.status === "ok" ? me.data.email : null,
    role: me.status === "ok" ? sessionRole(me.data) : null,
    plan: me.status === "ok" ? sessionPlan(me.data) : null,
  });
}
