import { describe, expect, it } from "vitest";

import {
  agency,
  type meetingSummary,
  webhookSubscriptionWithSecret,
} from "./api";

type AgencyOverrides<O extends Partial<ReturnType<typeof agency>>> = Parameters<
  typeof agency<O>
>[0];
type SummaryOverrides<O extends Partial<ReturnType<typeof meetingSummary>>> =
  Parameters<typeof meetingSummary<O>>[0];

const undefinedRequiredFieldIsRejected: {
  id: undefined;
} extends AgencyOverrides<{
  id: undefined;
}>
  ? false
  : true = true;
const requiredFieldValueIsAccepted: { id: string } extends AgencyOverrides<{
  id: string;
}>
  ? true
  : false = true;
const undefinedOptionalFieldIsAccepted: {
  sourceUrl: undefined;
} extends SummaryOverrides<{ sourceUrl: undefined }>
  ? true
  : false = true;

describe("fixtures", () => {
  it("type overrides so a required field cannot be set to undefined", () => {
    expect([
      undefinedRequiredFieldIsRejected,
      requiredFieldValueIsAccepted,
      undefinedOptionalFieldIsAccepted,
    ]).toEqual([true, true, true]);
  });

  it("apply overrides over the defaults", () => {
    expect(agency({ slug: "big-bear" })).toEqual({
      id: "6e37b2a6-08c1-4ac7-9374-a859aa9fb342",
      slug: "big-bear",
      name: "LA Metro",
      website: "https://www.metro.net",
    });
    expect(
      webhookSubscriptionWithSecret({ secret: "whsec_other" }),
    ).toMatchObject({
      agency: "la-metro",
      secret: "whsec_other",
    });
  });
});
