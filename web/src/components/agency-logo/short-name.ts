const SHORT_NAMES: Readonly<Record<string, string>> = {
  lossan: "LOSSAN",
  octa: "OCTA",
  rctc: "RCTC",
  sandag: "SANDAG",
  sbcta: "SBCTA",
  vctc: "VCTC",
};

export function agencyShortName(agency: {
  slug: string;
  name: string;
}): string {
  return SHORT_NAMES[agency.slug] ?? agency.name;
}
