# Where knowledge and memory are kept: the API

| Surface                     | What it takes and gives                                                                                                                                                                   |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `@baori/memory-postgres`    | `driver`: `{ kind: 'memory', driver: 'postgres', wire: 1, durable: true, abilities: { words: true, meaning: false } }`                                                                    |
| `@baori/knowledge-postgres` | `driver`: `{ kind: 'knowledge', driver: 'postgres', wire: 1, durable: true, abilities: { words: true, meaning: true } }`; meaning is used only when the server has the `vector` extension |
| `guard store`               | Its JSON line carries `memory` and `knowledge`, each with `driver`, `durable`, `meaning` and `meaningOff`, the reason search by meaning is off                                            |
| `BAORI_MEMORY_KEY`          | 32 bytes as hex or base64. Seals personal fields and, when set, the stored run inputs                                                                                                     |
| `BAORI_STORE_POSTGRES_URL`  | Test only: the server the opt-in Postgres tests run against                                                                                                                               |
