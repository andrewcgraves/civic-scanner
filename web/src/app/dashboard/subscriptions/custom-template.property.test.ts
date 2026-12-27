import * as fc from "fast-check";
import { describe, expect, it } from "vitest";

import {
  TEMPLATE_CODES,
  indexOfByte,
  locate,
  prettyBody,
  problemText,
  templateBytes,
  templateProblem,
} from "./custom-template";

function splitsPair(text: string, index: number): boolean {
  const high = text.charCodeAt(index - 1);
  const low = text.charCodeAt(index);
  return high >= 0xd800 && high <= 0xdbff && low >= 0xdc00 && low <= 0xdfff;
}

const template = fc.string({ unit: "binary", maxLength: 200 });

const apiMessage = fc.oneof(
  fc.string(),
  fc
    .tuple(fc.string(), fc.nat({ max: 1000 }))
    .map(
      ([text, byte]) =>
        `the template is not valid JSON: ${text} at byte ${String(byte)}`,
    ),
  fc
    .tuple(fc.string(), fc.nat({ max: 1000 }))
    .map(([text, byte]) => `${text}, at byte ${String(byte)}`),
  fc
    .tuple(fc.string(), fc.string())
    .map(([name, where]) => `unknown placeholder {{${name}}} in ${where}; x`),
);

describe("custom template problems", () => {
  it("never throw and point inside the template", async () => {
    await fc.assert(
      fc.property(
        fc.constantFrom(...TEMPLATE_CODES),
        apiMessage,
        template,
        (code, message, text) => {
          const problem = templateProblem(code, message, text);
          expect(problem?.message).toBeTruthy();
          if (problem?.index !== undefined) {
            expect(problem.index).toBeGreaterThanOrEqual(0);
            expect(problem.index).toBeLessThanOrEqual(text.length);
            const { line, column } = locate(text, problem.index);
            expect(line).toBeGreaterThanOrEqual(1);
            expect(line).toBeLessThanOrEqual(text.split("\n").length);
            expect(column).toBeGreaterThanOrEqual(1);
          }
          expect(problemText(problem ?? { message: "x" }, text)).toBeTruthy();
        },
      ),
    );
  });

  it("map an API byte offset to the first character boundary at or past it", async () => {
    await fc.assert(
      fc.property(template, fc.nat({ max: 1000 }), (text, byte) => {
        const index = indexOfByte(text, byte);
        const total = templateBytes(text);
        expect(index).toBeGreaterThanOrEqual(0);
        expect(index).toBeLessThanOrEqual(text.length);
        const before = Array.from(text.slice(0, index));
        expect(templateBytes(before.join(""))).toBeGreaterThanOrEqual(
          Math.min(byte, total),
        );
        if (before.length > 0) {
          expect(templateBytes(before.slice(0, -1).join(""))).toBeLessThan(
            byte,
          );
        }
        expect(splitsPair(text, index)).toBe(false);
      }),
    );
  });
});

describe("prettyBody", () => {
  it("lays out any JSON body without changing what it means", async () => {
    await fc.assert(
      fc.property(fc.jsonValue(), (value) => {
        const body = JSON.stringify(value);
        expect(JSON.parse(prettyBody(body))).toEqual(JSON.parse(body));
      }),
    );
  });
});
