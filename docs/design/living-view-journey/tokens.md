# New tokens

Since the console redesign (kit 1.0 Teal) the palette below is history: the brand doc holds the current colours, and the old names (sandstone, marigold, sindoor) are no longer tokens.

Additions to the brand, accepted on 7 November 2026, in the shape of the tables in [the brand doc](../../brand/baori.md). `test/brand-tokens.test.ts` holds `packages/view/src/tokens.css` and the brand doc equal, so each value lands in both, in the same change, when the build first uses it. Landed so far: `--duration-travel` and `--duration-rest` with slice 1; `--duration-camera`, `--ease-drop`, the elevation and surface tokens and the neutral light palette with slice 2; the Filling Dot's sizes and its durations from breath to pour with slice 3. the waiting ring, the stamp and `--ease-land` with slice 4. `--duration-fill` with slice 5. `--duration-idle` and `--color-letterbox` with slice 7, below. `--drop-ring-untrusted` with slice 8. In the proof of concept they sit at the bottom of its `src/tokens.css` under "Proposals".

## Durations

`--duration-travel` and `--duration-rest` are now in `packages/view/src/tokens.css` and the brand doc, landed with slice 1.

| Token               | Value  | What it is for                                                                              |
| ------------------- | ------ | ------------------------------------------------------------------------------------------- |
| `--duration-travel` | 900ms  | The drop flowing from one step to the next, and the camera following it                     |
| `--duration-rest`   | 2500ms | How long the story rests on a step at normal pace                                           |
| `--duration-camera` | 900ms  | The camera gliding to the next frame (equal to travel, so the camera arrives with the drop) |
| `--duration-stamp`  | 420ms  | A stamp landing on the ticket                                                               |
| `--duration-fill`   | 2400ms | The well filling at the end                                                                 |

The decision hold (9 s at normal pace) and the pace table (slow, normal, fast) are story settings, not tokens: see [beat-model.md](beat-model.md#timing).

## The Filling Dot

The proof of concept's `src/ui/FillingDrop.tsx` reads these at runtime, because the dot is driven by the story clock. Bao replaced the dot in the console redesign; the view still reads these for the routes he walks and his place on them, with his own gesture times in the `--duration-bao-*` tokens and his size in `--bao-scale` in `packages/view/src/tokens.css`.

| Token                                        | Value          | What it is for                                                                        |
| -------------------------------------------- | -------------- | ------------------------------------------------------------------------------------- |
| `--drop-core`                                | 14px           | The dot at camera scale 1                                                             |
| `--drop-counter-scale`                       | 0.65           | The dot scales by camera^-0.65, so it stays small in close-ups                        |
| `--drop-min-onscreen`                        | 17             | Its box never shows under 17 px (the dot itself stays at least 12 px)                 |
| `--drop-grow-step` / `--drop-grow-max`       | 0.04 / 1.3     | It grows a little with every fact gathered, up to 1.3×                                |
| `--drop-stretch-max`                         | 0.3            | Stretch along its heading at full speed                                               |
| `--drop-rest`                                | 21             | It rests this far before a step, beside the box                                       |
| `--drop-twin` / `--drop-inside`              | 0.8 / 0.75     | Twins at a split; the dot inside a sub-agent                                          |
| `--drop-ring-wait` / `--drop-ring-untrusted` | 2 / 2.2 × core | The waiting ring; the still dashed untrusted ring                                     |
| `--drop-breath` / `--duration-breath`        | 0.05 / 1800ms  | Alive: a slow breath while it rests (on the story clock, so it pauses with the story) |
| `--drop-slosh` / `--duration-settle`         | 9° / 700ms     | The water leans back while moving and wobbles still after landing                     |
| `--duration-land`                            | 260ms          | Landing squash                                                                        |
| `--duration-ripple`                          | 480ms          | Thin ripple ring, core size to 2.2×                                                   |
| `--duration-level`                           | 240ms          | The level rising one step                                                             |
| `--duration-wait-breathe`                    | 2400ms         | The waiting ring, one breath                                                          |
| `--duration-wait-close`                      | 240ms          | The waiting ring closing after an approval; a badge popping in                        |
| `--duration-pour`                            | 420ms          | The dot pouring itself into the well                                                  |

## Easings

| Token         | Value                            | What it is for                                                                                                                                            |
| ------------- | -------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--ease-drop` | `cubic-bezier(0.45, 0, 0.2, 1)`  | Slow in and slow out along a line. The proof of concept computes the same curve in script (`ease` in `Stage.tsx`) because the drop is driven by the clock |
| `--ease-land` | `cubic-bezier(0.3, 1.4, 0.5, 1)` | A small overshoot when something lands: the approval card rising, a stamp, the gate lifting                                                               |

## Elevation and surfaces

| Token                    | Light                                     | Dark                 | What it is for                                             |
| ------------------------ | ----------------------------------------- | -------------------- | ---------------------------------------------------------- |
| `--shadow-raised`        | soft two-layer shadow, well at 8% and 10% | black at 40% and 45% | Every step box, the ticket, the pills                      |
| `--shadow-lifted`        | well at 10% and 18%                       | black at 50% and 60% | The step in the spotlight, the approval card, the receipt  |
| `--color-surface-raised` | `#FFFFFF`                                 | `#13232A`            | The face of a step, a card                                 |
| `--color-line`           | `#DCE2E3`                                 | `#27383F`            | The lines between steps, borders                           |
| `--color-stage`          | `#F1F4F4`                                 | `#08100F`            | The stage behind the journey, a shade deeper than the page |

The stage is one step deeper than the page and the boxes one step lighter, so the journey stands up without new colours. The light shadows use a cool ink (`rgb(16 24 40)` at 6% and 14%) in place of well.

## The player

Two tokens the design names in words, "letterboxed on black" and "fading out after two seconds without the mouse", landed with slice 7.

| Token               | Value                    | What it is for                                                            |
| ------------------- | ------------------------ | ------------------------------------------------------------------------- |
| `--color-letterbox` | `#000000` in both themes | Around the 16:9 stage in presenter mode                                   |
| `--duration-idle`   | 2000ms                   | No mouse or key for this long in presenter mode, and the player bar fades |

## The neutral light palette

Accepted on 7 November 2026 at the owner's request: the light theme moves from sandstone to near-white cool greys, "more corporate and trustworthy". The dark theme does not change. Sandstone stays one of the five brand colours; it stops being the light canvas.

| Token                   | Light today             | Light from now  | What it is for                      |
| ----------------------- | ----------------------- | --------------- | ----------------------------------- |
| `--color-background`    | sandstone `#EDE6D9`     | `#F7F9F9`       | The page                            |
| `--color-surface`       | `#F6F1E7`               | `#FFFFFF`       | Panels and cards                    |
| `--color-muted`         | `#535C5C`               | `#55606A`       | Secondary words                     |
| `--color-attention`     | marigold-deep `#85602B` | amber `#B45309` | Waiting, failed, stopped, approvals |
| `--color-data-personal` | marigold-deep `#85602B` | amber `#B45309` | The personal data class             |

The models are GitHub Primer (`#F6F8FA`), Stripe (`#F6F9FC`), Atlassian (`#F7F8F9`) and IBM Carbon (`#F4F4F4`). Every contrast pair the brand test checks has to be measured again on the new canvas when these land, and the brand doc's contrast table with them.

Where the proof of concept had sandstone values for the three surface tokens above, before the palette change: `#FFFCF6`, `#CFC5B4` and `#E6DECF`. They are kept only as the "sandstone" switch of the proof of concept.
