import * as fc from "fast-check";
import { describe, expect, it } from "vitest";

import { type SessionState, parseSessionState } from "./session-state";

const sessionState: fc.Arbitrary<SessionState> = fc.oneof(
  fc.constant({ signedIn: false as const }),
  fc.record({
    signedIn: fc.constant(true as const),
    email: fc.option(fc.emailAddress()),
    role: fc.constantFrom("user", "admin", null),
    plan: fc.constantFrom("free", "paid", "granted", null),
  }),
);

describe("parseSessionState", () => {
  it("reads back every state it can be given as JSON", async () => {
    await fc.assert(
      fc.property(sessionState, (state) => {
        expect(parseSessionState(JSON.parse(JSON.stringify(state)))).toEqual(
          state,
        );
      }),
    );
  });

  it("is signed in, signed out or null as signedIn says, with every field in range", async () => {
    const either = <T>(...valid: T[]) =>
      fc.oneof(fc.constantFrom(...valid), fc.jsonValue());
    const input = fc.oneof(
      fc.jsonValue(),
      fc.record(
        {
          signedIn: either(true, false),
          email: either("a@example.org", null),
          role: either("user", "admin"),
          plan: either("free", "paid", "granted"),
        },
        { requiredKeys: [] },
      ),
    );
    await fc.assert(
      fc.property(input, (value) => {
        const signedIn =
          typeof value === "object" && value !== null && "signedIn" in value
            ? value.signedIn
            : undefined;
        const state = parseSessionState(value);
        if (signedIn === false) {
          expect(state).toEqual({ signedIn: false });
        } else if (signedIn !== true) {
          expect(state).toBeNull();
        } else {
          expect(state?.signedIn).toBe(true);
          if (state?.signedIn) {
            expect(typeof state.email).toBe(
              state.email === null ? "object" : "string",
            );
            expect([null, "user", "admin"]).toContain(state.role);
            expect([null, "free", "paid", "granted"]).toContain(state.plan);
          }
        }
      }),
    );
  });
});
