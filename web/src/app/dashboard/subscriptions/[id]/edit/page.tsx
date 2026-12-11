import type { Metadata } from "next";
import { notFound, redirect } from "next/navigation";

import { UnavailableNotice } from "@/components/ui/notice";
import { PageHeader } from "@/components/ui/page-header";
import { readApiAsUser } from "@/lib/auth/api";
import { parseWebhookSubscription } from "@/lib/api/guards";
import { isUuid } from "@/lib/ids";
import { routes } from "@/lib/routes";

import { SubscriptionForm } from "../../_components/subscription-form";
import {
  isDirectedPromptsEnabled,
  loadAgencyChoices,
  requireSubscriptions,
} from "../../server";
import { agencyName } from "../../state";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Edit a subscription",
  robots: { index: false },
};

const BREADCRUMB = [
  { href: routes.dashboard, label: "Dashboard" },
  { href: routes.subscriptions, label: "Subscriptions" },
  { label: "Edit" },
];

export default async function EditSubscriptionPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  await requireSubscriptions();
  const { id } = await params;
  if (!isUuid(id)) {
    notFound();
  }
  const [result, choices, prompts] = await Promise.all([
    readApiAsUser(
      (api) =>
        api.GET("/webhook-subscriptions/{id}", { params: { path: { id } } }),
      parseWebhookSubscription,
    ),
    loadAgencyChoices(),
    isDirectedPromptsEnabled(),
  ]);
  if (result.status === "signed-out") {
    redirect(routes.signIn(routes.subscriptions));
  }
  if (result.status === "not-found") {
    notFound();
  }
  if (result.status === "payment-required") {
    redirect(routes.subscriptions);
  }
  if (result.status !== "ok") {
    return (
      <>
        <PageHeader title="Edit a subscription" breadcrumb={BREADCRUMB} />
        <UnavailableNotice what="This subscription is" />
      </>
    );
  }
  const name = agencyName(choices.names, result.data.agency);

  return (
    <>
      <PageHeader title={`Edit ${name}`} breadcrumb={BREADCRUMB} />
      <SubscriptionForm
        prompts={prompts}
        mode={{
          kind: "edit",
          id: result.data.id,
          agency: result.data.agency,
          agencyName: name,
          url: result.data.url,
          format: result.data.format,
          template: result.data.template,
          prompt: result.data.prompt ?? "",
        }}
      />
    </>
  );
}
