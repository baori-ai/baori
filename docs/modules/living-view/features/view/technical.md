# The view: technical

`packages/view` is a Vite, React and TypeScript single-page app with no server of its own. It builds to `packages/view/static`, ignored by git, and `baori dev` hands that folder to the guard through the `@baori/view/static/*` export. There is no Vite config file: the build line is `vite build src --outDir ../static --emptyOutDir --target esnext`.

## State Management and data

- `src/state` is pure: no browser API and no React. `reduceRun` folds contract events into `RunState` from handler tables typed so a missing name fails `tsc`. An event at or below the last seq is ignored. `reduceView` holds agents, plans by digest, rows, the selected run, the panel and explain mode. Selectors and the replay schedule are pure too, and the clock is passed in.
- `src/data` is the only place with `fetch` and `EventSource`: `api.ts`, `sse.ts` and the `clock.ts` seam. The page's only writes are `POST /api/runs`, `POST /api/approvals/{id}` and `POST /api/parked/{id}`. It never calls `POST /api/reload` or `POST /api/events`. The routes it uses are on [the API page](api.md).
- `src/hooks` holds `use-room.ts`, which reads the stage inside its padding on a resize only, and `use-camera.ts`, which turns the frame into one CSS transform on `.camera`. The glide is a transition of that transform on `--duration-slow`, instant under reduced motion. Focus aims the frame at the step it lands on, and arrows, wheel and drag pan it.
- `src/hooks` calls `src/data` and dispatches: one two-second poll, paused while the tab is hidden, fetching a plan only when its digest changes, and at most one live stream, for the selected run, closed on `RUN_FINISHED` and `RUN_ERROR`.
- `src/diagram` turns a plan into positions and lines. `layout.ts` is the only importer of `@dagrejs/dagre`. `compose.ts` lays out each group first and composes it as one sized node, `plan-picture.ts` adds the right edge column and the output. `stage/stubs.ts` is pure and needs no layout: with the panel open it takes that same graph, drops the column and hangs each tool or channel in a short stub under its step, a parallel block's under the whole block with one row each, and pulls the output in past the last step. The stage memoizes it by graph and open or closed, and with the panel closed it draws the graph as it is. `stage/frame.ts` is pure and gives the stage's frame: the whole drawing fitted with the panel closed; with it open, a scale of 1 to 1.25 from the stage's height, the aim centred, moved by a pan and stopped at the drawing's edges. Layout runs once per plan and per sub-agent expansion, never per event.
- `src/components` draws state, one component per file. Styles in `src/styles` use tokens only.

## What it reads

Code draws the screen from the compiled plan and the event stream, and nothing else. A selected run draws the plan it started on, from `GET /api/runs/{id}`. A new digest redraws when no run or a finished one is selected; a live or held run keeps its plan and one sentence says a new plan is ready for the next run.

## Limits

- Runs live in the guard's memory, so they are gone when `baori dev` itself restarts.
- `nextSample` takes one sample per run of the agent in the rail, coming round after the last. The example has four, each on its own order. A fifth Play repeats order A-1001 and the guard refuses the write. In fakes mode its sentence reads "already done once for order A-1001: the unique rule on issue-refund allows one for each order, and restarting baori dev resets it on fakes". A sample changed by a rebuild that leaves the plan's digest alone reaches the page on a reload, as the view fetches an agent only when its digest changes.
- A line into a write stays dashed until `write.sent`, so a write the guard refused before sending never reads as having reached the tool. A stub keeps the same meaning: dashed for not yet run, solid for done, and a refused write stays dashed. A channel's stub has no lock, as no lock stands on a channel's line.
- The approval card names the write it binds. `boundWrite` reads it from the plan step's `binds` or, failing that, the event's `binds`, and gives the lock and tool name only where the plan's step is a tool, so it says nothing either of them does not.
- Focus the view moves to the card heading draws no box, since a heading can only get focus that way, and every control reached by keyboard keeps the focus token. When parts sit off the stage, its edges fade over the padding, so a cut box does not read as a broken line.
- The narrowest supported window is 1024px wide. With the panel closed the fit has no lower limit, so a long flow is small, and it sits in a band as wide as its stage.

## Tests

`npm test --workspace packages/view` needs a built bundle and Chromium, and fails with a sentence naming the fix when either is missing. `scripts/run-tests.ts` starts them, and puts a reporter named in `NODE_OPTIONS` in place of the screen reporter, as Node refuses a third reporter beside two destinations; `npm run test:tap` needs this. After the tests `scripts/coverage-floor.ts` reads their lcov and fails on any file under `src/state`, `src/diagram` or `src/data` below 95 percent on lines, branches or functions, or left untested. Lines with no code a run could reach (types, comments, blanks, an arrow's signature line, which tsx's source map leaves out) are not counted. Reducer and diagram tests are data. `draw-*.test.ts` are render tests. `page-*.test.ts` drive the real page against a faked guard boundary, for the paths the walk cannot reach: settling, refusal, a dropped stream, a reload, a replay. `walk.test.ts` drives the real page on a real `baori dev`, with axe-core in both themes. `fake-agreement.test.ts` holds the fake's answers to the real guard's fields.
