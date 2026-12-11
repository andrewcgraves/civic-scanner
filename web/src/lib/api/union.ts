export function unionMembers<T extends string>() {
  return <const L extends readonly T[]>(
    members: L &
      ([Exclude<T, L[number]>] extends [never]
        ? unknown
        : { missing: Exclude<T, L[number]> }),
  ): L => members;
}
