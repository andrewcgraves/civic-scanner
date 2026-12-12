"use client";

import {
  HIT_AREA_CLASS,
  TAB_CLASS,
  TAB_LIST_CLASS,
} from "@andrewcgraves/a-theme/recipes";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { routes } from "@/lib/routes";

const NAV_ITEMS = [{ href: routes.agencies, label: "Agencies" }] as const;

function isCurrent(pathname: string, href: string): boolean {
  return pathname === href || pathname.startsWith(`${href}/`);
}

export function SiteNav() {
  const pathname = usePathname();
  return (
    <nav aria-label="Primary">
      <ul className={TAB_LIST_CLASS}>
        {NAV_ITEMS.map((item) => {
          const current = isCurrent(pathname, item.href);
          return (
            <li key={item.href}>
              <Link
                href={item.href}
                aria-current={current ? "page" : undefined}
                className={`${TAB_CLASS} ${HIT_AREA_CLASS}`}
              >
                {item.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
