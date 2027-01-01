import createClient from "openapi-fetch";

import { apiBaseUrl } from "./config";
import type { components, paths } from "./v1";

export const api = createClient<paths>({
  baseUrl: apiBaseUrl,
  fetch: (request) => globalThis.fetch(request),
});

export type Agency = components["schemas"]["Agency"];
export type MeetingStatus = components["schemas"]["MeetingStatus"];
export type MeetingSummary = components["schemas"]["MeetingSummary"];
export type MeetingList = components["schemas"]["MeetingList"];
export type MeetingDetail = components["schemas"]["MeetingDetail"];
export type Agenda = components["schemas"]["Agenda"];
export type Recording = components["schemas"]["Recording"];
export type Transcript = components["schemas"]["Transcript"];
export type TranscriptSegment = components["schemas"]["TranscriptSegment"];
