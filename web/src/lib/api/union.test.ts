import { resolve } from "node:path";

import ts from "typescript";
import { describe, expect, it } from "vitest";

import { unionMembers } from "./union";

const FIXTURE = resolve(import.meta.dirname, "union-fixture.ts");

function typeErrors(list: string): string[] {
  const source = `import { unionMembers } from "./union";
type Role = "user" | "admin";
export const roles = unionMembers<Role>()(${list});
`;
  const options: ts.CompilerOptions = {
    strict: true,
    noEmit: true,
    skipLibCheck: true,
    target: ts.ScriptTarget.ES2022,
    module: ts.ModuleKind.ESNext,
    moduleResolution: ts.ModuleResolutionKind.Bundler,
    types: [],
  };
  const host = ts.createCompilerHost(options);
  const getSourceFile = host.getSourceFile.bind(host);
  const fileExists = host.fileExists.bind(host);
  host.getSourceFile = (name, version, ...rest) =>
    name === FIXTURE
      ? ts.createSourceFile(name, source, version)
      : getSourceFile(name, version, ...rest);
  host.fileExists = (name) => name === FIXTURE || fileExists(name);
  const program = ts.createProgram([FIXTURE], options, host);
  return ts
    .getPreEmitDiagnostics(program, program.getSourceFile(FIXTURE))
    .map((diagnostic) =>
      ts.flattenDiagnosticMessageText(diagnostic.messageText, "\n"),
    );
}

describe("unionMembers", () => {
  it("returns the members it was given, in order", () => {
    expect(unionMembers<"a" | "b">()(["b", "a"])).toEqual(["b", "a"]);
  });

  it("type-checks a list naming every member once", () => {
    expect(typeErrors(`["user", "admin"]`)).toEqual([]);
  });

  it("fails type-checking when a member is missing", () => {
    expect(typeErrors(`["user"]`).join("\n")).toContain(
      `{ missing: "admin"; }`,
    );
  });

  it("fails type-checking when a member is listed twice", () => {
    const errors = typeErrors(`["user", "admin", "admin"]`);

    expect(errors).not.toEqual([]);
    expect(errors.join("\n")).toMatch(/repeated\W+"admin"/);
  });

  it("fails type-checking when a value is not a member", () => {
    expect(typeErrors(`["user", "admin", "root"]`).join("\n")).toContain(
      `Type '"root"' is not assignable to type 'Role'.`,
    );
  });
});
