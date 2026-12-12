# Agency logo sources

Each mark in `marks.ts` is traced from the agency's own published logo artwork, fetched from the agency's website on 2026-12-12, and reduced to one tone that renders in `currentColor`. Shapes keep the official geometry. Colours become either ink or a cut-out, the result is flattened into one path, and no shape is redrawn. The logos belong to their agencies and only identify them here.

| Slug        | Source file                                                                           | What was kept                                                                                      | One-tone treatment                                                            |
| ----------- | ------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| `la-metro`  | https://www.metro.net/wp-content/uploads/2026/04/icon-metro-logo-horizontal-white.svg | The "M" roundel, without the "Metro" wordmark                                                      | Disc in ink, "M" cut out                                                      |
| `metrolink` | https://metrolinktrains.com/Static/img/dist/metrolink-text-logo.svg                   | The "O" ring from the wordmark, which is also Metrolink's favicon                                  | Both arcs in ink                                                              |
| `octa`      | https://www.octa.net/dist/images/octa-logo.svg                                        | The whole logo                                                                                     | Already one colour                                                            |
| `rctc`      | https://www.rctc.org/wp-content/uploads/2023/10/RCTC_Logo_Color.svg                   | The triangle and "RCTC" roundel, without the "Riverside County Transportation Commission" wordmark | Triangle and disc in ink, a thin cut-out ring separates them, letters cut out |
| `sbcta`     | https://www.gosbcta.com/wp-content/uploads/2019/07/logo.svg                           | The "sb" ring symbol, without the "cta" wordmark                                                   | All rings and letters in ink                                                  |
| `vctc`      | Inline SVG in the header of https://www.goventura.org                                 | The whole logo                                                                                     | Navy and yellow in ink, light-blue ring and white letters cut out             |

An agency without a mark here gets a neutral monogram of its initials (`agency-monogram.tsx`).
