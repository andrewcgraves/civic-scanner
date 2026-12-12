const MAX_LETTERS = 3;

const MINOR_WORDS = new Set(["of", "the", "and", "for"]);

function monogramOf(name: string): string {
  const words = name
    .split(/[\s-]+/)
    .filter((word) => word !== "" && !MINOR_WORDS.has(word.toLowerCase()));
  return words
    .slice(0, MAX_LETTERS)
    .map((word) => word.charAt(0).toUpperCase())
    .join("");
}

export function AgencyMonogram({
  name,
  className,
}: {
  name: string;
  className?: string;
}) {
  return (
    <span
      aria-hidden="true"
      className={`inline-flex items-center justify-center rounded-full border border-ink font-semibold tracking-tight text-ink ${className ?? ""}`}
    >
      {monogramOf(name)}
    </span>
  );
}
