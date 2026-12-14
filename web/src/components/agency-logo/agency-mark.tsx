import { AgencyLogo, hasAgencyLogo } from "./agency-logo";
import { AgencyMonogram } from "./agency-monogram";

const SIZES = {
  row: {
    logo: "h-8 w-10",
    monogram: "size-8 text-[0.6875rem]",
  },
  card: {
    logo: "h-10 w-auto max-w-20 sm:h-16 sm:max-w-32",
    monogram: "size-10 text-xs sm:size-16 sm:text-base",
  },
  header: {
    logo: "h-12 w-auto max-w-24 sm:h-16 sm:max-w-32",
    monogram: "size-12 text-base sm:size-16",
  },
} as const;

export function AgencyMark({
  slug,
  name,
  size,
}: {
  slug: string;
  name: string;
  size: keyof typeof SIZES;
}) {
  return hasAgencyLogo(slug) ? (
    <AgencyLogo slug={slug} className={SIZES[size].logo} />
  ) : (
    <AgencyMonogram name={name} className={SIZES[size].monogram} />
  );
}
