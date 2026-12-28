import * as fc from "fast-check";
import { describe, expect, it } from "vitest";

import type { Agency, MeetingDetail } from "./client";
import { isAgency, isMeetingDetail } from "./guards";

const isoDate = fc
  .date({
    min: new Date("1990-01-01T00:00:00Z"),
    max: new Date("2100-01-01T00:00:00Z"),
    noInvalidDate: true,
  })
  .map((date) => date.toISOString());

const agency: fc.Arbitrary<Agency> = fc.record({
  id: fc.uuid(),
  slug: fc.stringMatching(/^[a-z0-9]+(?:-[a-z0-9]+)*$/),
  name: fc.string(),
  website: fc.webUrl(),
});

const meeting: fc.Arbitrary<MeetingDetail> = fc.record(
  {
    id: fc.uuid(),
    agency,
    title: fc.string(),
    startsAt: isoDate,
    status: fc.constantFrom("scheduled", "held", "cancelled"),
    sourceUrl: fc.webUrl(),
    agenda: fc.option(
      fc.record({
        version: fc.integer({ min: 1, max: 1000 }),
        documentUrl: fc.webUrl(),
        summary: fc.option(fc.string()),
        changeNote: fc.option(fc.string()),
        foundAt: isoDate,
      }),
    ),
    recordings: fc.array(
      fc.record(
        {
          sourceUrl: fc.webUrl(),
          audioPath: fc.webPath(),
          transcript: fc.option(
            fc.record({
              summary: fc.option(fc.string()),
              segments: fc.array(
                fc.record({
                  startMs: fc.nat(),
                  endMs: fc.nat(),
                  text: fc.string(),
                }),
                { maxLength: 3 },
              ),
            }),
          ),
          transcriptUnavailable: fc.boolean(),
        },
        { requiredKeys: ["sourceUrl", "transcript"] },
      ),
      { maxLength: 3 },
    ),
  },
  {
    requiredKeys: [
      "id",
      "agency",
      "title",
      "startsAt",
      "status",
      "agenda",
      "recordings",
    ],
  },
);

function without<T extends object>(value: T, key: keyof T): unknown {
  return Object.fromEntries(
    Object.entries(value).filter(([name]) => name !== key),
  );
}

const AGENCY_FIELDS = ["id", "slug", "name", "website"] as const;
const MEETING_FIELDS = [
  "id",
  "agency",
  "title",
  "startsAt",
  "status",
  "agenda",
  "recordings",
] as const;

describe("API response guards", () => {
  it("accept every agency the contract allows and none missing a required field", async () => {
    await fc.assert(
      fc.property(agency, fc.constantFrom(...AGENCY_FIELDS), (value, field) => {
        expect(isAgency(value)).toBe(true);
        expect(isAgency(without(value, field))).toBe(false);
      }),
    );
  });

  it("accept every meeting the contract allows and none missing a required field", async () => {
    await fc.assert(
      fc.property(
        meeting,
        fc.constantFrom(...MEETING_FIELDS),
        (value, field) => {
          expect(isMeetingDetail(value)).toBe(true);
          expect(isMeetingDetail(without(value, field))).toBe(false);
        },
      ),
    );
  });
});
