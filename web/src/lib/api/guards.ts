import type {
  Agency,
  Agenda,
  MeetingDetail,
  MeetingList,
  MeetingSummary,
  Recording,
  Transcript,
} from "./client";
import { unionMembers } from "./union";
import type { components } from "./v1";

type Fields = Record<string, unknown>;

function isObject(value: unknown): value is Fields {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isString(value: unknown): value is string {
  return typeof value === "string";
}

function isOptionalString(value: unknown): boolean {
  return value === undefined || value === null || isString(value);
}

function isNullableString(value: unknown): boolean {
  return value === null || isString(value);
}

export function isDateTime(value: unknown): value is string {
  return isString(value) && !Number.isNaN(Date.parse(value));
}

function isArrayOf<T>(
  value: unknown,
  check: (item: unknown) => item is T,
): value is T[] {
  return Array.isArray(value) && value.every(check);
}

export function isAgency(value: unknown): value is Agency {
  return (
    isObject(value) &&
    isString(value.id) &&
    isString(value.slug) &&
    value.slug !== "" &&
    isString(value.name) &&
    isString(value.website)
  );
}

export function isAgencyList(value: unknown): value is { agencies: Agency[] } {
  return isObject(value) && isArrayOf(value.agencies, isAgency);
}

function hasMeetingFields(value: Fields): boolean {
  return (
    isString(value.id) &&
    value.id !== "" &&
    isString(value.title) &&
    isDateTime(value.startsAt) &&
    isString(value.status) &&
    isOptionalString(value.sourceUrl)
  );
}

export function isMeetingSummary(value: unknown): value is MeetingSummary {
  return isObject(value) && hasMeetingFields(value);
}

export function isMeetingList(value: unknown): value is MeetingList {
  return (
    isObject(value) &&
    isArrayOf(value.meetings, isMeetingSummary) &&
    isNullableString(value.nextCursor)
  );
}

function isAgenda(value: unknown): value is Agenda {
  return (
    isObject(value) &&
    typeof value.version === "number" &&
    Number.isInteger(value.version) &&
    value.version >= 1 &&
    isString(value.documentUrl) &&
    isNullableString(value.summary) &&
    isNullableString(value.changeNote) &&
    isDateTime(value.foundAt)
  );
}

function isTranscript(value: unknown): value is Transcript {
  return (
    isObject(value) &&
    isNullableString(value.summary) &&
    isArrayOf(value.segments, isObject)
  );
}

function isRecording(value: unknown): value is Recording {
  return (
    isObject(value) &&
    isString(value.sourceUrl) &&
    (value.transcript === null || isTranscript(value.transcript)) &&
    (value.transcriptUnavailable === undefined ||
      isBoolean(value.transcriptUnavailable)) &&
    (value.audioPath === undefined || isString(value.audioPath))
  );
}

export function isMeetingDetail(value: unknown): value is MeetingDetail {
  return (
    isObject(value) &&
    hasMeetingFields(value) &&
    isAgency(value.agency) &&
    (value.agenda === null || isAgenda(value.agenda)) &&
    isArrayOf(value.recordings, isRecording)
  );
}

type Schemas = components["schemas"];

function isBoolean(value: unknown): value is boolean {
  return typeof value === "boolean";
}

function isCount(value: unknown): value is number {
  return typeof value === "number" && Number.isInteger(value) && value >= 0;
}

function isNullableDateTime(value: unknown): boolean {
  return value === null || isDateTime(value);
}

type Tolerant<T extends string> = T | "unknown";

type Wire<T, K extends keyof T> = Omit<T, K> & Record<K, string>;

function member<T extends string>(
  value: string,
  known: readonly T[],
): Tolerant<T> {
  return known.find((item) => item === value) ?? "unknown";
}

export function accept<T>(
  guard: (value: unknown) => value is T,
): (value: unknown) => T | undefined {
  return (value) => (guard(value) ? value : undefined);
}

type UserRole = Schemas["User"]["role"];

export type User = Omit<Schemas["User"], "role" | "plan"> & {
  role: Tolerant<UserRole>;
  plan: Tolerant<Schemas["User"]["plan"]>;
};

const USER_ROLES = unionMembers<UserRole>()(["user", "admin"]);

const USER_PLANS = unionMembers<Schemas["User"]["plan"]>()(["free", "paid"]);

function isUserWire(
  value: unknown,
): value is Wire<Schemas["User"], "role" | "plan"> {
  return (
    isObject(value) &&
    isString(value.id) &&
    isNullableString(value.email) &&
    isString(value.role) &&
    isString(value.plan) &&
    isBoolean(value.planGranted) &&
    isDateTime(value.createdAt)
  );
}

export function parseUser(value: unknown): User | undefined {
  if (!isUserWire(value)) {
    return undefined;
  }
  return {
    ...value,
    role: member(value.role, USER_ROLES),
    plan: member(value.plan, USER_PLANS),
  };
}

export function isBillingRedirect(
  value: unknown,
): value is Schemas["BillingRedirect"] {
  return isObject(value) && isString(value.url);
}

export type WebhookFormat = Schemas["WebhookFormat"];

type WebhookStatus = Schemas["WebhookSubscription"]["status"];

export type WebhookSubscription = Omit<
  Schemas["WebhookSubscription"],
  "format" | "status"
> & {
  format: Tolerant<WebhookFormat>;
  status: Tolerant<WebhookStatus>;
};

export const WEBHOOK_FORMATS = unionMembers<WebhookFormat>()([
  "standard",
  "discord",
  "slack",
  "custom",
]);

const WEBHOOK_STATUSES = unionMembers<WebhookStatus>()(["active", "paused"]);

function isWebhookSubscriptionWire(
  value: unknown,
): value is Wire<Schemas["WebhookSubscription"], "format" | "status"> {
  return (
    isObject(value) &&
    isString(value.id) &&
    value.id !== "" &&
    isString(value.agency) &&
    isString(value.url) &&
    isString(value.payloadVersion) &&
    isString(value.format) &&
    isNullableString(value.template) &&
    isString(value.status) &&
    (value.prompt === undefined || isString(value.prompt)) &&
    isNullableString(value.pausedReason) &&
    isNullableDateTime(value.pausedAt) &&
    isCount(value.consecutiveFailedEvents) &&
    isDateTime(value.createdAt) &&
    isDateTime(value.updatedAt) &&
    isDateTime(value.secretRotatedAt)
  );
}

export function parseWebhookSubscription(
  value: unknown,
): WebhookSubscription | undefined {
  if (!isWebhookSubscriptionWire(value)) {
    return undefined;
  }
  return {
    ...value,
    format: member(value.format, WEBHOOK_FORMATS),
    status: member(value.status, WEBHOOK_STATUSES),
  };
}

export function parseWebhookSubscriptionList(
  value: unknown,
): { subscriptions: WebhookSubscription[] } | undefined {
  if (!isObject(value) || !Array.isArray(value.subscriptions)) {
    return undefined;
  }
  const subscriptions = value.subscriptions.map(parseWebhookSubscription);
  return subscriptions.every((item) => item !== undefined)
    ? { subscriptions }
    : undefined;
}

function isDeliveryAttempt(
  value: unknown,
): value is Schemas["WebhookDeliveryAttempt"] {
  return (
    isObject(value) &&
    isCount(value.attempt) &&
    isDateTime(value.startedAt) &&
    isCount(value.durationMs) &&
    (value.statusCode === null || isCount(value.statusCode)) &&
    isNullableString(value.error) &&
    isBoolean(value.succeeded)
  );
}

function isWebhookDelivery(
  value: unknown,
): value is Schemas["WebhookDelivery"] {
  return (
    isObject(value) &&
    isString(value.eventId) &&
    isString(value.type) &&
    isObject(value.meeting) &&
    isString(value.meeting.id) &&
    isString(value.meeting.title) &&
    isDateTime(value.meeting.startsAt) &&
    isBoolean(value.test) &&
    isBoolean(value.succeeded) &&
    isDateTime(value.firstAttemptAt) &&
    isDateTime(value.lastAttemptAt) &&
    isArrayOf(value.attempts, isDeliveryAttempt)
  );
}

export function isWebhookDeliveryList(
  value: unknown,
): value is Schemas["WebhookDeliveryList"] {
  return (
    isObject(value) &&
    isArrayOf(value.deliveries, isWebhookDelivery) &&
    isNullableString(value.nextCursor)
  );
}

function isPendingAgencySubmission(
  value: unknown,
): value is Schemas["PendingAgencySubmission"] {
  return (
    isObject(value) &&
    isString(value.id) &&
    value.id !== "" &&
    isString(value.name) &&
    isString(value.website) &&
    isDateTime(value.submittedAt) &&
    isObject(value.submittedBy) &&
    isString(value.submittedBy.id) &&
    isNullableString(value.submittedBy.email)
  );
}

export function isPendingAgencySubmissionList(
  value: unknown,
): value is Schemas["PendingAgencySubmissionList"] {
  return (
    isObject(value) && isArrayOf(value.submissions, isPendingAgencySubmission)
  );
}
