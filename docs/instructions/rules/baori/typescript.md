# TypeScript

The language and toolchain rules for every TypeScript file. Lint is ESLint with `typescript-eslint`, formatting is Prettier; most rules below are enforced by one of them once they are installed, and the rest by Paqad rule scripts. The style matches the code already written: no semicolons, single quotes, trailing commas.

<!-- trigger: **/*.ts, **/*.tsx -->

- `tsconfig.base.json` turns on `strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `noImplicitOverride`, `noFallthroughCasesInSwitch`, `isolatedModules` and `verbatimModuleSyntax`; every `tsconfig.json` under `packages/` extends it and MUST NOT turn any of them off. `packages/baori/tsconfig.starter.json` turns on the same flags except `noImplicitOverride`, which it leaves unset; `examples/acme-shop/tsconfig.json` extends the starter and MUST NOT turn any of its flags off. <!-- @rule RL-1fea -->
- MUST NOT use `any`. Use `unknown` and narrow it. <!-- @rule RL-ae09 -->
- MUST NOT use `@ts-ignore`. `@ts-expect-error` carries its reason on the same line. <!-- @rule RL-51f7 -->
- Type assertions (`as X`) and non-null assertions (`!`) are allowed only in tests and where a value cannot be narrowed, such as JSON read from a schema-validated file. `as const` and `satisfies` are always fine. <!-- @rule RL-a240 -->
- Named exports only. The one exception is an agent's class file, the one file named the PascalCase of its agent folder (`agents/refund/Refund.ts`), which default-exports its `Agent` class. <!-- @rule RL-c244 -->
- Use `import type` for type-only imports and `export type` for type-only re-exports. <!-- @rule RL-f18c -->
- MUST NOT use `require`, `namespace`, `enum` or `/// <reference>`. A fixed set of values is an `as const` array and the union derived from it. <!-- @rule RL-b7b2 -->
- Node built-ins are imported with the `node:` prefix (`node:fs`), and relative imports end in `.js`, as `NodeNext` resolution requires. <!-- @rule RL-0862 -->
- `const` by default, `let` only when the value is reassigned, never `var`. <!-- @rule RL-f52e -->
- Compare with `===` and `!==`; `== null` is the only loose comparison allowed. <!-- @rule RL-428b -->
- A `switch` on a union is exhaustive, ending in a `default` that assigns the value to `never`. <!-- @rule RL-54d1 -->
- Every promise is awaited, returned or explicitly voided. <!-- @rule RL-73d0 -->
- A condition is a boolean. MUST NOT rely on the truthiness of a string, a number or an object. <!-- @rule RL-6e3b -->
- Throw only `Error` instances; compiler and dev-command code throws `BuildError`. A `catch` rethrows, converts to a `BuildError` or returns a typed failure; MUST NOT leave a `catch` empty. <!-- @rule RL-8a72 -->
- A class field that is never reassigned is `readonly`. MUST NOT write the `public` keyword or use `#private` fields. <!-- @rule RL-4c46 -->
- An object shape is an `interface`; a union or mapped type is a `type`. <!-- @rule RL-50fe -->
- An exported function declares its return type. <!-- @rule RL-0ea3 -->
- Imports are grouped as Node built-ins, external packages, Baori packages, then relative, with no unused import. <!-- @rule RL-7e6e -->
- Library code under `packages/*/src` MUST NOT call `console.*`; only the CLI's output layer writes to the terminal. <!-- @rule RL-3cdf -->
- `process.env` is read in one config module per package and nowhere else. <!-- @rule RL-030b -->
- Identifiers use ASCII letters and digits, no leading or trailing `_`, no `I` prefix on interfaces, and acronyms as words (`jsonSchema`, `httpUrl`). <!-- @rule RL-d536 -->
- A single-letter name is allowed only for a short-lived local; `c` is the flow context in a mapping or condition (`(c) => c.order.total > 100`). <!-- @rule RL-3cb3 -->
- One ESLint config at the root (`eslint.config.js`, `typescript-eslint` `strict-type-checked` and `stylistic-type-checked`) and one Prettier config at the root (`semi: false`, `singleQuote: true`, `trailingComma: 'all'`, `printWidth: 100`). Packages MUST NOT add their own. <!-- @rule RL-32b5 -->
- The formatter owns the layout. MUST NOT hand-format code against it. <!-- @rule RL-00a0 -->
- `eslint-disable` names the rule and gives a reason after `--`, on the next line only, and a file holds at most one. <!-- @rule RL-6298 -->
- `knip` reports zero unused files, exports, types and dependencies. <!-- @rule RL-b3e2 -->
- `npm run typecheck` (`tsc -b` across the workspace) passes before work is called done, and every TypeScript file tsx runs, tests and scripts included, is type checked by it or by `tsc --noEmit` in a git hook. <!-- @rule RL-b084 -->
- Set compilerOptions.types explicitly (for example ['node']) in every root tsconfig instead of relying on automatic @types inclusion. <!-- @rule RL-6cf7 discovered:rd-20261112-100935 -->
- Parse YAML with logLevel 'error' or surface document warnings through Baori's own errors, so the yaml library never writes to console.warn. <!-- @rule RL-108f discovered:rd-20261112-100935 -->
- Lint packages/view with the eslint-plugin-react-hooks recommended flat config. <!-- @rule RL-759e discovered:rd-20261112-100935 -->
- A catch block that throws a new error binds the caught error and passes it as the cause option. <!-- @rule RL-0854 discovered:rd-20261112-100935 -->
- eslint.config.js keeps js.configs.recommended in the config chain so no-unassigned-vars, no-useless-assignment and preserve-caught-error stay enabled. <!-- @rule RL-381f discovered:rd-20261112-100935 -->
- knip.json uses project and entry patterns to bound analysis and keeps ignore only for generated files such as packages/contract/src/types.ts. <!-- @rule RL-8d62 discovered:rd-20261112-100935 -->
- eslint.config.js enables typed linting with parserOptions.projectService instead of parserOptions.project. <!-- @rule RL-de6b discovered:rd-20261112-100935 -->
- eslint.config.js applies tseslint.configs.disableTypeChecked to every .js and .mjs file. <!-- @rule RL-9a95 discovered:rd-20261112-100935 -->
