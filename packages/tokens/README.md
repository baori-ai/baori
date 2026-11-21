# @baori/tokens

Every visual value of a Baori UI: the five palette colours, the semantic colours, type, space, radius, motion and
shadows, as CSS custom properties on `:root`.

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

The package is not on the public npm registry. It ships as a versioned tarball beside `@baori/contract` and
`@baori/view` on the git tag `contract-v<version>`, pinned by version and sha256 in `pins.json`
(`npm run contract:pack`). Install the tarball of the pinned version:

```sh
npm install ./baori-tokens-0.1.0.tgz
```

The brand values are recorded in [the brand page](../../docs/brand/baori.md).
