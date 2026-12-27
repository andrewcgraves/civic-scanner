import "server-only";

import { notFound } from "next/navigation";
import { connection } from "next/server";
import { cache } from "react";

import { isSlug, isUuid } from "@/lib/ids";

import { api } from "./client";
import type { Agency, MeetingDetail, MeetingList } from "./client";
import {
  isAgency,
  isAgencyList,
  isMeetingDetail,
  isMeetingList,
} from "./guards";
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

async function settle<T>(
  label: string,
  isValid: (data: unknown) => data is T,
  call: (init: RequestInitOptions) => Promise<ApiResult<unknown>>,
  freshness: Freshness,
  deadline?: AbortSignal,
): Promise<Loaded<T>> {
  if (freshness === UNCACHED) {
    await connection();
  }
  let result: ApiResult<unknown>;
  try {
    result = await call({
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
    notFound();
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
      (init) => api.GET("/agencies", { ...init }),
      PUBLIC_LIST,
    ),
    (data) => data.agencies,
  ),
);

export const loadAgency = cache(
  async (slug: string): Promise<Loaded<Agency>> => {
    requireSlug(slug);
    return settle(
      "GET /agencies/{slug}",
      isAgency,
      (init) =>
        api.GET("/agencies/{slug}", { ...init, params: { path: { slug } } }),
      PUBLIC_LIST,
    );
  },
);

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
      (init) =>
        api.GET("/agencies/{slug}/meetings", {
          ...init,
          params: {
            path: { slug },
            query: {
              ...(cursor === undefined ? {} : { cursor }),
              ...(limit === undefined ? {} : { limit }),
            },
          },
        }),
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
    return settle(
      "GET /meetings/{id}",
      isMeetingDetail,
      (init) =>
        api.GET("/meetings/{id}", { ...init, params: { path: { id } } }),
      UNCACHED,
    );
  },
);
