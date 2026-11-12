# The living view

Rules that make "every piece is visible on the living view" (RL-6887) checkable. They hold whatever UI library the view is built with; visual tokens come from `packages/view/src/tokens.css`, recorded in `docs/brand/baori.md`. How React code is written is in `docs/instructions/rules/react/`.

<!-- trigger: packages/view/** -->

- The view draws from the compiled plan and plays from the event stream, and reads nothing else. MUST NOT fetch other data or call a model. <!-- @rule RL-a6a7 -->
- Every plan step kind has a renderer and every event name a reducer case. An unknown kind or event shows a visible "unknown" marker, never nothing. <!-- @rule RL-5931 -->
- Every status has a word next to its icon or colour; colour is never the only signal. <!-- @rule RL-c96d -->
- Every interactive element is reachable by keyboard and has an accessible name. <!-- @rule RL-0dd4 -->
- Explain mode shows every step's `title` and hides technical marks; the sentence comes from the plan, never from a model. <!-- @rule RL-b3bc -->
- Every node passed to the dagre layout carries a positive width and height taken from the drawn card size. <!-- @rule RL-4fe4 discovered:rd-20261112-100935 -->
