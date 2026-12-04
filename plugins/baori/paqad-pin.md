# The Paqad pin

`paqad-pin.json` pins the bundled Paqad to one npm package: its version, the integrity of its tarball and the fingerprint of its unpacked tree. The plugin build (`scripts/plugin-build.mjs --paqad <paqad-ai-<version>.tgz> --out <folder>`) refuses any tarball that is not that package.

- Version: `1.136.1` (the npm package `paqad-ai`).
- Integrity: `sha512-fYoZor31w+QQ6IwC7OvnZZHpmcc3CBBqmQzLcfLQ+ezIu5ZPLG6vO3VczdmqrCno0q2zXuRSvmqYSgDzDo+xAg==`, the sha512 of the `.tgz` bytes in base64 behind `sha512-`, the same value as `npm view paqad-ai@1.136.1 dist.integrity`.
- Fingerprint: `sha256:db0d30b5c09f93c6ab2c2846c8d61893266375351d35b2f4292730d54e2e707f`, the `treeFingerprint` of `plugins/build/release.mjs` over the unpacked `package` folder.

## What the build checks

1. The sha512 of the tarball bytes, recomputed by the build, equals the committed integrity. The build never asks npm or the registry; the committed value is the only answer it trusts.
2. Every tar entry is a plain file or folder under `package/`: no absolute path, no `..` segment, no symlink and no hard link. Only then does the system `tar` unpack it. No package script runs and nothing is installed.
3. `package.json` names `paqad-ai` at the pinned version, the package holds no `stand-in.txt`, and the tree's fingerprint equals the pin.
4. The package carries neither optional engine (`@huggingface/transformers`, `openai`), and neither does any built host copy. Paqad installs them on demand.

## How to move the pin

1. Read the registry's integrity: `npm view paqad-ai@<version> dist.integrity`.
2. In a fresh empty folder, fetch the tarball with `npm pack paqad-ai@<version> --ignore-scripts --pack-destination <folder>`.
3. Check the tarball: `integrityOf(<tgz>)` from `plugins/build/unpack.mjs` must equal the integrity of step 1. Stop if it differs.
4. Unpack it with `unpackTarball(<tgz>, <empty folder>)` from `plugins/build/unpack.mjs`. Never run its scripts.
5. Fingerprint the unpacked `package` folder: `treeFingerprint(<folder>/package)` from `plugins/build/release.mjs`.
6. Write the version, the integrity and the fingerprint into `paqad-pin.json`, and the same version into `packages/baori/src/create/paqad-version.ts`, which `baori create` writes as `managed_version` in `.paqad/configs/bundle.yaml`.
7. Build both hosts from the tarball and run `test/plugin-build-real-paqad.test.ts` with `BAORI_PAQAD_TARBALL=<tgz>`.

The chained release (`scripts/paqad-chain/`, `.github/workflows/paqad-chain.yml`) does steps 1 to 6 for a dispatched Paqad release and never moves the pin backwards.

## The release record is no longer needed

Paqad publishes no `release.json`, `fingerprint.txt` or handshake, and it has no MCP server. The build reads what it needs (hooks, agents, skills, the Codex hooks builder) from the package itself, so the tarball's integrity and the tree fingerprint above take the place of the release record.
