# Keys

Provider keys start with `sk-`, `ghp_` or `AKIA`; none of them belong in the tree.
The guard holds `PAYMENTS_KEY` and hands it to the step at call time.
Tests pass `fake-key` so nothing real is needed.
A commit such as 3f9a2c1d8e7b6a5f4e3d2c1b0a9f8e7d6c5b4a39 is a digest, not a secret.
