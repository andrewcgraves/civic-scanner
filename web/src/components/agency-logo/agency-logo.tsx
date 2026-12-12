import { AGENCY_MARKS } from "./marks";

export function hasAgencyLogo(slug: string): boolean {
  return Object.hasOwn(AGENCY_MARKS, slug);
}

export function AgencyLogo({
  slug,
  className,
}: {
  slug: string;
  className?: string;
}) {
  const mark = hasAgencyLogo(slug) ? AGENCY_MARKS[slug] : undefined;
  if (mark === undefined) {
    return null;
  }
  return (
    <svg
      viewBox={mark.viewBox}
      className={className}
      aria-hidden="true"
      focusable="false"
      data-agency-logo={slug}
    >
      <path
        d={mark.d}
        fill="currentColor"
        stroke={mark.seam === undefined ? undefined : "currentColor"}
        strokeWidth={mark.seam}
        strokeLinejoin="round"
      />
    </svg>
  );
}
