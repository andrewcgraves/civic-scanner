import { INLINE_LINK_CLASS } from "@andrewcgraves/a-theme/recipes";
import Link from "next/link";

export interface BreadcrumbItem {
  label: string;
  href?: string;
}

export function Breadcrumb({ items }: { items: readonly BreadcrumbItem[] }) {
  return (
    <nav aria-label="Breadcrumb">
      <ol className="flex flex-wrap items-center gap-x-2 gap-y-1 t-small text-ink-muted">
        {items.map((item, index) => {
          const last = index === items.length - 1;
          return (
            <li
              key={`${item.label}-${String(index)}`}
              className="flex min-w-0 items-center gap-x-2"
            >
              {last || item.href === undefined ? (
                <span
                  aria-current={last ? "page" : undefined}
                  className="min-w-0 wrap-anywhere"
                >
                  {item.label}
                </span>
              ) : (
                <Link
                  href={item.href}
                  className={`${INLINE_LINK_CLASS} min-w-0 wrap-anywhere`}
                >
                  {item.label}
                </Link>
              )}
              {last ? null : <span aria-hidden="true">/</span>}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
