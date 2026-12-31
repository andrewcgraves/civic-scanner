import "server-only";

import type { Client } from "openapi-fetch";
import { notFound } from "next/navigation";
import { connection } from "next/server";
import { cache } from "react";

import { readApiAsUser } from "@/lib/auth/api";
import { signedInUserId } from "@/lib/auth/session";
import { isSlug, isUuid } from "@/lib/ids";

import { api } from "./client";
import type { Agency, MeetingDetail, MeetingList } from "./client";
import {
  accept,
  isAgency,
  isAgencyList,
  isMeetingDetail,
  isMeetingList,
} from "./guards";
import type { paths } from "./v1";
import { requestVisitorHeaders } from "./visitor";

export type Loaded<T> = { ok: true; data: T } | { ok: false };

export const REQUEST_TIMEOUT_MS = 10_000;

export const PUBLIC_LIST_REVALIDATE_SECONDS = 300;

type Freshness = { cache: "no-store" } | { next: { revalidate: number } };

const UNCACHED: Freshness = { cache: "no-store" };

const PUBLIC_LIST: Freshness = {
  next: { revalidate: PUBLIC_LIST_REVALIDATE_SECONDS },
};

type RequestInitOptions = Freshness & {
  signal: AbortSignal;
  headers: Record<string, string>;
};

type Call = (
  client: Client<paths>,
  init: Partial<RequestInitOptions>,
) => Promise<ApiResult<unknown>>;

type Outcome<T> = Loaded<T> | "missing";

interface ApiResult<T> {
  data?: T;
  response: Response;
}

function requestSignal(deadline?: AbortSignal): AbortSignal {
  const timeout = AbortSignal.timeout(REQUEST_TIMEOUT_MS);
  return deadline === undefined
    ? timeout
    : AbortSignal.any([timeout, deadline]);
}

async function request<T>(
  label: string,
  isValid: (data: unknown) => data is T,
  call: Call,
  freshness: Freshness,
  deadline?: AbortSignal,
): Promise<Outcome<T>> {
  if (freshness === UNCACHED) {
    await connection();
  }
  let result: ApiResult<unknown>;
  try {
    result = await call(api, {
      ...freshness,
      signal: requestSignal(deadline),
      headers: freshness === UNCACHED ? await requestVisitorHeaders() : {},
    });
  } catch (error) {
    console.error(`API request failed: ${label}`, error);
    return { ok: false };
  }
  const { data, response } = result;
  if (response.status === 404 || response.status === 400) {
    return "missing";
  }
  if (!response.ok || data === undefined) {
    console.error(`API request failed: ${label}`, response.status);
    return { ok: false };
  }
  if (!isValid(data)) {
    console.error(`API request failed: ${label}`, "unexpected response shape");
    return { ok: false };
  }
  return { ok: true, data };
}

async function settle<T>(
  ...args: Parameters<typeof request<T>>
): Promise<Loaded<T>> {
  const outcome = await request(...args);
  return outcome === "missing" ? notFound() : outcome;
}

async function settleForVisitor<T>(
  label: string,
  isValid: (data: unknown) => data is T,
  call: Call,
  freshness: Freshness,
  deadline?: AbortSignal,
): Promise<Loaded<T>> {
  const outcome = await request(label, isValid, call, freshness, deadline);
  if (outcome !== "missing") {
    return outcome;
  }
  if ((await signedInUserId()) === undefined) {
    notFound();
  }
  const own = await readApiAsUser(
    (client) => call(client, {}),
    accept(isValid),
  );
  return own.status === "ok" ? { ok: true, data: own.data } : notFound();
}

function mapLoaded<T, U>(loaded: Loaded<T>, pick: (data: T) => U): Loaded<U> {
  return loaded.ok ? { ok: true, data: pick(loaded.data) } : loaded;
}

function requireSlug(slug: string): void {
  if (!isSlug(slug)) {
    notFound();
  }
}

export const loadAgencies = cache(async (): Promise<Loaded<Agency[]>> =>
  mapLoaded(
    await settle(
      "GET /agencies",
      isAgencyList,
      (client, init) => client.GET("/agencies", { ...init }),
      PUBLIC_LIST,
    ),
    (data) => data.agencies,
  ),
);

export const loadAgency = cache(
  async (slug: string): Promise<Loaded<Agency>> => {
    requireSlug(slug);
    return settleForVisitor(
      "GET /agencies/{slug}",
      isAgency,
      (client, init) =>
        client.GET("/agencies/{slug}", {
          ...init,
          params: { path: { slug } },
        }),
      PUBLIC_LIST,
    );
  },
);

function getMeetings(slug: string, cursor?: string, limit?: number): Call {
  return (client, init) =>
    client.GET("/agencies/{slug}/meetings", {
      ...init,
      params: {
        path: { slug },
        query: {
          ...(cursor === undefined ? {} : { cursor }),
          ...(limit === undefined ? {} : { limit }),
        },
      },
    });
}

export const loadAgencyMeetings = cache(
  async (
    slug: string,
    cursor?: string,
    limit?: number,
    deadline?: AbortSignal,
  ): Promise<Loaded<MeetingList>> => {
    requireSlug(slug);
    return settle(
      "GET /agencies/{slug}/meetings",
      isMeetingList,
      getMeetings(slug, cursor, limit),
      PUBLIC_LIST,
      deadline,
    );
  },
);

export const loadAgencyMeetingsForVisitor = cache(
  async (
    slug: string,
    cursor?: string,
    deadline?: AbortSignal,
  ): Promise<Loaded<MeetingList>> => {
    requireSlug(slug);
    return settleForVisitor(
      "GET /agencies/{slug}/meetings",
      isMeetingList,
      getMeetings(slug, cursor),
      PUBLIC_LIST,
      deadline,
    );
  },
);

export const loadMeeting = cache(
  async (id: string): Promise<Loaded<MeetingDetail>> => {
    if (!isUuid(id)) {
      notFound();
    }
    return settleForVisitor(
      "GET /meetings/{id}",
      isMeetingDetail,
      (client, init) =>
        client.GET("/meetings/{id}", { ...init, params: { path: { id } } }),
      UNCACHED,
    );
  },
);
