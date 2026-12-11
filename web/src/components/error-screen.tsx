"use client";

import { useEffect } from "react";

import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { PageHeader } from "@/components/ui/page-header";

export function ErrorScreen({
  error,
  retry,
}: {
  error: unknown;
  retry: () => void;
}) {
  useEffect(() => {
    console.error("Page failed to render", error);
  }, [error]);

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
