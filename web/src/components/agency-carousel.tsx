import { CARD_CLASS } from "@andrewcgraves/a-theme/recipes";
import Link from "next/link";
import type { ReactNode } from "react";

import { AgencyMark } from "@/components/agency-logo/agency-mark";
import { agencyShortName } from "@/components/agency-logo/short-name";
import { Carousel } from "@/components/ui/carousel";
import { EmptyState } from "@/components/ui/empty-state";
import { ExternalLink, isWebUrl } from "@/components/ui/external-link";
import { LinkArrow } from "@/components/ui/link-arrow";
import type { Agency } from "@/lib/api/client";
import { routes } from "@/lib/routes";

const CARD_FRAME = `${CARD_CLASS} flex h-full flex-col p-4 sm:p-5`;

const ITEM_CLASS = "w-40 shrink-0 sm:w-64";

function hostnameOf(website: string): string | null {
  return isWebUrl(website)
    ? new URL(website).hostname.replace(/^www\./, "")
    : null;
}

function CardText({ agency, website }: { agency: Agency; website: ReactNode }) {
  const shortName = agencyShortName(agency);
  const fullName = shortName === agency.name ? null : agency.name;
  return (
    <>
      <span className="mt-5 block t-title text-ink sm:mt-10">{shortName}</span>
      <span
        className={`mt-0.5 truncate t-small text-ink-muted ${fullName === null ? "block" : "block sm:hidden"}`}
      >
        {website}
      </span>
      {fullName === null ? null : (
        <span className="mt-0.5 hidden t-small text-ink-muted sm:block">
          {fullName}
        </span>
      )}
    </>
  );
}

function AgencyCard({
  agency,
  linkToAgencyPage,
  tabIndex,
}: {
  agency: Agency;
  linkToAgencyPage: boolean;
  tabIndex?: number;
}) {
  const hostname = hostnameOf(agency.website);
  const mark = (
    <span className="flex h-10 items-center text-ink sm:h-16">
      <AgencyMark slug={agency.slug} name={agency.name} size="card" />
    </span>
  );
  if (linkToAgencyPage) {
    return (
      <Link
        href={routes.agency(agency.slug)}
        tabIndex={tabIndex}
        className={`group relative ${CARD_FRAME} transition-colors duration-200 ease-(--ease-smooth) hover:bg-surface focus-visible:-outline-offset-2`}
      >
        {mark}
        <CardText agency={agency} website={hostname} />
        <span className="absolute top-4 right-4 text-ink-muted transition-colors duration-200 ease-(--ease-smooth) group-hover:text-ink">
          <LinkArrow />
        </span>
      </Link>
    );
  }
  return (
    <div className={CARD_FRAME}>
      {mark}
      <CardText
        agency={agency}
        website={
          hostname === null ? null : (
            <ExternalLink href={agency.website} tabIndex={tabIndex}>
              {hostname}
            </ExternalLink>
          )
        }
      />
    </div>
  );
}

export function AgencyCarousel({
  agencies,
  linkToAgencyPages,
}: {
  agencies: Agency[];
  linkToAgencyPages: boolean;
}) {
  if (agencies.length === 0) {
    return <EmptyState title="No agencies are covered yet." />;
  }
  return (
    <Carousel
      title="Agencies"
      listLabel="Agencies"
      repeatedChildren={agencies.map((agency) => (
        <li key={agency.id} aria-hidden="true" className={ITEM_CLASS}>
          <AgencyCard
            agency={agency}
            linkToAgencyPage={linkToAgencyPages}
            tabIndex={-1}
          />
        </li>
      ))}
    >
      {agencies.map((agency) => (
        <li key={agency.id} className={ITEM_CLASS}>
          <AgencyCard agency={agency} linkToAgencyPage={linkToAgencyPages} />
        </li>
      ))}
    </Carousel>
  );
}
