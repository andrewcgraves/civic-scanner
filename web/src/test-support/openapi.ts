import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";

const SPEC = join("openapi", "v1.yaml");

export function readApiSpec(from: string = process.cwd()): string {
  let dir = from;
  while (!existsSync(join(dir, SPEC))) {
    const parent = dirname(dir);
    if (parent === dir) {
      throw new Error(`No ${SPEC} in ${from} or any folder above it`);
    }
    dir = parent;
  }
  return readFileSync(join(dir, SPEC), "utf8");
}
