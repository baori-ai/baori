# The Baori brand

A baori is a stepwell: steps that lead people down to something powerful and essential. Baori gives developers understandable steps to reach the power of AI. Every step stays in plain sight, so a person can follow the way down and trust what comes back up.

The source of the brand is **Baori developer kit 1.0**, the Teal architecture the owner selected on 12 November 2026: its `baori-tokens.css`, `baori-design-system.md`, `fonts/`, `logos/` and `contrast-checks.json`. On 4 December 2026 the owner ruled that the kit wins over the earlier palette of this page (well, sandstone, water, marigold and sindoor), which is gone.

Every visual value in any Baori UI comes from the tokens. `packages/tokens/src/tokens.css` holds the kit values under the semantic names the view uses, and this page is its record: changing the brand is changing those two files. `test/brand-tokens.test.ts` compares every color, data class, duration, easing, type size, space and radius in the tables below with `tokens.css`, and fails when one differs or has no row. The fonts, weights, line heights and borders are not compared. `packages/view/public/brand.html` shows all of it in a browser. This page belongs to [the living view module](../modules/living-view/index/summary.md).

## Colors

Each color is written once with `light-dark()`, so it follows the computer's setting through `color-scheme`. A person can pin Light or Dark on the view's Settings page: the pin sets `data-theme` on the root, and the theme sheets of `@baori/tokens` set `color-scheme` there, so a pinned theme wins in either direction.

These are the kit 1.0 roles and the semantic tokens that carry them:

| Token                    | Light   | Dark    | Kit role                   |
| ------------------------ | ------- | ------- | -------------------------- |
| `--color-background`     | #FCFDFD | #0C171C | canvas                     |
| `--color-surface`        | #FFFFFF | #112128 | surface                    |
| `--color-surface-2`      | #F0F5F5 | #152930 | surface-secondary, sidebar |
| `--color-line`           | #D9E3E5 | #2C424C | border                     |
| `--color-control`        | #70838A | #7896A3 | control-border             |
| `--color-text`           | #15272D | #E9F2F3 | ink                        |
| `--color-muted`          | #536870 | #A2B6BF | muted                      |
| `--color-accent`         | #114B5F | #96DFDF | primary, link and focus    |
| `--color-on-accent`      | #FFFFFF | #0D303B | on-primary                 |
| `--color-selected`       | #E3F1F1 | #193C44 | selected                   |
| `--color-success`        | #286047 | #A5D7B5 | success                    |
| `--color-attention`      | #845113 | #E6C08D | warning                    |
| `--color-danger`         | #B0132B | #FF9CAB | error                      |
| `--color-success-tint`   | #E4F0E9 | #1D3229 | success tint               |
| `--color-attention-tint` | #F6EDE1 | #2E2A22 | warning tint               |
| `--color-danger-tint`    | #F8E5E8 | #33202A | error tint                 |
| `--color-logo`           | #114B5F | #FFFFFF | logo                       |

Four semantic tokens point at a role above rather than holding their own hexes: `--color-surface-raised` is the surface, `--color-stage` is surface-secondary, `--color-focus` is the accent, and `--color-untrusted` is the warning color.

| Token               | Value   |
| ------------------- | ------- |
| `--color-letterbox` | #000000 |

Text contrast, measured with the WCAG formula (`packages/tokens/test/contrast.test.ts`, `test/brand-tokens.test.ts` and `packages/view/test/contrast.test.ts` hold the pairs). Every pair reaches 4.5 to 1:

| Theme | Canvas     | text  | muted | accent | attention | danger | success |
| ----- | ---------- | ----- | ----- | ------ | --------- | ------ | ------- |
| light | background | 15.15 | 5.75  | 9.39   | 6.51      | 6.93   | 7.22    |
| light | surface    | 15.44 | 5.86  | 9.56   | 6.63      | 7.06   | 7.36    |
| light | surface-2  | 14.03 | 5.33  | 8.69   | 6.03      | 6.42   | 6.69    |
| light | selected   | 13.32 | 5.06  | 8.25   | 5.72      | 6.09   | 6.35    |
| dark  | background | 15.98 | 8.64  | 12.05  | 10.64     | 9.17   | 11.24   |
| dark  | surface    | 14.51 | 7.85  | 10.94  | 9.66      | 8.33   | 10.21   |
| dark  | surface-2  | 13.26 | 7.17  | 10.00  | 8.83      | 7.61   | 9.33    |
| dark  | selected   | 10.42 | 5.63  | 7.86   | 6.94      | 5.98   | 7.33    |

Controls, the focus ring, theme card borders and the dashed untrusted border reach 3 to 1 or more on the background and the surface in both themes: the control border measures 3.89 and 3.96 to 1 in the light theme and 5.79 and 5.26 to 1 in the dark one.

Status colors are settled on the [design system page](../instructions/design-system/README.md): failed and parked use the attention color, and an unknown outcome is never red. Red, the danger color, means danger or an error and nothing else.

The 4 December 2026 ruling (P4-17) that danger words in the dark theme reach 4.5 to 1 on a card, which brought in `--color-sindoor-bright`, still holds: kit 1.0's dark danger #FF9CAB measures 8.33 to 1 on the surface and 5.98 to 1 on selected, so the extra shade is gone with the old palette.

## Data classes and the untrusted marker

By the owner's ruling of 4 December 2026 the four data classes are teal tints with the class word on them, and no purple. Each tint is a step deeper than the one before, so the four differ from each other and from danger, and the class word in ink reaches 11.14 to 1 or more in the light theme and 6.97 to 1 or more in the dark one. The word is always there, so color is never the only signal.

| Token                   | Light   | Dark    |
| ----------------------- | ------- | ------- |
| `--color-data-public`   | #EDF3F3 | #182E35 |
| `--color-data-internal` | #E3F1F1 | #193C44 |
| `--color-data-personal` | #D3EAEA | #1E4A52 |
| `--color-data-secret`   | #C2E1E1 | #255861 |

By the owner's ruling of 4 December 2026 untrusted text is marked by a dashed border, an alert mark and the word Untrusted, all in the warning color and never red. Danger keeps a solid border and the word danger.

## Type

| Role    | Family               | Weights in use |
| ------- | -------------------- | -------------- |
| Display | Plus Jakarta Sans    | 600            |
| UI      | Plus Jakarta Sans    | 400, 600       |
| Data    | the system monospace | 400, 600       |

Plus Jakarta Sans is the one typeface, shipped as the kit's two TrueType files (`jakarta-body.ttf` for 400 and `jakarta-semibold.ttf` for 600) under `packages/view/public/fonts/`, with its OFL license and `SOURCES.md` beside them. Ids and data use `ui-monospace`, so no mono file ships. No CDN anywhere. Converting the two files to woff2 is recorded as tech debt.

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

The kit's 4 px foundation:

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

Controls and panels have 8 px corners, as the kit asks.

| Token           | Size   |
| --------------- | ------ |
| `--radius-sm`   | 0.5rem |
| `--radius-md`   | 0.5rem |
| `--radius-lg`   | 1rem   |
| `--radius-full` | 999px  |

## Motion

The kit keeps the living view's timings, so they did not change.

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

The durations are the owner's. The owner accepted the easings on 6 November 2026, and camera and `--ease-drop` on 7 November 2026: the camera glides from step to step in the time the dot travels, slow in and slow out. Reduced motion is one root attribute, `data-motion="reduced"`, set from the person's Movement choice or, when they chose Like my computer, from the computer's setting; every motion rule keys off it.

## The Filling Dot

The dot that carries the ticket through a story reads these at runtime, because the story clock drives it. The owner accepted them on 7 November 2026 with [the journey design](../design/living-view-journey/tokens.md). The durations above from breath to pour are the dot's too.

| Token                   | Value | What it is for                                               |
| ----------------------- | ----- | ------------------------------------------------------------ |
| `--drop-core`           | 14px  | The dot at camera scale 1                                    |
| `--drop-counter-scale`  | 0.65  | It scales by camera to the minus 0.65, so it stays small     |
| `--drop-min-onscreen`   | 30    | Bao's box never shows under 30 px, so he stays readable      |
| `--drop-grow-step`      | 0.04  | It grows a little with every stamp the ticket gathers        |
| `--drop-grow-max`       | 1.3   | Up to 1.3 times                                              |
| `--drop-stretch-max`    | 0.3   | Stretch along its heading at full speed                      |
| `--drop-rest`           | 21    | It rests this far before a step, on the line                 |
| `--drop-twin`           | 0.8   | Each twin at a split                                         |
| `--drop-inside`         | 0.75  | The dot inside a sub-agent                                   |
| `--drop-breath`         | 0.05  | How much it swells on a breath while it rests                |
| `--drop-slosh`          | 9     | Degrees the water leans back at full speed                   |
| `--drop-ring-wait`      | 2     | The hollow ring around the dot while a person decides        |
| `--drop-ring-untrusted` | 2.2   | The still dashed warning ring once untrusted text has landed |

While a person decides the ring breathes once every `--duration-wait-breathe` and closes in over `--duration-wait-close` when they approve. A stamp lands on the approval card over `--duration-stamp` with `--ease-land`, a small overshoot. At the end of a completed run the well fills from the bottom over `--duration-fill`.

| Token                     | Value  |
| ------------------------- | ------ |
| `--duration-wait-breathe` | 2400ms |
| `--duration-wait-close`   | 240ms  |

Bao walks the plan in place of the dot since the redesign, with fixed gestures. `packages/tokens/src/tokens.css` holds how long each takes, and reduced motion keeps him still:

| Token                    | Value  |
| ------------------------ | ------ |
| `--duration-bao-trot`    | 300ms  |
| `--duration-bao-settle`  | 320ms  |
| `--duration-bao-stretch` | 700ms  |
| `--duration-bao-hop`     | 600ms  |
| `--duration-bao-wag`     | 900ms  |
| `--duration-bao-eyes`    | 540ms  |
| `--duration-bao-z`       | 1300ms |

## Presenter mode

In presenter mode a story fills the screen at 16:9, centred on black, and its player bar fades out after `--duration-idle` with no mouse or key. The owner accepted both with [the journey design](../design/living-view-journey/README.md#presenter-mode) on 7 November 2026: "16:9 letterboxed on black", the bar "fading out after two seconds without the mouse".

| Token             | Value  |
| ----------------- | ------ |
| `--duration-idle` | 2000ms |

## Elevation

| Shadow | Light                                   | Dark                 | What it is for             |
| ------ | --------------------------------------- | -------------------- | -------------------------- |
| raised | a cool ink, rgb(16 24 40), at 6% and 6% | black at 40% and 45% | every step face of a story |
| lifted | the cool ink at 6% and 14%              | black at 50% and 60% | the step in the spotlight  |
| float  | rgb(24 27 32) at 16%, the kit's float   | black at 36%         | menus and dialogs          |

The tokens are `--shadow-raised`, `--shadow-lifted` and `--shadow-float`; their full values are in `tokens.css`.

## The mark

The Baori A1 agent-core mark from the kit's `logos/` is used unchanged: four outer terraces and two inner brackets around the agent centre. The console's sidebar draws it in `--color-logo` beside the word Baori.

## The pages of a customer's server

The pages the connector serves on a customer's own server wear the same brand: adding a passkey, Go live, the other confirmations, the viewing link, the comparison and the set-up page. The connector holds byte copies of `packages/tokens/src/tokens.css`, the two Plus Jakarta Sans files and their licence in `runtime/internal/egret/pages/`, and serves them itself, so a page asks no other host for anything. Every colour, space, size and border of their stylesheets is a token with no fallback, in light and dark by the setting of the computer.

The shell shows the A1 mark in `--color-logo` beside the word Baori, with the same paths as the lockup of the view. After a change to the tokens, the fonts or the mark, run `go generate ./internal/egret/pages` in `runtime` for the copies, and change the mark in `layout.html` by hand. `pages_test.go` fails while a copy or the mark differs from its source.

The mail confirm pages of the guard have a shell of their own and are not part of this.
