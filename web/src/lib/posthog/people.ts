import "server-only";

import { PostHog } from "posthog-node";

import { readPostHogProject } from "./config";

const REQUEST_TIMEOUT_MS = 3_000;

function reportFailure(error: unknown) {
  console.error(
    `A person could not be reported to PostHog: ${error instanceof Error ? error.name : "unknown error"}`,
  );
}

function createClient(): PostHog | undefined {
  const project = readPostHogProject();
  if (project === undefined) {
    return undefined;
  }
  const client = new PostHog(project.key, {
    host: project.host,
    requestTimeout: REQUEST_TIMEOUT_MS,
    fetchRetryCount: 0,
  });
  client.on("error", reportFailure);
  return client;
}

const client = createClient();

export async function reportPerson({
  id,
  email,
}: {
  id: string;
  email: string;
}): Promise<void> {
  try {
    await client?.identifyImmediate({ distinctId: id, properties: { email } });
  } catch (error) {
    reportFailure(error);
  }
}
