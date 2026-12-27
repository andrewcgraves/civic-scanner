import { createHash } from "node:crypto";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const FIRST_PORT = 40000;
const PORT_COUNT = 9000;

export const CHECKOUT = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "..", "..");

export function cdpPort() {
  const override = Number(process.env.VERIFY_CDP_PORT);
  if (Number.isInteger(override) && override > 0) return override;
  const digest = createHash("sha256").update(CHECKOUT).digest();
  return FIRST_PORT + (digest.readUInt32BE(0) % PORT_COUNT);
}
