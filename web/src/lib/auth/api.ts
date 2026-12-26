import "server-only";

import {
  TokenRefreshError,
  refreshSession,
  withAuth,
} from "@workos-inc/authkit-nextjs";
import { cookies, headers } from "next/headers";
import createClient, { type Client } from "openapi-fetch";

import { apiBaseUrl } from "@/lib/api/config";
import { requestVisitorHeaders } from "@/lib/api/visitor";
import type { paths } from "@/lib/api/v1";

import { workosCookieDomain } from "./config";
import { SESSION_STATE_HEADER, sessionCookieName } from "./cookie";

export type UserApiClient = Client<paths>;

export type UserApiResult<T> =
  | { status: "ok"; data: T }
  | { status: "signed-out" }
  | { status: "unavailable" }
  | { status: "not-found" }
  | { status: "forbidden" }
  | { status: "payment-required" }
  | { status: "conflict"; error: unknown }
  | { status: "rejected"; httpStatus: number; error: unknown }
  | { status: "failed" };

export type UserApiCall<T> = (
  client: UserApiClient,
) => Promise<{ data?: T; error?: unknown; response: Response }>;

export type ResponseParser<T> = (data: unknown) => T | undefined;

const REJECTED_STATUSES = new Set([400, 413, 415, 422, 429]);

const API_TIMEOUT_MS = 10_000;

const apiBase = new URL(apiBaseUrl);
const apiPathPrefix = apiBase.pathname.endsWith("/")
  ? apiBase.pathname
  : `${apiBase.pathname}/`;

export function isApiUrl(url: string): boolean {
  const target = new URL(url);
  return (
    target.origin === apiBase.origin &&
    target.username === "" &&
    target.password === "" &&
    `${target.pathname}/`.startsWith(apiPathPrefix)
  );
}

export function userApiClient(accessToken: string): UserApiClient {
  return createClient<paths>({
    baseUrl: apiBaseUrl,
    fetch: async (request) => {
      if (!isApiUrl(request.url)) {
        throw new Error("The access token is only sent to the API base URL");
      }
      const headers = new Headers(request.headers);
      for (const [name, value] of Object.entries(
        await requestVisitorHeaders(),
      )) {
        headers.set(name, value);
      }
      headers.set("authorization", `Bearer ${accessToken}`);
      return fetch(request, {
        headers,
        redirect: "manual",
        cache: "no-store",
        signal: AbortSignal.timeout(API_TIMEOUT_MS),
      });
    },
  });
}

type Attempt<T> = UserApiResult<T> | { status: "unauthorized" };

async function attempt<T>(
  call: UserApiCall<unknown>,
  accessToken: string,
  parse: ResponseParser<T>,
): Promise<Attempt<T>> {
  let result: { data?: unknown; error?: unknown; response: Response };
  try {
    result = await call(userApiClient(accessToken));
  } catch (error) {
    console.warn(
      `API call as the user failed: ${error instanceof Error ? error.name : "unknown error"}`,
    );
    return { status: "failed" };
  }
  const { status } = result.response;
  if (status === 401) {
    return { status: "unauthorized" };
  }
  if (status === 503) {
    return { status: "unavailable" };
  }
  if (status === 404) {
    return { status: "not-found" };
  }
  if (status === 403) {
    return { status: "forbidden" };
  }
  if (status === 402) {
    return { status: "payment-required" };
  }
  if (status === 409) {
    return { status: "conflict", error: result.error };
  }
  if (REJECTED_STATUSES.has(status)) {
    return { status: "rejected", httpStatus: status, error: result.error };
  }
  if (status >= 200 && status < 300 && result.data !== undefined) {
    const data = parse(result.data);
    if (data === undefined) {
      console.warn(
        `API call as the user returned an unexpected response shape (status ${status})`,
      );
      return { status: "failed" };
    }
    return { status: "ok", data };
  }
  console.warn(`API call as the user failed with status ${status}`);
  return { status: "failed" };
}

async function forgetSession(): Promise<void> {
  const domain = workosCookieDomain();
  (await cookies()).delete({
    name: sessionCookieName(),
    path: "/",
    ...(domain === "" ? {} : { domain }),
  });
}

async function refreshedAccessToken(): Promise<
  | { status: "ok"; accessToken: string }
  | { status: "signed-out" }
  | { status: "unavailable" }
> {
  try {
    const { accessToken } = await refreshSession();
    return accessToken === undefined
      ? { status: "signed-out" }
      : { status: "ok", accessToken };
  } catch (error) {
    if (error instanceof TokenRefreshError && error.isTransient) {
      return { status: "unavailable" };
    }
    return { status: "signed-out" };
  }
}

function keep(data: unknown): unknown {
  return data;
}

export async function callApiAsUser<T>(
  call: UserApiCall<T>,
): Promise<UserApiResult<T>>;
export async function callApiAsUser<T>(
  call: UserApiCall<unknown>,
  parse: ResponseParser<T>,
): Promise<UserApiResult<T>>;
export async function callApiAsUser(
  call: UserApiCall<unknown>,
  parse: ResponseParser<unknown> = keep,
): Promise<UserApiResult<unknown>> {
  const { accessToken } = await withAuth();
  if (accessToken === undefined) {
    return { status: "signed-out" };
  }

  const first = await attempt(call, accessToken, parse);
  if (first.status !== "unauthorized") {
    return first;
  }
  if ((await headers()).get(SESSION_STATE_HEADER) === "refreshed") {
    return { status: "signed-out" };
  }

  const refreshed = await refreshedAccessToken();
  if (refreshed.status === "unavailable") {
    return refreshed;
  }
  if (refreshed.status === "signed-out") {
    await forgetSession();
    return refreshed;
  }

  const second = await attempt(call, refreshed.accessToken, parse);
  if (second.status === "unauthorized") {
    await forgetSession();
    return { status: "signed-out" };
  }
  return second;
}

export async function readApiAsUser<T>(
  call: UserApiCall<unknown>,
  parse: ResponseParser<T>,
): Promise<UserApiResult<T>> {
  const { accessToken } = await withAuth();
  if (accessToken === undefined) {
    return (await headers()).get(SESSION_STATE_HEADER) === "unverified"
      ? { status: "unavailable" }
      : { status: "signed-out" };
  }
  const result = await attempt(call, accessToken, parse);
  return result.status === "unauthorized" ? { status: "signed-out" } : result;
}
