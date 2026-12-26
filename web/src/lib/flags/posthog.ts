import {
  FlagNotFoundError,
  StandardResolutionReasons,
  TypeMismatchError,
  type Provider,
  type ResolutionDetails,
} from "@openfeature/server-sdk";
import { PostHog } from "posthog-node";

import { nonBooleanResolvers } from "./boolean-only";

const REQUEST_TIMEOUT_MS = 500;

export type FlagAnswers = Readonly<Record<string, boolean | string>>;

export type ReadFlagAnswers = () => Promise<FlagAnswers>;

function reportFailure(error: unknown) {
  console.error("Feature flags could not be evaluated", error);
}

export function askPostHog(options: {
  key: string;
  host: string;
  distinctId: string;
}): ReadFlagAnswers {
  const client = new PostHog(options.key, {
    host: options.host,
    featureFlagsRequestTimeoutMs: REQUEST_TIMEOUT_MS,
    featureFlagsRequestMaxRetries: 0,
  });
  client.on("error", reportFailure);

  return async () => {
    const flags = await client.evaluateFlags(options.distinctId);
    if (flags.keys.length === 0) {
      throw new Error("PostHog answered with no flags");
    }
    const answers: Record<string, boolean | string> = {};
    for (const flag of flags.keys) {
      const answer = flags.getFlag(flag, { sendFeatureFlagEvents: false });
      if (answer !== undefined) {
        answers[flag] = answer;
      }
    }
    return answers;
  };
}

export class PostHogProvider implements Provider {
  readonly runsOn = "server";
  readonly metadata = { name: "posthog-all-flags" } as const;

  private readonly read: ReadFlagAnswers;
  private reading: Promise<FlagAnswers> | undefined;

  constructor(read: ReadFlagAnswers) {
    this.read = read;
  }

  async resolveBooleanEvaluation(
    flagKey: string,
  ): Promise<ResolutionDetails<boolean>> {
    const answer = (await this.answers())[flagKey];
    if (answer === undefined) {
      throw new FlagNotFoundError(`PostHog has no flag '${flagKey}'`);
    }
    if (typeof answer !== "boolean") {
      throw new TypeMismatchError(`PostHog flag '${flagKey}' is multivariate`);
    }
    return { value: answer, reason: StandardResolutionReasons.CACHED };
  }

  resolveStringEvaluation = nonBooleanResolvers.resolveStringEvaluation;
  resolveNumberEvaluation = nonBooleanResolvers.resolveNumberEvaluation;
  resolveObjectEvaluation = nonBooleanResolvers.resolveObjectEvaluation;

  private answers(): Promise<FlagAnswers> {
    this.reading ??= this.readOrNone().finally(() => {
      this.reading = undefined;
    });
    return this.reading;
  }

  private async readOrNone(): Promise<FlagAnswers> {
    try {
      return await this.read();
    } catch (error) {
      reportFailure(error);
      return {};
    }
  }
}
