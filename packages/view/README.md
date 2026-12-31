# @baori/view

The living view: it draws an agent's plan and plays its runs. Code draws the screen; AI never does.

It holds the view, a Vite, React and TypeScript single-page app built to `static/`, and the brand: the tokens, the bundled fonts and a preview page.

## Install

The view comes with `npm install baori`, which depends on it. Each Baori release from 0.2.0 on publishes it to npm, at the version of that release. Inside this repository, installing at the root links it into every workspace:

```sh
npm install
```

## Build and test

```sh
npm run build --workspace packages/view
npx playwright install chromium
npm test --workspace packages/view
```

`baori dev` serves the built bundle and prints its link first. On the demo, each Play refunds a fresh order from the four samples. A fifth in one `baori dev` fails at the refund, from the guard's unique rule, and its failure line says that removing `storage/baori.db` resets it, as the claim outlives a restart.

## Example

Open `public/brand.html` in a browser, with no build and no server, to review the brand. To serve it, `packages/view` is the root, never `public/`:

```sh
cd packages/view && python3 -m http.server 8000
```

Then open `http://localhost:8000/public/brand.html`.

## Docs

See [the brand](../../docs/brand/baori.md) and [the living view module](../../docs/modules/living-view/index/summary.md).
