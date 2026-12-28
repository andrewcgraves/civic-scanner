"use client";

import { createContext, useContext, type ReactNode } from "react";

import type { SiteFlagKey } from "./registry";

const FlagsContext = createContext<readonly SiteFlagKey[]>([]);

export function FlagsProvider({
  on,
  children,
}: {
  on: readonly SiteFlagKey[];
  children: ReactNode;
}) {
  return <FlagsContext value={on}>{children}</FlagsContext>;
}

export function useFlag(flag: SiteFlagKey): boolean {
  return useContext(FlagsContext).includes(flag);
}
