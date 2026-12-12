import type { Metadata } from "next";
import Link from "next/link";

import { LinkArrow } from "@/components/ui/link-arrow";
import { STANDALONE_LINK_CLASS } from "@/components/ui/link-styles";
import { PageHeader } from "@/components/ui/page-header";
import { routes } from "@/lib/routes";

export const metadata: Metadata = { title: "Page not found" };

export default function NotFound() {
  return (
    <>
      <PageHeader
        title="Page not found"
        description="There is nothing at this address. It may have moved, or the link may be wrong."
      />
      <p className="flex flex-wrap gap-x-6 gap-y-2">
        <Link href="/" className={STANDALONE_LINK_CLASS}>
          Go to the home page
          <LinkArrow />
        </Link>
        <Link href={routes.agencies} className={STANDALONE_LINK_CLASS}>
          Browse agencies
          <LinkArrow />
        </Link>
      </p>
    </>
  );
}
