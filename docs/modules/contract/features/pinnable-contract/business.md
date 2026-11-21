# The pinnable contract

Egret is built against Baori's contract: the schemas, the view and the design tokens. Before this, Egret could only copy them. Now Egret pins one exact version of each by its version and its sha256, so it always knows which contract it runs against and a changed file can never slip in unnoticed.

Each release of the contract is a set of tarballs, built twice to the same bytes, attached to a `contract-v<version>` tag. Nothing is published to the public npm registry (owner ruling, 21 Nov 2026, D-01M7WS5T4Q9PM1JPT92MCNRVFZ).

A schema whose bytes change must also change its version, or the build fails. The documents Egret and the connector exchange have their own closed schemas, and a shared conformance kit makes Egret's checker and Baori's checker give the same verdict on the same signed documents.
