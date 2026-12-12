import {
  HIT_AREA_CLASS,
  TAB_CLASS,
  TAB_LIST_CLASS,
} from "@andrewcgraves/a-theme/recipes";
import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { routes } from "@/lib/routes";

const TAB = `${TAB_CLASS} ${HIT_AREA_CLASS}`;

export type DashboardTab = "overview" | "subscriptions";

function Tab({
  href,
  label,
  current,
}: {
  href: string;
  label: string;
  current: boolean;
}) {
  return (
    <li>
      <Link
        href={href}
        aria-current={current ? "page" : undefined}
        className={TAB}
      >
        {label}
      </Link>
    </li>
  );
}

export function DashboardNav({
  billing,
  subscriptions = false,
  current = "overview",
}: {
  billing: boolean;
  subscriptions?: boolean;
  current?: DashboardTab;
}) {
  return (
    <nav aria-label="Dashboard" className="mb-10 border-b border-border pb-3">
      <ul className={`${TAB_LIST_CLASS} flex-wrap items-center`}>
        <Tab
          href={routes.dashboard}
          label="Overview"
          current={current === "overview"}
        />
        {subscriptions ? (
          <Tab
            href={routes.subscriptions}
            label="Subscriptions"
            current={current === "subscriptions"}
          />
        ) : (
          <li className="flex h-7 items-center gap-2 px-2.5 t-action text-ink-faint">
            Subscriptions <Badge>Soon</Badge>
          </li>
        )}
        {billing ? (
          <li>
            <Link href={routes.billing} className={TAB}>
              Billing
            </Link>
          </li>
        ) : null}
      </ul>
    </nav>
  );
}
