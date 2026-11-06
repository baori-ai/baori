# @baori/view

The living view: it draws an agent's plan and plays its runs. Code draws the screen; AI never does.

For now this package holds the brand only: the tokens, the bundled fonts and a preview page. The view itself arrives in the next change.

## Install

The package is private to this repository for now. Installing at the root links it into every workspace:

```sh
npm install
```

## Example

Open `public/brand.html` in a browser, with no build and no server, to review the brand. To serve it, `packages/view` is the root, never `public/`:

```sh
cd packages/view && python3 -m http.server 8000
```

Then open `http://localhost:8000/public/brand.html`.

## Docs

See [the brand](../../docs/brand/baori.md) and [the living view module](../../docs/modules/living-view/index/summary.md).
