# The crypto suite

Baori protects stored data, signed records and connections with cryptography. Instead of each part of Baori picking its own method, one file says which method is used for each job: signing, sealing stored values, checking messages and protecting connections. When a better method is needed, Baori changes that one file and ships a new version, and every part follows.

Records meant to last carry two signatures, one of today's kind (ECDSA P-256) and one designed to resist future quantum computers (ML-DSA-65). Connections between Baori parts use TLS 1.3 with a key exchange that adds a post-quantum part (X25519MLKEM768).

Each suite has a version and a floor: a Baori server refuses messages from a server older than its floor and says to update the older server. An older method that is still accepted has an end date, and Baori warns 30 days before it.

A project may only make the settings stricter, never weaker; a weaker setting stops the build with one sentence that says what is allowed.

Go, the language the server is written in, has no SLH-DSA yet, so there is no spare signature: `baori crypto` says "no spare yet" until Go ships SLH-DSA and the spare signature is added.
