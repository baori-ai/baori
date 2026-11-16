# The framework surface

What a developer, a driver author and an operator meet: the public API, defaults, errors, logs and packages. These rules keep the promise of "nothing new to learn" (RL-1c9b) and "every build error is a sentence" (RL-6d9c) checkable.

<!-- trigger: packages/**, runtime/**, examples/** -->

- The public API of `baori` is listed in `packages/baori/api.md`; a change to what the package exports changes that file in the same change. <!-- @rule RL-65de -->
- Every member of a Baori base class has a default, and a test proves each default, so a developer's class defines only what it overrides. <!-- @rule RL-b113 -->
- `agent.yaml` can narrow a class default but never widen it; the compiler refuses a manifest that would. <!-- @rule RL-c372 -->
- Every error the framework or the guard raises is listed in its module's error catalog (`docs/modules/<slug>/error-catalog.md`) with its sentence, its cause and its fix. <!-- @rule RL-3335 -->
- A message a person reads contains no stack trace, absolute path or internal id. <!-- @rule RL-abce -->
- A failed step emits an event carrying the error sentence, so the run page explains a failure from the event stream alone. <!-- @rule RL-c3e6 -->
- Every log record is structured and carries `runId`, `stepId`, `operation` and `outcome` where they apply. The logger redacts any field named like `token`, `secret`, `password`, `key`, `authorization` or `email`. <!-- @rule RL-467e -->
- A driver package is named `@baori/<module>-<driver>`, or `@<scope>/baori-<module>-<driver>` in the community, and declares a `baori` block in its `package.json` with its module, its driver id and every permission it needs (token scopes, hosts, paths). <!-- @rule RL-17d3 -->
- A driver id in code and in `agent.yaml` is the driver part of the package name: `@baori/notification-slack` is `slack`, unique within its module. <!-- @rule RL-e7f2 -->
- Every Baori package is ESM only, declares `exports` and `types`, has `engines.node` equal to the root's, and lists in `files` only what it ships. <!-- @rule RL-c21b -->
- MUST NOT add a `preinstall`, `install` or `postinstall` script to any Baori package. <!-- @rule RL-036d -->
- A new runtime dependency in `baori` or `@baori/contract` needs a decision entry that names the alternative considered. <!-- @rule RL-91fc -->
- An error sentence names the field that failed, never its value. <!-- @rule RL-cc3e discovered:rd-20261112-100935 -->
- Keep @types/node on the same major as the lowest Node version in engines (25.x for node >=25) in every package that declares it. <!-- @rule RL-2a56 discovered:rd-20261112-100935 -->
- Every parseDocument/parse call site turns any throw (including RangeError or stack exhaustion, not only YAMLParseError) into a positioned refusal. <!-- @rule RL-71a0 discovered:rd-20261116-025342 -->
- Require yaml ^2.9.1 or later in every package that depends on it. <!-- @rule RL-9a22 discovered:rd-20261112-100935 -->
- Declare baori's zod peer dependency range as ^4.2.0 or later. <!-- @rule RL-4d1f discovered:rd-20261112-100935 -->
- No yaml call passes version:'1.1', schema:'yaml-1.1', merge:true, prettyErrors:false or strict:false. <!-- @rule RL-0544 discovered:rd-20261116-025342 -->
