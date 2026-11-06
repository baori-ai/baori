# React components

How a component in the living view is shaped. These rules hold for view code; there is no view code yet, so a green run today proves the scripts work on their fixtures, not that any view follows them.

<!-- trigger: packages/view/** -->

- A component is a function component, never a class. No script checks this: it is read and followed in review. <!-- @rule RL-a9a0 -->
- One component per file, and the file is named after the component. A `memo` or `forwardRef` wrapper counts as the file's one component; a lowercase helper beside it is fine. A class component counts as a component, and so do an anonymous default export, a `lazy` wrapper, a component nested in another, one assigned as `Card.Header` and one under a PascalCase key of an object, in any script file under `packages/view/src` and `packages/view/public`, except `packages/view/public/fonts`. Open routes, left to review: a component made by another factory, one made by `Object.assign`, and one under a computed key. Enforced by `.paqad/scripts/rules/react/components/001-one-component-per-file.mjs`. <!-- @rule RL-7e6c -->
- Props are typed and named `<Component>Props`. No script checks this: it is read and followed in review. <!-- @rule RL-0f4e -->
- A component renders state. It MUST NOT fetch or own a connection. No script checks this as its own rule: the network script under RL-80f5 catches the calls, and the rest is read and followed in review. <!-- @rule RL-0a9c -->
- No component goes over the file limit of RL-8fa9; split it by concern. No script here checks this: it is read and followed in review. <!-- @rule RL-fae6 -->
