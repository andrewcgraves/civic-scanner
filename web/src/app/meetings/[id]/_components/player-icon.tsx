import type { ReactNode } from "react";

function FifteenSeconds({ arrow }: { arrow: string }) {
  return (
    <>
      <path d={arrow} />
      <text
        x="12"
        y="15"
        textAnchor="middle"
        fontSize="7.5"
        fontWeight="600"
        fill="currentColor"
        stroke="none"
      >
        15
      </text>
    </>
  );
}

const SHAPES = {
  play: <path d="M7 5.5v13l11-6.5z" fill="currentColor" stroke="none" />,
  pause: (
    <path
      d="M6.5 5h3.6v14H6.5zM13.9 5h3.6v14h-3.6z"
      fill="currentColor"
      stroke="none"
    />
  ),
  back: <FifteenSeconds arrow="M4 12a8 8 0 1 0 2.4-5.7M4 4v4h4" />,
  forward: <FifteenSeconds arrow="M20 12a8 8 0 1 1-2.4-5.7M20 4v4h-4" />,
  close: <path d="M6 6l12 12M18 6 6 18" />,
  down: <path d="M12 5v13M6.5 12.5 12 18l5.5-5.5" />,
  up: <path d="M12 19V6M6.5 11.5 12 6l5.5 5.5" />,
  open: <path d="m6 15 6-6 6 6" />,
} satisfies Record<string, ReactNode>;

export type PlayerIconName = keyof typeof SHAPES;

export function PlayerIcon({
  name,
  className,
}: {
  name: PlayerIconName;
  className: string;
}) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={`shrink-0 ${className}`}
    >
      {SHAPES[name]}
    </svg>
  );
}
