# Where knowledge and memory are kept

A shop that runs on Postgres keeps its remembered customers and its documents in the same database as its runs. Nothing else is installed: the two driver packages only tell the build and doctor what the database can do.

- **On the embedded file**, the default, documents are found by words. Nothing needs a key or a server.
- **On Postgres**, documents are found by words, and by meaning as well when the server has the `vector` extension and a set names an embedding model. Without the extension, search stays by words and doctor says why.

A customer's personal fields and the input a run was started with are sealed before they are stored, so a copy of the database holds no subject id and no personal value in clear.
