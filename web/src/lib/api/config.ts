const DEFAULT_API_BASE_URL = "http://localhost:8080/v1";

const configuredBaseUrl = process.env.NEXT_PUBLIC_API_BASE_URL?.trim();

export const apiBaseUrl =
  configuredBaseUrl === undefined || configuredBaseUrl === ""
    ? DEFAULT_API_BASE_URL
    : configuredBaseUrl;

export function visitorAddressSecret(): string {
  return process.env.VISITOR_ADDRESS_SECRET?.trim() ?? "";
}
