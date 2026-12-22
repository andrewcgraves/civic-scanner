import "server-only";

import { headers } from "next/headers";

import { visitorAddressSecret } from "./config";

export const VISITOR_ADDRESS_HEADER = "x-visitor-address";
export const VISITOR_SECRET_HEADER = "x-visitor-secret";

const CLIENT_ADDRESS_HEADER = "x-real-ip";

export function visitorHeaders(
  incoming: Headers,
  secret: string,
): Record<string, string> {
  const address = incoming.get(CLIENT_ADDRESS_HEADER)?.trim() ?? "";
  if (secret === "" || address === "") {
    return {};
  }
  return {
    [VISITOR_ADDRESS_HEADER]: address,
    [VISITOR_SECRET_HEADER]: secret,
  };
}

export async function requestVisitorHeaders(): Promise<Record<string, string>> {
  const secret = visitorAddressSecret();
  if (secret === "") {
    return {};
  }
  try {
    return visitorHeaders(await headers(), secret);
  } catch {
    return {};
  }
}
