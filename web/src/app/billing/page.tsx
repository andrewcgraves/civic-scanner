import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { Notice } from "@/components/ui/notice";
import { PageHeader } from "@/components/ui/page-header";
import { Section } from "@/components/ui/section";
import { hasSessionCookie } from "@/lib/auth/session";
import {
  openBillingPortalAction,
  startCheckoutAction,
} from "@/lib/billing/actions";
import {
  BILLING_ERRORS,
  readBillingError,
  requireBilling,
} from "@/lib/billing/server";
import { routes } from "@/lib/routes";

import { ActionButton } from "./_components/action-button";

export const dynamic = "force-dynamic";

export const metadata: Metadata = { title: "Billing" };

export default async function BillingPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  await requireBilling();
  if (!(await hasSessionCookie())) {
    redirect(routes.signIn(routes.billing));
  }
  const error = readBillingError((await searchParams).error);

  return (
    <>
      <PageHeader
        title="Billing"
        description="Start the paid plan, or manage it in Stripe's billing portal."
      />
      {error === null ? null : (
        <div className="mb-10">
          <Notice tone="error">{BILLING_ERRORS[error]}</Notice>
        </div>
      )}
      <Section
        title="Paid plan"
        description="Payment is taken on a secure Stripe page. You come back here when you are done."
      >
        <ActionButton action={startCheckoutAction}>
          Start the paid plan
        </ActionButton>
      </Section>
      <Section
        title="Manage billing"
        description="Stripe's billing portal is where you manage your subscription."
      >
        <ActionButton action={openBillingPortalAction}>
          Open the billing portal
        </ActionButton>
      </Section>
    </>
  );
}
