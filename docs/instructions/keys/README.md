# Keys

A key is how a caller proves it may use a way in. Baori keeps only a SHA-256 hash of each key in `.baori/keys.json` (mode 0600, ignored by git); the key itself is printed once and never stored, logged or shown again.

## Making a key

```sh
baori key:create support-desk --can refund:run,support:* --expires 30d
```

A permission is `<agent>:run`, `<group>:*`, `operator` or `personal-data`. A route in group `support` accepts a key holding `support:*` or the agent's own `refund:run`. `operator` passes every `/api/` route but the subject routes in either mode and starts every agent with an http or mcp route, so the view can point at a live guard with it; it never opens a route and never starts a scheduled-only agent on demand. A bare `*`, an unknown form, a taken name, `DEV_KEY` and an expiry that is not a whole number of days refuse with a sentence and change nothing.

`personal-data` is the one permission for a person's own data: `baori subject:show`, `subject:erase` and `subject:correct` (`POST /api/subjects/{show,erase,correct}`) need a key holding it, and the runtime checks it before any record is read. A signed-in person needs `personalData: true` in `config/approvers.ts` instead, and confirms each action (see [approval channels](../approval-channels/README.md)). `operator` does not imply it, so a deploy-only key never reaches erasure. The dev key holds it in fakes mode only and is refused on a live guard. Give it to the few people who answer a person's request about their data:

```sh
baori key:create privacy-desk --can personal-data
```

The connector's key (`BAORI_GUARD_API_KEY`, or `BAORI_GUARD_API_KEY_FILE`) must hold `personal-data`. A signed subject erase reaches the connector, which calls the guard's `POST /api/subjects/erase` at `BAORI_GUARD_URL` (default `127.0.0.1:4317`). That route needs `personal-data`, and a key holding only `operator` is refused. A key that only reads observed state fails the erase, and the connector lists the guard as not erased.

Key creation has no network path: it writes the local file, which a running guard rereads on its next call.

## Listing and revoking

`baori key:list` shows names, permissions and expiry, never a key or a hash, and `DEV_KEY` as fakes mode only. `baori key:list --json` prints the same as JSON.

`baori key:revoke support-desk` removes the key; the guard refuses it from its next call. A run it started before finishes, with its actor kept.

## Routes that need no key

`/webhooks/` and `/tickets/` sit outside the `/api/` key check. A ticket address is itself the secret: the guard signs it, never logs it, and answers a bare `404` to a token that does not open. Ticket answers are limited to 60 a minute per caller address, counted before the token is read, and read up to 1 MiB.

## Secrets

The guard reads every secret by name through one reader: a model key, a connection's key, a channel token and the memory key alike. `guard serve`, `guard wake` and `guard mcp` look first in a folder with one file per secret, named as the environment names it (`--secrets <dir>`, or `BAORI_SECRETS_DIR`), then in the environment; a file wins over the environment. A name is letters, digits and underscores only, so no read opens a file outside the folder.

Each value is kept for 5 minutes and then read again, so a rotated secret is used within 5 minutes with no restart and no redeploy. A file that is empty or cannot be read fails rather than falling back to the environment. A secret that stops being readable after the guard started keeps its last value for one more 5 minutes, each failed read logged by name, and is then refused for new work that needs it, naming the secret. A value never reaches a log, an error, an event or the audit: the audit says which name was read, from where and when, and when a value changed.

The key store changes the memory key by itself, every 365 days and announced 7 days ahead. A running guard seals new personal fields under the new key within 5 minutes, with no restart. Run inputs and tickets, and the digests a person is found by, stay on the key the guard read at start, and what was sealed under the old key still opens. A background sweep then seals stored values again under the new key. See [the key store](#server-keys-memory-keys-and-the-key-store) below.

Never put another value in `BAORI_MEMORY_KEY` of a guard that has started before, not even with the old value in `BAORI_MEMORY_KEY_PREVIOUS`. The first start copied the value into the key store under the id `s1:env-live`, and the store never replaces a key, so a guard that finds another value refuses to start and names the key `s1:env-live`. Set the old value back and it starts again. Proof: `secrets_rotation_test.go` in `runtime/cmd/guard`.

Only a live guard on a Postgres or Data API store refuses to start when the memory key is missing, empty or unreadable, naming `BAORI_MEMORY_KEY` and where it looked. Proofs: `secrets_test.go` and `store_faults_test.go` in `runtime/cmd/guard`. The memory key of any other store is not checked at start.

A trust policy that allows a GitHub ref ending in `*` cannot release keylessly: the build certificate then gives no exact ref to pin, so the guard fails closed and refuses. Name the exact ref, or release with a key.

## The dev key

`DEV_KEY` is built in and public on purpose. A guard in fakes mode accepts it from any machine that can reach it; a guard in live mode refuses it. `baori dev` says it is in use and its printed commands carry it, and Play in the view sends it, so runs it starts show the actor dev key. A call with no key at all is still refused.

On a live guard the view asks once for a key, holds it for the tab only (never `localStorage`, a cookie or the URL), and asks again after a refusal.

Tests make their keys at test time and docs use plainly fake values such as `bk_fake`, so no committed file holds a key-shaped secret.

## Server keys, memory keys and the key store

Since the swappable cryptography change the keys the server makes for itself (its signing keys and its memory keys) live in a key store that can only add: add a key, announce it, read it and mark it retired. Nothing deletes or replaces a key.

- On Docker and a self-hosted server the store is a folder of write-once files. Put it on a persistent volume and back that volume up. The guard will not start if the folder is not writable or a key the stored data needs is missing, and `baori doctor` warns when the folder is on the container's own layer.
- On AWS the store is AWS Secrets Manager, one secret per key. A new environment keeps them in a folder of its own, `baori/keys/<environment id>/`; an older one keeps the folder it has ([which folder](../../drivers/aws.md#the-folder-of-the-servers-keys)). The environment's role may create, tag and read the secrets of its own folder only, and has `ListSecrets` on `*`, because AWS cannot limit that action to a name prefix (it lists names and tags, never values). It has no delete.

Server signing keys change every 90 days and memory keys every 365 days, each announced 7 days ahead. After a memory key changes, a background sweep seals stored values again under the new key, a small batch at a time, and the old key is retired only when nothing is left under it. `baori crypto` shows each key's next change. `baori crypto:export-keys --name <file name>` exports the keys for a move to a new server, into a new owner-only file in the guard's `crypto/exports/` folder beside its store file, and prints where it wrote it. See [the crypto jobs](../../modules/guard/features/cryptojob/technical.md).
