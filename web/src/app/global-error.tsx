"use client";

import { ErrorScreen } from "@/components/error-screen";

import "./globals.css";

export default function GlobalError({
  error,
  retry,
}: {
  error: unknown;
  retry: () => void;
}) {
  return (
    <html lang="en">
      <body className="flex min-h-dvh flex-col bg-surface font-sans text-ink antialiased">
        <title>Something went wrong | Civic Scanner</title>
        <main className="mx-auto w-full max-w-4xl flex-1 px-4 py-10 sm:px-6 sm:py-14">
          <ErrorScreen error={error} retry={retry} />
        </main>
      </body>
    </html>
  );
}
