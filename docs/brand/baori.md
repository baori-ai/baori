# The Baori brand

A baori is a stepwell: steps that lead people down to something powerful and essential. Baori gives developers understandable steps to reach the power of AI. Every step stays in plain sight, so a person can follow the way down and trust what comes back up.

Every visual value in any Baori UI comes from the tokens. `packages/view/src/tokens.css` is the single source, and this page is its record: changing the brand is changing those two files. `test/brand-tokens.test.ts` compares every color, data class, duration, easing, type size, space and radius in the tables below with `tokens.css`, and fails when one differs or has no row. The fonts, weights, line heights and borders are not compared. `packages/view/public/brand.html` shows all of it in a browser. This page belongs to [the living view module](../modules/living-view/index/summary.md).

## Colors

| Name      | Hex     | Role                    |
| --------- | ------- | ----------------------- |
| well      | #0B1418 | dark canvas             |
| sandstone | #EDE6D9 | warm brand color        |
| water     | #19C2B8 | accent and motion       |
| marigold  | #F2A33C | attention and approvals |
| sindoor   | #E5493D | danger and untrusted    |

The palette is these five. Not every other color is derived from them: the tables below say which ones hold their own hexes. Two data classes hold their own hexes outside the palette: `public` is a warm grey near sandstone's hue, not a mix of palette colors, and `secret` is a purple with no palette hue, by the owner's ruling on 6 November 2026. `internal` and `personal` use water and marigold.

In the dark theme accent and attention words use the exact colors, which measure 8.38 and 8.94 to 1 on well. Since 4 December 2026 dark danger is the lighter `--color-sindoor-bright` #EC5A4E, 5.44 to 1 on well, because the exact sindoor measured 4.51 to 1 on a card (P4-17). In the light theme the exact colors stay for large areas, because they do not reach 4.5 to 1 on a light canvas, and words and controls use darker shades. Since 7 November 2026 attention in the light theme is amber #B45309 in place of marigold-deep, which stays in the palette:

| Token                   | Hex     | On sandstone | On the light canvas #F7F9F9 | Accepted by the owner |
| ----------------------- | ------- | ------------ | --------------------------- | --------------------- |
| `--color-water-deep`    | #127370 | 4.56 to 1    | 5.35 to 1                   | 6 November 2026       |
| `--color-marigold-deep` | #85602B | 4.57 to 1    | 5.36 to 1                   | 6 November 2026       |
| `--color-sindoor-deep`  | #B73E35 | 4.51 to 1    | 5.29 to 1                   | 6 November 2026       |

The dark theme has one lighter shade, for danger words:

| Token                    | Hex     | On well   | On the dark surface #0E1A1F | Ruled           |
| ------------------------ | ------- | --------- | --------------------------- | --------------- |
| `--color-sindoor-bright` | #EC5A4E | 5.44 to 1 | 5.18 to 1                   | 4 December 2026 |

Semantic tokens follow the computer's setting through `color-scheme` and `light-dark()`: background, surface, text, muted, accent, attention, danger and focus. Each is written once. The focus color reaches 3 to 1 or more on its canvas in each theme; water alone does not on sandstone, at 1.79 to 1.

On 7 November 2026 the owner moved the light theme from sandstone to a neutral palette, near-white cool greys with white cards, as part of [the journey design](../design/living-view-journey/tokens.md). Sandstone stays one of the five; it is no longer the light canvas. The dark theme did not change.

These semantic colors hold their own hexes in at least one theme. The owner accepted surface and muted on 6 November 2026, and the light values below with the three surfaces of the journey on 7 November 2026:

| Token                    | Light   | Dark     |
| ------------------------ | ------- | -------- |
| `--color-background`     | #F7F9F9 | well     |
| `--color-surface`        | #FFFFFF | #0E1A1F  |
| `--color-surface-raised` | #FFFFFF | #13232A  |
| `--color-stage`          | #F1F4F4 | #08100F  |
| `--color-line`           | #DCE2E3 | #27383F  |
| `--color-muted`          | #55606A | #A8B2AF  |
| `--color-attention`      | #B45309 | marigold |

The stage, the area a story plays on, is one step deeper than the page, and a step's raised face one step lighter, so the journey stands up without new colors. Lines between steps use `--color-line` until they have run.

Text contrast, measured on 7 November 2026 with the WCAG formula (`test/brand-tokens.test.ts` and `packages/view/test/contrast.test.ts` hold the pairs):

| Theme | Canvas         | text  | muted | accent | attention | danger |
| ----- | -------------- | ----- | ----- | ------ | --------- | ------ |
| light | background     | 17.63 | 6.08  | 5.35   | 4.75      | 5.29   |
| light | surface        | 18.63 | 6.43  | 5.66   | 5.02      | 5.59   |
| light | stage          | 16.84 | 5.81  | 5.11   | 4.54      | 5.06   |
| light | surface-raised | 18.63 | 6.43  | 5.66   | 5.02      | 5.59   |
| dark  | background     | 15.01 | 8.56  | 8.38   | 8.94      | 5.44   |
| dark  | surface        | 14.27 | 8.14  | 7.97   | 8.50      | 5.18   |
| dark  | stage          | 15.51 | 8.84  | 8.66   | 9.24      | 5.63   |
| dark  | surface-raised | 13.00 | 7.42  | 7.26   | 7.74      | 4.72   |

Danger on a raised face in the dark theme is 4.72 to 1 since 4 December 2026, so a danger word may sit there as small text.

Status colors are settled on the [design system page](../instructions/design-system/README.md): failed and parked use the attention color, and an unknown outcome is never red.

## Data classes and the untrusted marker

Each class has its own color and always carries its word and a shape, so color is never the only signal. Secret is not red, so it never reads as danger. The owner accepted all four on 6 November 2026.

| Class      | Light      | Dark     | Shape       |
| ---------- | ---------- | -------- | ----------- |
| `public`   | #5F5A50    | #B8B0A2  | open circle |
| `internal` | water-deep | water    | half circle |
| `personal` | #B45309    | marigold | full circle |
| `secret`   | #6B46A8    | #B79CF0  | diamond     |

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

| Duration | Value  |
| -------- | ------ |
| fast     | 120ms  |
| normal   | 240ms  |
| slow     | 480ms  |
| travel   | 900ms  |
| rest     | 2500ms |
| camera   | 900ms  |
| breath   | 1800ms |
| settle   | 700ms  |
| land     | 260ms  |
| ripple   | 480ms  |
| level    | 240ms  |
| pour     | 420ms  |
| stamp    | 420ms  |
| fill     | 2400ms |

| Easing            | Value                          |
| ----------------- | ------------------------------ |
| `--ease-standard` | cubic-bezier(0.2, 0, 0, 1)     |
| `--ease-enter`    | cubic-bezier(0, 0, 0.2, 1)     |
| `--ease-exit`     | cubic-bezier(0.4, 0, 1, 1)     |
| `--ease-drop`     | cubic-bezier(0.45, 0, 0.2, 1)  |
| `--ease-land`     | cubic-bezier(0.3, 1.4, 0.5, 1) |

The durations are the owner's. The owner accepted the easings on 6 November 2026, and camera and `--ease-drop` on 7 November 2026: the camera glides from step to step in the time the dot travels, slow in and slow out.

## The Filling Dot

The dot that carries the ticket through a story reads these at runtime, because the story clock drives it. The owner accepted them on 7 November 2026 with [the journey design](../design/living-view-journey/tokens.md). The durations above from breath to pour are the dot's too.

| Token                   | Value | What it is for                                               |
| ----------------------- | ----- | ------------------------------------------------------------ |
| `--drop-core`           | 14px  | The dot at camera scale 1                                    |
| `--drop-counter-scale`  | 0.65  | It scales by camera to the minus 0.65, so it stays small     |
| `--drop-min-onscreen`   | 17    | Its box never shows under 17 px                              |
| `--drop-grow-step`      | 0.04  | It grows a little with every stamp the ticket gathers        |
| `--drop-grow-max`       | 1.3   | Up to 1.3 times                                              |
| `--drop-stretch-max`    | 0.3   | Stretch along its heading at full speed                      |
| `--drop-rest`           | 21    | It rests this far before a step, on the line                 |
| `--drop-twin`           | 0.8   | Each twin at a split                                         |
| `--drop-inside`         | 0.75  | The dot inside a sub-agent                                   |
| `--drop-breath`         | 0.05  | How much it swells on a breath while it rests                |
| `--drop-slosh`          | 9     | Degrees the water leans back at full speed                   |
| `--drop-ring-wait`      | 2     | The hollow ring around the dot while a person decides        |
| `--drop-ring-untrusted` | 2.2   | The still dashed sindoor ring once untrusted text has landed |

While a person decides the ring breathes once every `--duration-wait-breathe` and closes in over `--duration-wait-close` when they approve. A stamp lands on the approval card over `--duration-stamp` with `--ease-land`, a small overshoot. At the end of a completed run the well fills from the bottom over `--duration-fill`.

| Token                     | Value  |
| ------------------------- | ------ |
| `--duration-wait-breathe` | 2400ms |
| `--duration-wait-close`   | 240ms  |

## Presenter mode

In presenter mode a story fills the screen at 16:9, centred on black, and its player bar fades out after `--duration-idle` with no mouse or key. The owner accepted both with [the journey design](../design/living-view-journey/README.md#presenter-mode) on 7 November 2026: "16:9 letterboxed on black", the bar "fading out after two seconds without the mouse".

| Token               | Value   |
| ------------------- | ------- |
| `--color-letterbox` | #000000 |
| `--duration-idle`   | 2000ms  |

## Elevation

| Shadow | Light                                   | Dark                 | What it is for             |
| ------ | --------------------------------------- | -------------------- | -------------------------- |
| raised | a cool ink, rgb(16 24 40), at 6% and 6% | black at 40% and 45% | every step face of a story |
| lifted | the cool ink at 6% and 14%              | black at 50% and 60% | the step in the spotlight  |

The tokens are `--shadow-raised` and `--shadow-lifted`; their full values are in `tokens.css`.
