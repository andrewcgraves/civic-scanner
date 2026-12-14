import type { Metadata } from "next";
import { useId } from "react";

import { AgencyCarousel } from "@/components/agency-carousel";
import { UnavailableNotice } from "@/components/ui/notice";
import { loadAgencies } from "@/lib/api/load";
import { isFlagEnabled } from "@/lib/flags/server";

export const metadata: Metadata = {
  description:
    "Civic Scanner follows the board meetings of transportation agencies: their agendas, short AI-written summaries and what changed when an agenda is revised, always with a link to the agency's own documents.",
};

type IconName = keyof typeof ICON_PATHS;

const ICON_PATHS = {
  calendar: [
    "M5 4.5h10a1.5 1.5 0 0 1 1.5 1.5v9a1.5 1.5 0 0 1-1.5 1.5H5A1.5 1.5 0 0 1 3.5 15V6A1.5 1.5 0 0 1 5 4.5Z",
    "M3.5 8.5h13M7 3v3M13 3v3M7.5 12.5l1.75 1.75 3.25-3.5",
  ],
  document: [
    "M6 2.5h5.5l3.5 3.5v10a1.5 1.5 0 0 1-1.5 1.5H6A1.5 1.5 0 0 1 4.5 16V4A1.5 1.5 0 0 1 6 2.5Z",
    "M11.5 2.5V6H15M7.5 10h5M7.5 13h5",
  ],
  summary: ["M4 5.5h12M4 10h8M4 14.5h5", "M14.5 11.5v5M12 14h5"],
  revision: ["M4 10a6 6 0 1 0 2-4.5", "M4 3.5v3h3M10 7v3.25l2.25 1.5"],
  transcript: [
    "M10 2.5a2.5 2.5 0 0 1 2.5 2.5v4.5a2.5 2.5 0 0 1-5 0V5A2.5 2.5 0 0 1 10 2.5Z",
    "M5 9.5a5 5 0 0 0 10 0M10 14.5v3M7.5 17.5h5",
  ],
} as const;

interface Feature {
  icon: IconName;
  title: string;
  text: string;
}

const FEATURES: readonly Feature[] = [
  {
    icon: "calendar",
    title: "Every meeting",
    text: "Checks each agency's website daily for upcoming and past board meetings.",
  },
  {
    icon: "document",
    title: "The agenda",
    text: "Collects each agenda, always linked to the agency's own copy.",
  },
  {
    icon: "summary",
    title: "Plain language",
    text: "A short summary of what the meeting will cover.",
  },
  {
    icon: "revision",
    title: "Revisions",
    text: "What changed when an agenda is revised after it is posted.",
  },
  {
    icon: "transcript",
    title: "Transcripts",
    text: "Read what was said instead of watching the recording.",
  },
];

function FeatureIcon({ name }: { name: IconName }) {
  return (
    <svg
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="size-5 text-ink"
    >
      {ICON_PATHS[name].map((path) => (
        <path key={path} d={path} />
      ))}
    </svg>
  );
}

function Features() {
  const headingId = useId();
  return (
    <section
      aria-labelledby={headingId}
      className="mt-10 border-t border-border pt-8 sm:mt-20 sm:pt-10"
    >
      <h2 id={headingId} className="sr-only">
        What Civic Scanner does
      </h2>
      <ul className="grid gap-5 sm:grid-cols-5 sm:gap-6">
        {FEATURES.map((feature) => (
          <li key={feature.title} className="flex gap-3 sm:block">
            <span className="mt-px shrink-0 sm:mb-5 sm:block">
              <FeatureIcon name={feature.icon} />
            </span>
            <span className="block space-y-0.5 sm:space-y-2">
              <h3 className="t-subhead text-ink">{feature.title}</h3>
              <p className="t-small text-ink-muted">{feature.text}</p>
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

export default async function HomePage() {
  const [agencies, linkToAgencyPages] = await Promise.all([
    loadAgencies(),
    isFlagEnabled("agency-pages"),
  ]);

  return (
    <>
      <header className="space-y-5 sm:pt-6">
        <h1 className="max-w-[20ch] t-display text-balance text-ink">
          Follow your transportation agency&apos;s board meetings
        </h1>
        <p className="max-w-[54ch] t-lead text-ink-muted">
          Agendas, plain-language summaries and transcripts of the public
          meetings where fares, service and spending are decided.
        </p>
      </header>
      <div className="mt-10 sm:mt-20">
        {agencies.ok ? (
          <AgencyCarousel
            agencies={agencies.data}
            linkToAgencyPages={linkToAgencyPages}
          />
        ) : (
          <UnavailableNotice what="Agencies are" />
        )}
      </div>
      <Features />
    </>
  );
}
