# React state

Where run and plan state lives in the living view, and where effects may happen. These rules hold for view code; there is no view code yet, so a green run today proves the scripts work on their fixtures, not that any view follows them.

<!-- trigger: packages/view/** -->

- All run and plan state lives in a pure reducer over the contract's events, tested as data without a browser. No script checks this: it is read and followed in review. <!-- @rule RL-20e2 -->
- Selectors are pure functions. No script checks this: it is read and followed in review. <!-- @rule RL-fbea -->
- Effects exist only at the edges: one SSE module and one fetch module under `src/data/`. No script checks this: it is read and followed in review. <!-- @rule RL-bdf6 -->
- No `fetch`, `EventSource`, `WebSocket`, `XMLHttpRequest` or `navigator.sendBeacon` in a component or hook outside `src/data/`, however it is reached: through a global or a parent frame, `.call`, `.apply`, `.bind`, `Reflect`, destructuring or a plain alias. One passed as an argument, a global held in a variable first, a computed key, `eval` and an added script tag stay open and are left to review. Enforced by `.paqad/scripts/rules/react/state/001-network-only-in-data.mjs`. <!-- @rule RL-80f5 -->
