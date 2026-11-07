# The Baori brand

A baori is a stepwell: steps that lead people down to something powerful and essential. Baori gives developers understandable steps to reach the power of AI. Every step stays in plain sight, so a person can follow the way down and trust what comes back up.

Every visual value in any Baori UI comes from the tokens. `packages/view/src/tokens.css` is the single source, and this page is its record: changing the brand is changing those two files. `test/brand-tokens.test.ts` compares every color, data class, duration, easing, type size, space and radius in the tables below with `tokens.css`, and fails when one differs or has no row. The fonts, weights, line heights and borders are not compared. `packages/view/public/brand.html` shows all of it in a browser. This page belongs to [the living view module](../modules/living-view/index/summary.md).

## Colors

| Name      | Hex     | Role                    |
| --------- | ------- | ----------------------- |
| well      | #0B1418 | dark canvas             |
| sandstone | #EDE6D9 | light canvas            |
| water     | #19C2B8 | accent and motion       |
| marigold  | #F2A33C | attention and approvals |
| sindoor   | #E5493D | danger and untrusted    |

The palette is these five. Not every other color is derived from them: the tables below say which ones hold their own hexes. Two data classes hold their own hexes outside the palette: `public` is a warm grey near sandstone's hue, not a mix of palette colors, and `secret` is a purple with no palette hue, by the owner's ruling on 6 November 2026. `internal` and `personal` use water and marigold.

In the dark theme words and controls use the exact colors, which measure 8.38, 8.94 and 4.75 to 1 on well. In the light theme the exact colors stay for large areas, because they do not reach 4.5 to 1 on sandstone, and words and controls use three darker shades:

| Token                   | Hex     | On sandstone | Accepted by the owner |
| ----------------------- | ------- | ------------ | --------------------- |
| `--color-water-deep`    | #127370 | 4.56 to 1    | 6 November 2026       |
| `--color-marigold-deep` | #85602B | 4.57 to 1    | 6 November 2026       |
| `--color-sindoor-deep`  | #B73E35 | 4.51 to 1    | 6 November 2026       |

Semantic tokens follow the computer's setting through `color-scheme` and `light-dark()`: background, surface, text, muted, accent, attention, danger and focus. Each is written once. The focus color reaches 3 to 1 or more on its canvas in each theme; water alone does not on sandstone, at 1.79 to 1.

Two semantic colors hold their own hexes, in both themes. The owner accepted both on 6 November 2026:

| Token             | Light   | Dark    |
| ----------------- | ------- | ------- |
| `--color-surface` | #F6F1E7 | #0E1A1F |
| `--color-muted`   | #535C5C | #A8B2AF |

Status colors are settled on the [design system page](../instructions/design-system/README.md): failed and parked use the attention color, and an unknown outcome is never red.

## Data classes and the untrusted marker

Each class has its own color and always carries its word and a shape, so color is never the only signal. Secret is not red, so it never reads as danger. The owner accepted all four on 6 November 2026.

| Class      | Light         | Dark     | Shape       |
| ---------- | ------------- | -------- | ----------- |
| `public`   | #5F5A50       | #B8B0A2  | open circle |
| `internal` | water-deep    | water    | half circle |
| `personal` | marigold-deep | marigold | full circle |
| `secret`   | #6B46A8       | #B79CF0  | diamond     |

The owner's palette gives sindoor both danger and untrusted, so the untrusted marker keeps the sindoor hue and differs from danger by shape and word: a dashed outline and the word "untrusted", where danger is a solid outline and the word "danger".

## Type

| Role    | Family         | Weights in use |
| ------- | -------------- | -------------- |
| Display | Space Grotesk  | 500, 700       |
| UI      | Inter          | 400, 500, 600  |
| Data    | JetBrains Mono | 400, 500       |

The three families are bundled as variable latin woff2 under `packages/view/public/fonts/`, with their OFL licenses and `SOURCES.md` beside them. No CDN anywhere.

The owner accepted the rest of this section and the next three on 6 November 2026.

| Type scale    | Size      |
| ------------- | --------- |
| `--text-xs`   | 0.75rem   |
| `--text-sm`   | 0.875rem  |
| `--text-base` | 1rem      |
| `--text-lg`   | 1.25rem   |
| `--text-xl`   | 1.5625rem |
| `--text-2xl`  | 1.953rem  |
| `--text-3xl`  | 2.441rem  |
| `--text-4xl`  | 3.052rem  |

## Spacing

| Token       | Size    |
| ----------- | ------- |
| `--space-1` | 0.25rem |
| `--space-2` | 0.5rem  |
| `--space-3` | 0.75rem |
| `--space-4` | 1rem    |
| `--space-5` | 1.5rem  |
| `--space-6` | 2rem    |
| `--space-7` | 3rem    |
| `--space-8` | 4rem    |

## Radii

| Token           | Size    |
| --------------- | ------- |
| `--radius-sm`   | 0.25rem |
| `--radius-md`   | 0.5rem  |
| `--radius-lg`   | 1rem    |
| `--radius-full` | 999px   |

## Motion

| Duration | Value |
| -------- | ----- |
| fast     | 120ms |
| normal   | 240ms |
| slow     | 480ms |
| travel   | 900ms |
| rest     | 2500ms |

| Easing            | Value                      |
| ----------------- | -------------------------- |
| `--ease-standard` | cubic-bezier(0.2, 0, 0, 1) |
| `--ease-enter`    | cubic-bezier(0, 0, 0.2, 1) |
| `--ease-exit`     | cubic-bezier(0.4, 0, 1, 1) |

The durations are the owner's. The owner accepted the easings on 6 November 2026.
