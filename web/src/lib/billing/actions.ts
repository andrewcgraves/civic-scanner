"use server";

import { notFound, redirect } from "next/navigation";

import { callApiAsUser, type UserApiResult } from "@/lib/auth/api";
import { accept, isBillingRedirect } from "@/lib/api/guards";
import type { components } from "@/lib/api/v1";
import { routes } from "@/lib/routes";

import {
  billingErrorPath,
  isBillingEnabled,
  stripeRedirectUrl,
  type BillingError,
} from "./server";

type BillingRedirect = components["schemas"]["BillingRedirect"];

function destination(
  result: UserApiResult<BillingRedirect>,
  conflict: BillingError,
): string {
  switch (result.status) {
    case "ok":
      return (
        stripeRedirectUrl(result.data.url) ?? billingErrorPath("unavailable")
      );
    case "signed-out":
      return routes.signIn(routes.billing);
    case "conflict":
      return billingErrorPath(conflict);
    case "failed":
    case "forbidden":
    case "not-found":
    case "payment-required":
    case "rejected":
    case "unavailable":
      return billingErrorPath("unavailable");
  }
}

export async function startCheckoutAction(): Promise<void> {
  if (!(await isBillingEnabled())) {
    notFound();
  }
  const result = await callApiAsUser(
    (api) => api.POST("/billing/checkout-session"),
    accept(isBillingRedirect),
  );
  redirect(destination(result, "already-subscribed"));
}

export async function openBillingPortalAction(): Promise<void> {
  if (!(await isBillingEnabled())) {
    notFound();
  }
  const result = await callApiAsUser(
    (api) => api.POST("/billing/portal-session"),
    accept(isBillingRedirect),
  );
  redirect(destination(result, "no-subscription"));
}
