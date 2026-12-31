# The pinnable contract

Egret is built against Baori's contract: the schemas, the view and the design tokens. Before this, Egret could only copy them. Now Egret pins one exact version of each by its version and its sha256, so it always knows which contract it runs against and a changed file can never slip in unnoticed.

Each release of the contract is a set of tarballs attached to a `contract-v<version>` tag. Two builds on one machine give the same bytes; on two machines the files inside are the same, but the compression, and so the sha256 of the `.tgz`, may differ. A released tarball is never rebuilt, so its pin stays valid. From Baori 0.2.0 on, each release also publishes the contract, the view and the tokens to npm, at the common version of the `baori` that needs them, so that `npm install baori` works for everyone (D-01MABKQGPW1RTA2VVQVWE5WPR2); a system that pins the contract keeps using these tarballs.

A schema whose bytes change must also change its version, or the build fails. The documents Egret and the connector exchange have their own closed schemas, and a shared conformance kit makes Egret's checker and Baori's checker give the same verdict on the same signed documents.
