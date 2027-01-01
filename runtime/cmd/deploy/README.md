# runtime/cmd/deploy

`deploy` installs or updates the Baori runtime and its connector on a target (`--target server|aws`), one runtime per
`--environment`. It installs only the images named in `runtime-pin.json`, checked with Baori's release public key in
`release-key.pub`. Both files are filled by the release and checked before each npm publish. A build whose pin or key is
empty, or whose pin does not verify, fails closed (`deploy-key-unset`, `deploy-pin-mismatch`).

- **Live mode.** A deployed image serves on fakes until `BAORI_GUARD_MODE=live` is set in its environment. `deploy` never
  sets it and has no flag for it. The section Live mode of each guide in `docs/drivers/` says where to set it on AWS,
  Azure, Google Cloud and DigitalOcean. On a server there is no way to set it yet.
- **Fill the pin.** After the images are built and signed, run
  `node scripts/deploy-pin.mjs fill --runtime <repo@sha256:...> --connector <repo@sha256:...> --key <path outside the repository>`
  (or `--keychain <service>`, or the release's `--runtime-signature` and `--connector-signature` files). It verifies
  each signature against `release-key.pub` and writes nothing when one fails. Nobody types a pin by hand.
- **Check before publishing.** `node scripts/deploy-pin.mjs check` fails on any empty pin field or empty public key
  (release, licence, docs), on a pin that does not verify, and on any tracked file holding a private key.
- **Test overrides.** `BAORI_DEPLOY_PIN_FILE` and `BAORI_DEPLOY_PIN_KEY_FILE` are read only by a test build (a go test
  binary, or `go build -tags deploytest`). A shipped build ignores them.
- **Remove an environment.** `deploy --environment <name> --remove` stops its runtime and connector and deletes their
  records and settings. Their data is kept and listed; deleting it is your own explicit step. Other environments are
  untouched. On AWS nothing is attached first, and it is refused while a run is not finished. `baori deploy --remove`
  runs it. Azure, Google Cloud and DigitalOcean refuse it.
- **Whose environment.** `--application <name>` gives one application its own environment; without it the owner is the
  project (`--owner`, which `baori deploy` passes). An environment of another owner is refused before any write.
  `--claim-environment` takes, once, one made before environments had an owner. See `docs/drivers/aws.md`.
- **Key rotation.** Rotating the release key or the images needs a new npm release, and the previous public key stays
  accepted for one overlap release; the release signer now is the owner's offline Eliyce release key, and keyless CI
  signing may come later by rotation.
