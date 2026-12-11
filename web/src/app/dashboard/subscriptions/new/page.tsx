import type { Metadata } from "next";

import { UnavailableNotice } from "@/components/ui/notice";
import { PageHeader } from "@/components/ui/page-header";
import { routes } from "@/lib/routes";

import { SubscriptionForm } from "../_components/subscription-form";
import {
  isDirectedPromptsEnabled,
  loadAgencyChoices,
  requireSubscriptions,
} from "../server";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Add a subscription",
  robots: { index: false },
};

export default async function NewSubscriptionPage() {
  await requireSubscriptions();
  const [choices, prompts] = await Promise.all([
    loadAgencyChoices(),
    isDirectedPromptsEnabled(),
  ]);

  return (
    <>
      <PageHeader
        title="Add a subscription"
        breadcrumb={[
          { href: routes.dashboard, label: "Dashboard" },
          { href: routes.subscriptions, label: "Subscriptions" },
          { label: "Add a subscription" },
        ]}
      />
      {choices.ok ? (
        <SubscriptionForm
          prompts={prompts}
          mode={{
            kind: "create",
            agencies: choices.agencies.map(({ slug, name }) => ({
              slug,
              name,
            })),
          }}
        />
      ) : (
        <UnavailableNotice what="The list of agencies is" />
      )}
    </>
  );
}
