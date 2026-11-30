# The Paqad pin

`paqad-pin.json` pins the bundled Paqad to one version and one fingerprint. The plugin build (`scripts/plugin-build.mjs`) refuses any Paqad folder that is not that release.

- Version: `1.134.0` (the npm package `paqad-ai`).
- npm integrity (`npm view paqad-ai@1.134.0 dist.integrity`): `sha512-HTMoRdPpCwQ1Z2dwtlWs3Lz1VkVHquC9GurvkecFnMFDb+EckUI0IJZKZCvzaUye/hHHh8665Zmo1LFlLdaaGQ==`
- Fingerprint: `sha256:dcf21ceb1639168795a68efe91adaac83fc5f4235694afc9668e2bf631d8b006`, the `treeFingerprint` of `plugins/build/release.mjs` over the unpacked npm tarball (the `package` folder).

## How the pin was made

1. Read the registry's integrity: `npm view paqad-ai@1.134.0 dist.integrity`.
2. In a fresh empty folder, fetch the tarball with `npm pack paqad-ai@1.134.0 --ignore-scripts --pack-destination <folder>`.
3. Check the tarball: the sha512 of the `.tgz` bytes, in base64 behind `sha512-`, must equal the integrity of step 1. Stop if it differs.
4. Unpack it in its own empty folder with `tar -xzf`. Never run its scripts.
5. Fingerprint the unpacked `package` folder: `treeFingerprint(<folder>/package)` from `plugins/build/release.mjs`.
6. Write the version and the fingerprint into `paqad-pin.json`.

## What is not done yet

The npm tarball holds no `release.json` and no `fingerprint.txt`. `checkRelease` is not weakened: it refuses a Paqad folder without `release.json`, so a real build stays refused until Paqad publishes its release record. A follow-up asks Paqad to publish it. The build also reads the handshake and the contracts from that record.
