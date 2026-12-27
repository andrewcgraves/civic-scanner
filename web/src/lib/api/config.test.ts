import { afterEach, describe, expect, it, vi } from "vitest";

async function loadBaseUrl(configured: string | undefined) {
  vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", configured);
  vi.resetModules();
  const { apiBaseUrl } = await import("./config");
  return apiBaseUrl;
}

describe("apiBaseUrl", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("defaults to the local API when unset", async () => {
    expect(await loadBaseUrl(undefined)).toBe("http://localhost:8080/v1");
  });

  it("defaults to the local API when blank", async () => {
    expect(await loadBaseUrl("   ")).toBe("http://localhost:8080/v1");
  });

  it("uses the configured URL, trimmed", async () => {
    expect(await loadBaseUrl(" https://api.example.com/v1 ")).toBe(
      "https://api.example.com/v1",
    );
  });
});

describe("visitorAddressSecret", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("is empty when unset", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", undefined);
    const { visitorAddressSecret } = await import("./config");
    expect(visitorAddressSecret()).toBe("");
  });

  it("is the configured secret, trimmed", async () => {
    vi.stubEnv("VISITOR_ADDRESS_SECRET", " secret ");
    const { visitorAddressSecret } = await import("./config");
    expect(visitorAddressSecret()).toBe("secret");
  });
});
