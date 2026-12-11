import type {
  Agency,
  Agenda,
  MeetingDetail,
  MeetingList,
  MeetingSummary,
  Recording,
  Transcript,
} from "./client";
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
    (value.transcript === null || isTranscript(value.transcript))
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

function isOneOf<T extends string>(
  value: unknown,
  allowed: readonly T[],
): value is T {
  return isString(value) && (allowed as readonly string[]).includes(value);
}

export function isUser(value: unknown): value is Schemas["User"] {
  return (
    isObject(value) &&
    isString(value.id) &&
    isNullableString(value.email) &&
    isOneOf(value.role, ["user", "admin"]) &&
    isOneOf(value.plan, ["free", "paid"]) &&
    isBoolean(value.planGranted) &&
    isDateTime(value.createdAt)
  );
}

export function isBillingRedirect(
  value: unknown,
): value is Schemas["BillingRedirect"] {
  return isObject(value) && isString(value.url);
}

export function isWebhookSubscription(
  value: unknown,
): value is Schemas["WebhookSubscription"] {
  return (
    isObject(value) &&
    isString(value.id) &&
    value.id !== "" &&
    isString(value.agency) &&
    isString(value.url) &&
    isString(value.payloadVersion) &&
    isOneOf(value.format, ["standard", "discord", "slack", "custom"]) &&
    isNullableString(value.template) &&
    isOneOf(value.status, ["active", "paused"]) &&
    (value.prompt === undefined || isString(value.prompt)) &&
    isNullableString(value.pausedReason) &&
    isNullableDateTime(value.pausedAt) &&
    isCount(value.consecutiveFailedEvents) &&
    isDateTime(value.createdAt) &&
    isDateTime(value.updatedAt) &&
    isDateTime(value.secretRotatedAt)
  );
}

export function isWebhookSubscriptionList(
  value: unknown,
): value is Schemas["WebhookSubscriptionList"] {
  return (
    isObject(value) && isArrayOf(value.subscriptions, isWebhookSubscription)
  );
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
