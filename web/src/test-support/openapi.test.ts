import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { readApiSpec } from "./openapi";

describe("readApiSpec", () => {
  it("finds the contract from a folder nested below the web app", () => {
    const nested = join(process.cwd(), ".stryker-tmp", "sandbox-1");

    expect(readApiSpec(nested)).toBe(readApiSpec());
    expect(readApiSpec(nested)).toMatch(/^openapi: /m);
  });

  it("fails when no folder above holds the contract", () => {
    expect(() => readApiSpec("/")).toThrow("No openapi/v1.yaml in /");
  });
});
