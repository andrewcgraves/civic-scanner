import type { CSSProperties } from "react";

export function Slider({
  label,
  value,
  max,
  valueText,
  onChange,
  className = "",
}: {
  label: string;
  value: number;
  max: number;
  valueText: string;
  onChange: (value: number) => void;
  className?: string | undefined;
}) {
  const fill = max > 0 ? Math.min((value / max) * 100, 100) : 0;
  return (
    <input
      type="range"
      aria-label={label}
      aria-valuetext={valueText}
      min={0}
      max={max}
      value={value}
      onChange={(event) => {
        onChange(event.target.valueAsNumber);
      }}
      style={{ "--slider-fill": `${fill}%` } as CSSProperties}
      className={`slider ${className}`}
    />
  );
}
