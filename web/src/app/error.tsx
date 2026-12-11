"use client";

import { Button } from "@/components/ui/button";
import { PageHeader } from "@/components/ui/page-header";
import { Notice } from "@/components/ui/notice";

export default function ErrorPage({ retry }: { retry: () => void }) {
  return (
    <>
      <PageHeader title="Something went wrong" />
      <Notice tone="error">
        This page could not be shown. Please try again in a moment.
      </Notice>
      <Button type="button" onClick={retry} className="mt-6">
        Try again
      </Button>
    </>
  );
}
