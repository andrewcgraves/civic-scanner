type Repeated<L extends readonly unknown[], Seen = never> = L extends readonly [
  infer Head,
  ...infer Rest,
]
  ? ([Head] extends [Seen] ? Head : never) | Repeated<Rest, Seen | Head>
  : never;

export function unionMembers<T extends string>() {
  return <const L extends readonly T[]>(
    members: L &
      ([Exclude<T, L[number]>] extends [never]
        ? unknown
        : { missing: Exclude<T, L[number]> }) &
      ([Repeated<L>] extends [never] ? unknown : { repeated: Repeated<L> }),
  ): L => members;
}
