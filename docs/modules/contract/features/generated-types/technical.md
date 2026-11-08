# Types generated from the schemas: technical

**Generator:** `packages/contract/scripts/generate-types.ts`, run by `npm run generate --workspace packages/contract` (also the first half of `build`). **Output:** `packages/contract/src/types.ts`, headed "Generated ... Do not edit." Never edited by hand (RL-097f).

## What it does

1. Compiles each schema with `json-schema-to-typescript`: `plan.json` to `Plan`, `agent.json` to `AgentManifest`, `events.json` to `Event`. Options: no semicolons, single quotes, `additionalProperties: false`, externally referenced types declared.
2. Removes `title` and `$id` first, otherwise the id becomes the root type's name.
3. Replaces `common.orUse` with `tsType: 'Step'`. The fallback is a step inside a step, a cycle through `allOf` the generator cannot follow. Validation still uses the real `$ref`.
4. Replaces every `patternProperties` with an open `additionalProperties: {}`. Driver ids as keys validate fine but would generate an index signature that conflicts with named properties.
5. Drops repeated declarations: `agent.json` and `events.json` reference `plan.json` definitions, which the generator would declare again.

## Exported types

`Plan`, `PlanManifest`, `Step`, `DataClass`, `Risk`, `Envelope`, `Budget`, `Money`, `FailureAction`, `Retry`, `AgentManifest`, `Event` are re-exported from `src/index.ts`.

## When you change a schema

Edit the schema, update its example under `examples/`, run the generator, run the tests, commit all of it together.
