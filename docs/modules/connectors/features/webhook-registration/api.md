# Webhook registration: API

- `baori connect <connection> --console <the guard's public address>`: for a key connection whose package declares `webhook.registration.api`, registers the build's webhook and events through the guard; for any other, prints the address and events to paste. Exit 1 when a registration it tried is not held, or no `--console` is named.
- `baori doctor [--console <address>]`: a `Webhooks:` block with each signing secret in rotation, and each webhook's registration, asked of the vendor on live mode; `--json` adds `webhooks` with `rotations` and `registrations`.
- `guard webhooks register|state --connections <file> --connection <name> --address <url> --events <a,b> --recipe <json> --env-file <path> --secret-key <KEY>`: one JSON line, `state` of `registered`, `drift`, `missing`, `refused` or `failed`, with `missing`, `oldAddress`, `scope`, `status`, `created`, `updated` and `stored`; never a secret.
- `<KEY>_PREVIOUS` and `<KEY>_PREVIOUS_UNTIL` beside a webhook's signing secret key.
