"use client";

import {
  CARD_CLASS,
  HIT_AREA_CLASS,
  TAB_CLASS,
} from "@andrewcgraves/a-theme/recipes";
import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useId, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { signOutAction } from "@/lib/auth/actions";
import { loadSessionState } from "@/lib/auth/load-session";
import type { SessionState } from "@/lib/auth/session-state";
import { useFlag } from "@/lib/flags/client";
import { routes } from "@/lib/routes";

const NAV_ITEM = `${TAB_CLASS} ${HIT_AREA_CLASS}`;

const MENU_ITEM =
  "t-action block px-3.5 py-2 text-ink hover:bg-surface focus-visible:bg-surface pointer-coarse:py-3";

function SignedInMenu({
  email,
  admin,
}: {
  email: string | null;
  admin: boolean;
}) {
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const dashboardRef = useRef<HTMLAnchorElement>(null);
  const menuId = useId();
  const billing = useFlag("billing");

  useEffect(() => {
    if (!open) {
      return;
    }
    dashboardRef.current?.focus();
    function closeOnOutsidePointer(event: PointerEvent) {
      if (!containerRef.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("pointerdown", closeOnOutsidePointer);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutsidePointer);
    };
  }, [open]);

  const close = () => {
    setOpen(false);
  };

  return (
    <div
      ref={containerRef}
      className="relative min-w-0"
      onBlur={(event) => {
        const next = event.relatedTarget;
        const focusMovedOut =
          next !== null && !containerRef.current?.contains(next);
        if (focusMovedOut || !document.hasFocus()) {
          setOpen(false);
        }
      }}
      onKeyDown={(event) => {
        if (event.key === "Escape" && open) {
          setOpen(false);
          buttonRef.current?.focus();
        }
      }}
    >
      <Button
        ref={buttonRef}
        type="button"
        aria-expanded={open}
        aria-controls={menuId}
        onClick={() => {
          setOpen((wasOpen) => !wasOpen);
        }}
        variant="unstyled"
        className={`${NAV_ITEM} max-w-full gap-1 aria-expanded:bg-surface aria-expanded:text-ink`}
      >
        <span className="max-w-48 min-w-0 truncate sm:max-w-xs">
          {email ?? "Account"}
        </span>
        <svg
          aria-hidden="true"
          viewBox="0 0 20 20"
          fill="currentColor"
          className={`size-4 shrink-0 transition-transform ${open ? "rotate-180" : ""}`}
        >
          <path d="M5.3 7.3a1 1 0 0 1 1.4 0L10 10.6l3.3-3.3a1 1 0 1 1 1.4 1.4l-4 4a1 1 0 0 1-1.4 0l-4-4a1 1 0 0 1 0-1.4Z" />
        </svg>
      </Button>
      <div
        id={menuId}
        hidden={!open}
        className={`${CARD_CLASS} absolute right-0 z-20 mt-2 w-56 max-w-[calc(100vw-2rem)] overflow-hidden py-1 shadow-(--shadow-panel)`}
      >
        <Link
          ref={dashboardRef}
          href={routes.dashboard}
          onClick={close}
          className={MENU_ITEM}
        >
          Dashboard
        </Link>
        {billing ? (
          <Link href={routes.billing} onClick={close} className={MENU_ITEM}>
            Billing
          </Link>
        ) : null}
        {admin ? (
          <Link
            href={routes.agencySubmissions}
            onClick={close}
            className={MENU_ITEM}
          >
            Review agencies
          </Link>
        ) : null}
        <form
          action={signOutAction}
          className="mt-1 border-t border-border pt-1"
        >
          <Button
            type="submit"
            variant="unstyled"
            className={`${MENU_ITEM} w-full text-left`}
          >
            Sign out
          </Button>
        </form>
      </div>
    </div>
  );
}

function SignInLinkWithQuery() {
  const pathname = usePathname();
  const query = useSearchParams().toString();
  return (
    <a
      href={routes.signIn(query === "" ? pathname : `${pathname}?${query}`)}
      className={NAV_ITEM}
    >
      Sign in
    </a>
  );
}

function SignInLink() {
  const pathname = usePathname();
  return (
    <Suspense
      fallback={
        <a href={routes.signIn(pathname)} className={NAV_ITEM}>
          Sign in
        </a>
      }
    >
      <SignInLinkWithQuery />
    </Suspense>
  );
}

export function AccountMenu() {
  const [state, setState] = useState<SessionState | null>(null);

  useEffect(() => {
    let current = true;
    void loadSessionState().then((loaded) => {
      if (current) {
        setState(loaded);
      }
    });
    return () => {
      current = false;
    };
  }, []);

  if (state === null) {
    return null;
  }
  if (!state.signedIn) {
    return <SignInLink />;
  }
  return <SignedInMenu email={state.email} admin={state.role === "admin"} />;
}
