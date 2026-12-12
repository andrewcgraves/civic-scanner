import { useId } from "react";

import { AGENCY_MARKS } from "./marks";

const MASK_EXTENT = {
  x: "-100000",
  y: "-100000",
  width: "200000",
  height: "200000",
} as const;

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
  const maskId = useId();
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
      <mask id={maskId} maskUnits="userSpaceOnUse" {...MASK_EXTENT}>
        {mark.shapes.map((shape, index) => (
          <path
            key={index}
            d={shape.d}
            transform={shape.transform}
            fill={shape.cut === true ? "black" : "white"}
            stroke={shape.cut === true || mark.seam === 0 ? undefined : "white"}
            strokeWidth={
              shape.cut === true || mark.seam === 0 ? undefined : mark.seam
            }
          />
        ))}
      </mask>
      <rect {...MASK_EXTENT} fill="currentColor" mask={`url(#${maskId})`} />
    </svg>
  );
}
