import { CARD_CLASS } from "@andrewcgraves/a-theme/recipes";
import type { Metadata } from "next";
import Link from "next/link";

import { AgencyList } from "@/components/agency-list";
import { Badge } from "@/components/ui/badge";
import { buttonClass } from "@/components/ui/button";
import { UnavailableNotice } from "@/components/ui/notice";
import { Section } from "@/components/ui/section";
import { findComingSoon } from "@/lib/api/coming-soon";
import { loadAgencies } from "@/lib/api/load";
import { isFlagEnabled } from "@/lib/flags/server";
import { routes } from "@/lib/routes";

export const metadata: Metadata = {
  description:
    "Civic Scanner follows the board meetings of transportation agencies: their agendas, short AI-written summaries and what changed when an agenda is revised, always with a link to the agency's own documents.",
};

const HOW_IT_WORKS_ID = "how-it-works";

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
  record: [
    "M3.5 8 10 3.5 16.5 8M4.5 16.5h11M5.5 8.5v5.5M10 8.5v5.5M14.5 8.5v5.5",
  ],
  caution: ["M10 3.5 17 16H3L10 3.5Z", "M10 8.5v3.5M10 14.25v.01"],
  coverage: [
    "M10 17.5s5-4.6 5-8.75a5 5 0 0 0-10 0c0 4.15 5 8.75 5 8.75Z",
    "M10 10.5a1.75 1.75 0 1 0 0-3.5 1.75 1.75 0 0 0 0 3.5Z",
  ],
  independent: [
    "M10 2.5 16 5v4.5c0 3.75-2.5 6.75-6 8-3.5-1.25-6-4.25-6-8V5l6-2.5Z",
    "M7.5 10l1.75 1.75L12.75 8",
  ],
} as const;

interface Point {
  icon: IconName;
  title: string;
  text: string;
  soon?: boolean;
}

const WHAT_IT_DOES: readonly Point[] = [
  {
    icon: "calendar",
    title: "Checks every day",
    text: "Every day, it checks each agency's website for board meetings, upcoming and past.",
  },
  {
    icon: "document",
    title: "Gathers the agendas",
    text: "Collects each meeting's agenda and links to the agency's own copy.",
  },
  {
    icon: "summary",
    title: "Explains in plain language",
    text: "Writes a short summary of each agenda with AI, so you can see what a meeting will cover at a glance.",
  },
  {
    icon: "revision",
    title: "Tracks revisions",
    text: "Notes what changed when an agency revises an agenda after first publishing it.",
  },
  {
    icon: "transcript",
    title: "Meeting transcripts",
    text: "Transcripts of meeting recordings are on the way.",
    soon: true,
  },
];

const GOOD_TO_KNOW: readonly Point[] = [
  {
    icon: "record",
    title: "The agency has the final word",
    text: "The agency's own documents are the official record. Wherever we show an agenda or a summary, we link to the agency's original.",
  },
  {
    icon: "caution",
    title: "Summaries can be wrong",
    text: "Summaries are written by AI. They can be wrong or leave out something important, so check the original agenda before relying on one.",
  },
  {
    icon: "coverage",
    title: "Limited coverage",
    text: "We cover only the agencies listed below. Meetings of other agencies, or other meetings of these agencies, are not here.",
  },
  {
    icon: "independent",
    title: "Independent",
    text: "Civic Scanner is independent and is not run by any of these agencies.",
  },
];

function PointIcon({ name }: { name: IconName }) {
  return (
    <span
      aria-hidden="true"
      className="flex size-9 shrink-0 items-center justify-center rounded-(--radius-field) border border-border bg-white text-ink"
    >
      <svg
        viewBox="0 0 20 20"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
        className="size-5"
      >
        {ICON_PATHS[name].map((path) => (
          <path key={path} d={path} />
        ))}
      </svg>
    </span>
  );
}

function PointTitle({ point }: { point: Point }) {
  return (
    <h3 className="flex flex-wrap items-center gap-2 t-title text-ink">
      {point.title}
      {point.soon === true ? <Badge>Soon</Badge> : null}
    </h3>
  );
}

function FeatureGrid({ points }: { points: readonly Point[] }) {
  return (
    <ul className="grid gap-3 sm:grid-cols-2">
      {points.map((point) => (
        <li
          key={point.title}
          className={`${CARD_CLASS} flex flex-col gap-3 p-5 last:odd:sm:col-span-2`}
        >
          <PointIcon name={point.icon} />
          <div className="space-y-1">
            <PointTitle point={point} />
            <p className="max-w-[60ch] text-ink-muted">{point.text}</p>
          </div>
        </li>
      ))}
    </ul>
  );
}

function PointRows({ points }: { points: readonly Point[] }) {
  return (
    <ul className="grid gap-x-10 border-t border-border sm:grid-cols-2">
      {points.map((point) => (
        <li
          key={point.title}
          className="flex gap-4 border-b border-border py-5"
        >
          <PointIcon name={point.icon} />
          <div className="space-y-1">
            <PointTitle point={point} />
            <p className="t-small text-ink-muted">{point.text}</p>
          </div>
        </li>
      ))}
    </ul>
  );
}

export default async function HomePage() {
  const [agencies, linkToAgencyPages] = await Promise.all([
    loadAgencies(),
    isFlagEnabled("agency-pages"),
  ]);
  const comingSoon = agencies.ok
    ? await findComingSoon(agencies.data)
    : new Set<string>();

  return (
    <>
      <header className="mb-14 space-y-5 sm:mb-20 sm:pt-6">
        <p className="flex items-center gap-2 t-label text-ink-muted">
          <span
            aria-hidden="true"
            className="size-1.5 rounded-(--radius-pill) bg-coral"
          />
          Southern California transportation agencies
        </p>
        <h1 className="max-w-[20ch] t-display text-balance text-ink">
          Follow your transportation agency&apos;s board meetings
        </h1>
        <p className="max-w-[58ch] t-lead text-ink-muted">
          Transportation agencies decide on fares, service and spending at
          public board meetings. Civic Scanner gathers those meetings&apos;
          agendas in one place and explains them in plain language.
        </p>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2 pt-1">
          <Link href={routes.agencies} className={buttonClass("primary")}>
            Browse agencies
          </Link>
          <a href={`#${HOW_IT_WORKS_ID}`} className={buttonClass("row")}>
            See how it works
          </a>
        </div>
      </header>
      <Section
        id={HOW_IT_WORKS_ID}
        title="What Civic Scanner does"
        description="From an agency's website to a summary you can read in a minute."
      >
        <FeatureGrid points={WHAT_IT_DOES} />
      </Section>
      <Section
        title="Good to know"
        description="What to keep in mind when you read a summary here."
      >
        <PointRows points={GOOD_TO_KNOW} />
      </Section>
      <Section title="Agencies we cover">
        {agencies.ok ? (
          <AgencyList
            agencies={agencies.data}
            linkToAgencyPages={linkToAgencyPages}
            comingSoon={comingSoon}
          />
        ) : (
          <UnavailableNotice what="Agencies are" />
        )}
      </Section>
    </>
  );
}
