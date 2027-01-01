# The crypto jobs

The guard and the connector do all their cryptography through a few named jobs, so a method can be changed in one place.

- **Two signatures on lasting records.** Releases, audit lines and saved requests carry two signatures, and both must check out.
- **Keys are never deleted.** The keys the server makes for itself are only ever added. On Docker or your own server they live in a folder that must be on a persistent volume, which you should back up. On AWS they live in AWS Secrets Manager. In both places the guard refuses to start when a key its stored data needs is missing, and names it, so it never serves from data it cannot open.
- **Keys change on a schedule.** Server signing keys change every 90 days and memory keys every 365 days. After a memory key changes, stored values are sealed again in the background, and the old key is retired only when nothing uses it.
- **Connections.** Connections between Baori parts use TLS 1.3 with a post-quantum key exchange. A vendor may offer only TLS 1.2; Baori records what was agreed so you can see it.
- **Proof that methods can be swapped.** A drill switches every job to a test method and back, on every change and every night.

`baori crypto` and the console's Crypto page show all of this in plain words. There is no spare signature yet, because Go has no SLH-DSA yet.
