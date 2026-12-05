# Where these fonts come from

Plus Jakarta Sans is the one typeface of a Baori UI. The two files are the ones in Baori developer kit 1.0 (the Teal architecture, 12 November 2026), `fonts/` beside `baori-tokens.css`, copied by hand with no install and no dependency added. The SIL Open Font License `plusjakartasans-ofl.txt` sits beside them. Ids and data use the system monospace stack, so no mono file ships.

| Family            | File                   | Weight | License                   | Source                  | SHA-256 of the file                                                |
| ----------------- | ---------------------- | ------ | ------------------------- | ----------------------- | ------------------------------------------------------------------ |
| Plus Jakarta Sans | `jakarta-body.ttf`     | 400    | `plusjakartasans-ofl.txt` | Baori developer kit 1.0 | `48442f39bf8421c992212adcaea382d47afadada4f51cbf2d8d3898c8f3f4c8a` |
| Plus Jakarta Sans | `jakarta-semibold.ttf` | 600    | `plusjakartasans-ofl.txt` | Baori developer kit 1.0 | `7303d8ee6c1fa54947f967caceef38a3762944587482c9e575109d446430c3f7` |

The files ship as TrueType, as the kit gives them. Converting them to woff2 is recorded as tech debt; it is a file swap with the same family name in `src/tokens.css`. These files are static assets, outside the 300KB gzipped limit on built JS and CSS.
