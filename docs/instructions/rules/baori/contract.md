# The contract

Rules for the five schemas (plan, agent, events, entries and keys) and their examples, beyond the constitution's "the contract is the source of truth" (RL-097f) and "a hand-written plan equals the compiled plan" (RL-5511).

<!-- trigger: packages/contract/**, packages/baori/**, runtime/** -->

- Every schema uses the JSON Schema 2020-12 dialect and has the id `https://baori.ai/schema/<name>.json`. <!-- @rule RL-067b -->
- Every object in a schema is closed: `additionalProperties: false`, or `unevaluatedProperties: false` where it combines definitions with `allOf`. An unknown field is refused, never ignored. There are two written exceptions: `metadata` in the manifest, the extension place for packages in `docs/requirements.md`, and the free-form maps in `plan.json` and `events.json` kept by D-01M6P5CTAJY25VT82VP141M9W7. Each sets `additionalProperties: true`, and no other object may. <!-- @rule RL-8b38 -->
- Every enum value and every step kind in the schemas appears in at least one example under `packages/contract/examples/` and is exercised by at least one test. <!-- @rule RL-6288 -->
- A list the contract package exports from a schema (`eventTypes`, `customEventNames`, `dataClasses`, `riskLevels`) equals the schema's enum, proven by a test. <!-- @rule RL-ac08 -->
- A Baori event is an AG-UI `CUSTOM` event with a lowercase dotted name (`approval.requested`, `write.sent`). AG-UI event types and their fields keep their AG-UI names and types. <!-- @rule RL-8498 -->
- Within one run, `seq` starts at 1 and increases by exactly one per event. <!-- @rule RL-f43a -->
- A breaking change to `plan.json` increases the plan format version (the `plan` constant). The runtime refuses a plan whose version it does not know, with a sentence that names the version it found and the one it supports. <!-- @rule RL-d1f5 -->
- Compiling is deterministic: the same sources give byte-identical plan JSON, with keys in a stable order and no timestamps, random ids or absolute paths. <!-- @rule RL-a74a -->
- Compile each JSON Schema once on one shared Ajv instance and reuse the compiled function, never creating an Ajv instance or calling compile per check. <!-- @rule RL-2063 discovered:rd-20261112-100935 -->
- Keep Ajv strict mode on and register each custom keyword with addKeyword instead of passing strict: false. <!-- @rule RL-b6a9 discovered:rd-20261112-100935 -->
- Do not enable allErrors on Ajv validators that check runtime data from connectors, models or webhooks. <!-- @rule RL-fed6 discovered:rd-20261112-100935 -->
- Register only the formats the contract schemas use by passing an explicit format list to addFormats. <!-- @rule RL-63e3 discovered:rd-20261112-100935 -->
- Validate untrusted runtime data with ajv-formats in fast mode or with project-defined formats, not the default full mode. <!-- @rule RL-79c6 discovered:rd-20261112-100935 -->
- Contract schemas that feed generate-types.ts must not use keywords the generator errors on or ignores: $anchor, $id inside a subschema, $dynamicRef, prefixItems, dependentRequired, dependentSchemas or unevaluatedItems. <!-- @rule RL-aa08 discovered:rd-20261112-100935 -->
- Treat generated contract types as wider than the schema wherever it uses if/then/else, pattern, minimum/maximum or oneOf, and run the Ajv validator before trusting such a value. <!-- @rule RL-deb5 discovered:rd-20261112-100935 -->
- Never use both $defs and definitions in one contract schema. <!-- @rule RL-03f6 discovered:rd-20261112-100935 -->
