import type { ReactNode } from "react";

import { ExternalLink, isWebUrl } from "@/components/ui/external-link";
import type { MeetingDetail } from "@/lib/api/client";

interface HeaderLink {
  href: string;
  label: string;
}

function headerLinks(
  meeting: MeetingDetail,
  transcriptsOn: boolean,
): HeaderLink[] {
  const { agenda, sourceUrl, agency, recordings } = meeting;
  const links: HeaderLink[] = [];
  const [only, ...others] = recordings;
  if (
    transcriptsOn &&
    only !== undefined &&
    others.length === 0 &&
    isWebUrl(only.sourceUrl)
  ) {
    links.push({ href: only.sourceUrl, label: "Watch the recording" });
  }
  if (agenda !== null && isWebUrl(agenda.documentUrl)) {
    links.push({
      href: agenda.documentUrl,
      label:
        agenda.version > 1
          ? `Original agenda, version ${String(agenda.version)}`
          : "Original agenda",
    });
  }
  if (isWebUrl(sourceUrl)) {
    links.push({ href: sourceUrl, label: `${agency.name}'s meeting page` });
  }
  return links;
}

export function MeetingLinks({
  meeting,
  transcriptsOn,
  listen,
}: {
  meeting: MeetingDetail;
  transcriptsOn: boolean;
  listen?: ReactNode;
}) {
  const links = headerLinks(meeting, transcriptsOn);
  const canListen = listen !== undefined;
  if (links.length === 0 && !canListen) {
    return null;
  }
  return (
    <ul
      aria-label="Links for this meeting"
      className="flex flex-wrap items-center gap-x-3 gap-y-1 t-action"
    >
      {canListen ? (
        <li className="flex items-center gap-x-3">{listen}</li>
      ) : null}
      {links.map((link, index) => (
        <li key={link.href + link.label} className="flex items-center gap-x-3">
          {index === 0 && !canListen ? null : (
            <span aria-hidden="true" className="text-ink-faint">
              ·
            </span>
          )}
          <ExternalLink href={link.href}>{link.label}</ExternalLink>
        </li>
      ))}
    </ul>
  );
}
