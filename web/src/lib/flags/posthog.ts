import {
  FlagNotFoundError,
  StandardResolutionReasons,
  TypeMismatchError,
  type EvaluationContext,
  type Provider,
  type ResolutionDetails,
} from "@openfeature/server-sdk";
import { PostHog } from "posthog-node";

import { nonBooleanResolvers } from "./boolean-only";

const REQUEST_TIMEOUT_MS = 500;

export type FlagAnswers = Readonly<Record<string, boolean | string>>;

export type ReadFlagAnswersFor = (distinctId: string) => Promise<FlagAnswers>;

export interface FlagReaders {
  site: () => Promise<FlagAnswers>;
  user: ReadFlagAnswersFor;
}

function reportFailure(error: unknown) {
  console.error("Feature flags could not be evaluated", error);
}

export function askPostHog(options: {
  key: string;
  host: string;
}): ReadFlagAnswersFor {
  const client = new PostHog(options.key, {
    host: options.host,
    featureFlagsRequestTimeoutMs: REQUEST_TIMEOUT_MS,
    featureFlagsRequestMaxRetries: 0,
  });
  client.on("error", reportFailure);

  return async (distinctId) => {
    const flags = await client.evaluateFlags(distinctId);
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

  private readonly read: FlagReaders;
  private readonly reading = new Map<
    string | undefined,
    Promise<FlagAnswers>
  >();

  constructor(read: FlagReaders) {
    this.read = read;
  }

  async resolveBooleanEvaluation(
    flagKey: string,
    _defaultValue: boolean,
    { targetingKey }: EvaluationContext,
  ): Promise<ResolutionDetails<boolean>> {
    const answer = (await this.answers(targetingKey))[flagKey];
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

  private answers(userId: string | undefined): Promise<FlagAnswers> {
    const running = this.reading.get(userId);
    if (running !== undefined) {
      return running;
    }
    const started = (
      userId === undefined ? this.siteAnswers() : this.userAnswers(userId)
    ).finally(() => {
      this.reading.delete(userId);
    });
    this.reading.set(userId, started);
    return started;
  }

  private async siteAnswers(): Promise<FlagAnswers> {
    try {
      return await this.read.site();
    } catch (error) {
      reportFailure(error);
      return {};
    }
  }

  private async userAnswers(userId: string): Promise<FlagAnswers> {
    try {
      return await this.read.user(userId);
    } catch (error) {
      reportFailure(error);
      return this.answers(undefined);
    }
  }
}
