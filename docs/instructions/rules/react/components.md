# React components

How a component in the living view is shaped. These rules hold for view code.

<!-- trigger: packages/view/** -->

- A component is a function component, never a class. No script checks this: it is read and followed in review. <!-- @rule RL-a9a0 -->
- One component per file, and the file is named after the component. A `memo` or `forwardRef` wrapper counts as the file's one component; a lowercase helper beside it is fine. A class component counts as a component, and so do an anonymous default export, a `lazy` wrapper, a component nested in another, one assigned as `Card.Header` and one under a PascalCase key of an object, in any script file under `packages/view/src` and `packages/view/public`, except `packages/view/public/fonts`. Open routes, left to review: a component made by another factory, one made by `Object.assign`, and one under a computed key. Enforced by `.paqad/scripts/rules/react/components/001-one-component-per-file.mjs`. <!-- @rule RL-7e6c -->
- Props are typed and named `<Component>Props`. No script checks this: it is read and followed in review. <!-- @rule RL-0f4e -->
- A component renders state. It MUST NOT fetch or own a connection. No script checks this as its own rule: the network script under RL-80f5 catches the calls, and the rest is read and followed in review. <!-- @rule RL-0a9c -->
- No component goes over the file limit of RL-8fa9; split it by concern. No script here checks this: it is read and followed in review. <!-- @rule RL-fae6 -->
- Pass an initial value to every useRef call, using useRef(null) for DOM refs and useRef(undefined) when there is no value yet. Enforced by `.paqad/scripts/rules/react/components/002-useref-initial-value.mjs`. <!-- @rule RL-dffe discovered:rd-20261112-100935 -->
- Write ref callbacks with a block body that returns nothing or a cleanup function, never an implicit return. Enforced by `.paqad/scripts/rules/react/components/003-ref-callback-block-body.mjs`. <!-- @rule RL-b455 discovered:rd-20261112-100935 -->
- Augment JSX types only inside declare module 'react' (or the jsx runtime module) via React.JSX, never through the global JSX namespace. Enforced by `.paqad/scripts/rules/react/components/004-jsx-types-in-react-module.mjs`. <!-- @rule RL-9962 discovered:rd-20261112-100935 -->
- Import createRoot from react-dom/client and render-to-string APIs from react-dom/server, and never use ReactDOM.render or react-dom/test-utils. Enforced by `.paqad/scripts/rules/react/components/005-react-dom-entry-points.mjs`. <!-- @rule RL-b140 discovered:rd-20261112-100935 -->
- Use useId only for DOM id and accessibility attributes, never for list keys, and do not depend on its generated format in tests or selectors. No script checks this: it is read and followed in review. <!-- @rule RL-c94a discovered:rd-20261112-100935 -->
- packages/view/src/main.tsx passes onUncaughtError and onCaughtError to createRoot. Enforced by `.paqad/scripts/rules/react/components/006-root-error-handlers.mjs`. <!-- @rule RL-2494 discovered:rd-20261112-100935 -->
- A <form> in packages/view/src submits through a function passed to its action prop (with useActionState or useFormStatus for pending state), not an onSubmit handler that calls event.preventDefault(). Enforced by `.paqad/scripts/rules/react/components/008-form-submits-through-action.mjs`. <!-- @rule RL-d29d discovered:rd-20261116-025342 -->
- No file in packages/view/src imports or calls forwardRef; a component that takes a ref reads ref as an ordinary prop. Enforced by `.paqad/scripts/rules/react/components/007-no-forward-ref.mjs`. <!-- @rule RL-d78a discovered:rd-20261116-025342 -->
