# @baori/tokens

Every visual value of a Baori UI, from Baori developer kit 1.0 (the Teal architecture): the semantic colours,
type, space, radius, motion and shadows, as CSS custom properties on `:root`.

From 0.2.0, its first release on npm, the kit roles replace the old palette: `--color-well`, `--color-sandstone`, `--color-water`,
`--color-marigold`, `--color-sindoor` and the `-deep` shades are removed. Use the semantic names; the kit adds
`--color-surface-2`, `--color-control`, `--color-on-accent`, `--color-selected`, `--color-success`, the three status
tints and `--color-logo`. The type is Plus Jakarta Sans with the system monospace.

```css
@import '@baori/tokens/tokens.css';
```

## Two themes

Each semantic colour is written once with `light-dark()`, so the theme follows `color-scheme`: the reader's system
setting by default. Two theme files pin one theme:

- `@baori/tokens/themes/light.css`: `:root[data-theme='light']` or the class `baori-theme-light`.
- `@baori/tokens/themes/dark.css`: `:root[data-theme='dark']` or the class `baori-theme-dark`.

Every text colour reaches 4.5 to 1 on the background and the surface in both themes; `test/contrast.test.ts` holds
that.

## Pinning a theme from code

```ts
import { themePin } from '@baori/tokens'

const dark = themePin('dark') // sheet, the data-theme attribute and value, and the class
```

## Getting it

Each Baori release from 0.2.0 on publishes the package to npm, at the version of that release:

```sh
npm install @baori/tokens
```

It also ships as a versioned tarball beside `@baori/contract` and `@baori/view` on the git tag `contract-v<version>`,
pinned by version and sha256 in `pins.json` (`npm run contract:pack`). A system that pins the contract installs that
tarball.

The brand values are recorded in [the brand page](../../docs/brand/baori.md).
