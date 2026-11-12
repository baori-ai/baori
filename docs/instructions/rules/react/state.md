# React state

Where run and plan state lives in the living view, and where effects may happen. These rules hold for view code.

<!-- trigger: packages/view/** -->

- All run and plan state lives in a pure reducer over the contract's events, tested as data without a browser. No script checks this: it is read and followed in review. <!-- @rule RL-20e2 -->
- Selectors are pure functions. No script checks this: it is read and followed in review. <!-- @rule RL-fbea -->
- Effects exist only at the edges: one SSE module and one fetch module under `src/data/`. No script checks this: it is read and followed in review. <!-- @rule RL-bdf6 -->
- No `fetch`, `EventSource`, `WebSocket`, `XMLHttpRequest` or `navigator.sendBeacon` in a component or hook outside `src/data/`, in any script, HTML or SVG file under `packages/view/src` and `packages/view/public`, except `packages/view/public/fonts`, however it is reached: through a global or a parent frame, `.call`, `.apply`, `.bind`, `Reflect`, destructuring, a script block or `on*` attribute in markup, or a reference as a value outside a call and a type, such as a plain alias, a default parameter, an object value, a ternary branch or an argument. Open routes, left to review: a global held in a variable first, a computed key, `eval`, and an added script tag. Enforced by `.paqad/scripts/rules/react/state/001-network-only-in-data.mjs`. <!-- @rule RL-80f5 -->
- Call useReducer without explicit type arguments and let the reducer's parameter types drive inference. Enforced by `.paqad/scripts/rules/react/state/002-usereducer-inferred.mjs`. <!-- @rule RL-5b2f discovered:rd-20261112-100935 -->
- Every useEffect that adds an event listener, timer or animation frame returns a cleanup that removes it. No script checks this: it is read and followed in review. <!-- @rule RL-1e0b discovered:rd-20261112-100935 -->
