# Security by default

The guard is under every agent and nobody configures it. These rules keep that true in the framework's own code and in every agent written with it.

<!-- trigger: ** -->

- Keys never live in code. MUST NOT commit a value that looks like a provider key or token (`sk-`, `ghp_`, `xoxb-`, `AKIA`, a JWT, a 32-plus character hex or base64 secret) anywhere in the repository, including tests and fixtures; fakes use obviously fake values such as `fake-key`. <!-- @rule RL-cdbf -->
- A way in is keyed. In `entries/`, MUST NOT mark a route `.public()` or give a group `by: 'none'`: an open route accepts a call with no key. The one open route allowed is the example's `order-status` in `examples/acme-shop`; test fixtures are not exempt, and the entry API's own source in `packages/baori/src/` is not an entries file. Anything else gives callers a key with `baori key:create`. <!-- @rule RL-7fc7 -->
- A write is written down. A class extending `Tool` that performs a write declares `access = 'write'`; the compiler refuses a tool used in a write position without it. A tool with no `access` is a read and may not have side effects. <!-- @rule RL-5359 -->
- Secrets reach a tool only through the guard. Tool code MUST NOT read `process.env` for a credential and MUST NOT call `fetch`, `http` or a provider SDK with a real key; it uses the placeholder the guard swaps. <!-- @rule RL-384f -->
- Fakes mode cannot reach anything. In fakes and replay mode no key is loaded, no connector is activated, only in-process fake systems are reachable, the scratch directory is the only writable path, and the guard refuses every outbound request. A test MUST fail if any fakes-mode path reaches live I/O. <!-- @rule RL-bf60 -->
- A write is an operation. The runtime mints and persists an operation id before dispatch; an `unknown` outcome is never retried freely, replaced by a fallback or passed; `unique` is a business rule, never a retry key; MUST NOT derive a provider idempotency key from input fields (personal data would end up in it). <!-- @rule RL-bb0d -->
- An approval binds the whole action. A write declared with `approval:` is refused at execute time unless its full input digest matches the bound one, `canChange` fields excepted; a changed value reruns the approval conditions. <!-- @rule RL-0dd2 -->
- Build-time evaluation of a mapping is pure. A mapping MUST NOT read the clock, random numbers, the filesystem, the network or module state; it reads the context and returns a value. The compiler evaluates mappings in a separate process under Node's permission model. <!-- @rule RL-03d5 -->
- Untrusted content stays untrusted. A step that reads an untrusted path produces untrusted output; declassification is explicit (`.trusted()`) and audited. <!-- @rule RL-ecbf -->
- The worker holds no private key. The guard's public CA certificate may sit in the worker; private signing keys and provider credentials stay with the guard. <!-- @rule RL-0479 -->
- Driver packages are discovered from `package.json` metadata only, never by executing the package, and are installed with `--ignore-scripts` unless an allowlist says otherwise. <!-- @rule RL-66f3 -->
- In an application, `process.env` and `env()` appear only in the files of `config/`; a tool reaches an outside system through `this.connection()`, and the build keeps key names, never values. Test fixtures are exempt, and `packages/` is left to RL-030b. <!-- @rule RL-9d1e -->
