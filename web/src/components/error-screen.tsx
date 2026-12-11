"use client";

import { useEffect } from "react";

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
      <button
        type="button"
        onClick={retry}
        className="mt-6 rounded-md border border-line-strong bg-surface px-4 py-2 font-medium text-accent hover:bg-surface-muted"
      >
        Try again
      </button>
    </>
  );
}
