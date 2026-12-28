import "server-only";

import { OpenFeature, type Provider } from "@openfeature/server-sdk";
import { unstable_cache } from "next/cache";
import { notFound } from "next/navigation";
import { cache } from "react";

import { signedInUserId } from "@/lib/auth/session";

import { readFlagSource, type FlagSource } from "./config";
import { memoryProvider } from "./memory";
import { askPostHog, PostHogProvider } from "./posthog";
import {
  SITE_FLAG_KEYS,
  USER_FLAG_KEYS,
  type FlagKey,
  type SiteFlagKey,
  type UserFlagKey,
} from "./registry";

const ANONYMOUS_DISTINCT_ID = "anonymous";

export const SITE_FLAGS_REFRESH_SECONDS = 30;

const source = readFlagSource();

let registered: Promise<void> | undefined;

function createProvider(source: FlagSource): Provider {
  if (source.kind === "memory") {
    return memoryProvider(source.on);
  }
  const ask = askPostHog({ key: source.key, host: source.host });
  return new PostHogProvider({
    site: unstable_cache(
      () => ask(ANONYMOUS_DISTINCT_ID),
      ["site-flags", source.host, source.key],
      { revalidate: SITE_FLAGS_REFRESH_SECONDS },
    ),
    user: ask,
  });
}

function registerProvider(): Promise<void> {
  registered ??= OpenFeature.setProviderAndWait(createProvider(source)).catch(
    (error: unknown) => {
      console.error("Feature flag provider failed to start", error);
    },
  );
  return registered;
}

async function flagsOn<Key extends FlagKey>(
  flags: readonly Key[],
  userId?: string,
): Promise<readonly Key[]> {
  await registerProvider();
  const client = OpenFeature.getClient();
  const context = userId === undefined ? {} : { targetingKey: userId };
  const answers = await Promise.all(
    flags.map((flag) => client.getBooleanValue(flag, false, context)),
  );
  return flags.filter((_flag, index) => answers[index]);
}

export const getFlagsOn = cache((): Promise<readonly SiteFlagKey[]> =>
  flagsOn(SITE_FLAG_KEYS),
);

const getUserFlagsOn = cache(async (): Promise<readonly UserFlagKey[]> =>
  flagsOn(USER_FLAG_KEYS, await signedInUserId()),
);

const userFlagKeys: ReadonlySet<FlagKey> = new Set(USER_FLAG_KEYS);

export async function isFlagEnabled(flag: FlagKey): Promise<boolean> {
  const on: readonly FlagKey[] = userFlagKeys.has(flag)
    ? await getUserFlagsOn()
    : await getFlagsOn();
  return on.includes(flag);
}

export async function requireFlag(flag: FlagKey): Promise<void> {
  if (!(await isFlagEnabled(flag))) {
    notFound();
  }
}
