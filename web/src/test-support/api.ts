import createClient from "openapi-fetch";

import type { components, paths } from "@/lib/api/v1";
import type { UserApiClient } from "@/lib/auth/api";

type Schemas = components["schemas"];

const AT = "2026-11-03T18:00:00Z";

type RequiredKey<T> = {
  [K in keyof T]-?: Record<never, never> extends Pick<T, K> ? never : K;
}[keyof T];

export type Overrides<T, O extends Partial<T>> = O & {
  [K in keyof O]: K extends RequiredKey<T> ? Exclude<O[K], undefined> : O[K];
};

const fixture =
  <T>(defaults: () => T) =>
  <O extends Partial<T> = Record<never, never>>(
    overrides?: Overrides<T, O>,
  ): T => ({
    ...defaults(),
    ...overrides,
  });

export const agency = fixture<Schemas["Agency"]>(() => ({
  id: "6e37b2a6-08c1-4ac7-9374-a859aa9fb342",
  slug: "la-metro",
  name: "LA Metro",
  website: "https://www.metro.net",
}));

export const meetingDetail = fixture<Schemas["MeetingDetail"]>(() => ({
  id: "ad3d45f8-3ca9-4831-af75-0cd359f2f44a",
  agency: agency(),
  title: "Regular Board Meeting",
  startsAt: "2027-01-20T17:00:00Z",
  status: "scheduled",
  agenda: null,
  recordings: [],
}));

export const meetingSummary = fixture<Schemas["MeetingSummary"]>(() => ({
  id: "ad3d45f8-3ca9-4831-af75-0cd359f2f44a",
  title: "Regular Board Meeting",
  startsAt: "2027-01-20T17:00:00Z",
  status: "scheduled",
}));

export const meetingList = fixture<Schemas["MeetingList"]>(() => ({
  meetings: [],
  nextCursor: null,
}));

export const agencySubmission = fixture<Schemas["AgencySubmission"]>(() => ({
  id: "0b6f3c1e-2c8e-4a51-9d0e-6a7d1b2c3d4e",
  name: "Big Bear Transit",
  website: "https://bigbeartransit.org",
  status: "pending",
  submittedAt: "2026-11-19T00:00:00Z",
}));

export const pendingAgencySubmission = fixture<
  Schemas["PendingAgencySubmission"]
>(() => ({
  id: "8b0e6c43-3f3b-4f39-9a31-2a1f7c1a9e10",
  name: "Big Bear Transit",
  website: "https://bigbear.example.org",
  submittedAt: "2026-11-19T00:00:00Z",
  submittedBy: {
    id: "5d1c8f0a-7b2e-4c3d-8e9f-0a1b2c3d4e5f",
    email: "rider@example.org",
  },
}));

export const reviewedAgencySubmission = fixture<
  Schemas["ReviewedAgencySubmission"]
>(() => ({
  id: "8b0e6c43-3f3b-4f39-9a31-2a1f7c1a9e10",
  slug: "big-bear",
  name: "Big Bear Transit",
  website: "https://bigbear.example.org",
  status: "live",
}));

export const webhookSubscription = fixture<Schemas["WebhookSubscription"]>(
  () => ({
    id: "8b0e6c43-3f3b-4f39-9a31-2a1f7c1a9e10",
    agency: "la-metro",
    url: "https://hooks.example.org/civic",
    payloadVersion: "v1",
    format: "standard",
    template: null,
    status: "active",
    pausedReason: null,
    pausedAt: null,
    consecutiveFailedEvents: 0,
    createdAt: AT,
    updatedAt: AT,
    secretRotatedAt: AT,
  }),
);

export const webhookSubscriptionWithSecret = fixture<
  Schemas["WebhookSubscriptionWithSecret"]
>(() => ({
  ...webhookSubscription(),
  secret: "whsec_c2VjcmV0",
}));

export const webhookDeliveryAttempt = fixture<
  Schemas["WebhookDeliveryAttempt"]
>(() => ({
  attempt: 1,
  startedAt: "2026-11-17T17:38:00Z",
  durationMs: 182,
  statusCode: 200,
  error: null,
  succeeded: true,
}));

export const webhookDelivery = fixture<Schemas["WebhookDelivery"]>(() => ({
  eventId: "11111111-0000-4000-8000-000000000001",
  type: "agenda_published",
  meeting: {
    id: "22222222-0000-4000-8000-000000000001",
    title: "Board of Directors",
    startsAt: "2026-12-03T18:00:00Z",
  },
  test: false,
  succeeded: true,
  firstAttemptAt: "2026-11-17T17:38:00Z",
  lastAttemptAt: "2026-11-17T17:38:00Z",
  attempts: [webhookDeliveryAttempt()],
}));

export const webhookDeliveryList = fixture<Schemas["WebhookDeliveryList"]>(
  () => ({
    deliveries: [],
    nextCursor: null,
  }),
);

export const FAKE_API_BASE_URL = "http://api.test/v1";

export interface ApiRequest {
  method: string;
  path: string;
  body?: unknown;
}

export function fakeUserApiClient(
  requests: ApiRequest[],
  respond: () => Response = () => new Response(null, { status: 204 }),
): UserApiClient {
  const prefix = new URL(FAKE_API_BASE_URL).pathname;
  return createClient<paths>({
    baseUrl: FAKE_API_BASE_URL,
    fetch: async (request) => {
      const url = new URL(request.url);
      const text = await request.text();
      requests.push({
        method: request.method,
        path: url.pathname.slice(prefix.length) + url.search,
        ...(text === "" ? {} : { body: JSON.parse(text) as unknown }),
      });
      return respond();
    },
  });
}
