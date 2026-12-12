import type { Metadata } from "next";
import Link from "next/link";

import { LinkArrow } from "@/components/ui/link-arrow";
import { STANDALONE_LINK_CLASS } from "@/components/ui/link-styles";
import { PageHeader } from "@/components/ui/page-header";
import { requireBilling } from "@/lib/billing/server";
import { routes } from "@/lib/routes";

export const dynamic = "force-dynamic";

export const metadata: Metadata = { title: "Checkout cancelled" };

export default async function BillingCancelPage() {
  await requireBilling();
  return (
    <>
      <PageHeader
        title="Checkout cancelled"
        description="You have not been charged and nothing has changed."
      />
      <p>
        <Link href={routes.billing} className={STANDALONE_LINK_CLASS}>
          <LinkArrow direction="back" />
          Back to billing
        </Link>
      </p>
    </>
  );
}
