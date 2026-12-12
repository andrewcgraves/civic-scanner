const ARROWS = {
  forward: { glyph: "→", spacing: "ml-1" },
  back: { glyph: "←", spacing: "mr-1" },
  out: { glyph: "↗", spacing: "ml-1" },
} as const;

export function LinkArrow({
  direction = "forward",
}: {
  direction?: keyof typeof ARROWS;
}) {
  const { glyph, spacing } = ARROWS[direction];
  return (
    <span aria-hidden="true" className={`inline-block ${spacing}`}>
      {glyph}
    </span>
  );
}
