# The Egret control-plane connector

**State:** built and tested at Layer 1, with one `dockerproofs` boot of the runtime image against a stand-in Egret. **Go module:** `github.com/baori-ai/baori/runtime` (`runtime/internal/egret`), Go 1.26, standard library only. **Source:** `runtime/internal/egret`, command `runtime/cmd/connector`.

## What it is for

The Egret control-plane connector is the server-path link between a server a customer runs and the Egret control plane (Egret build-brief section 36). It is its own control-plane module, separate from the vendor connectors in `runtime/internal/connector`, which it never imports. The link is outbound only: the connector opens every connection to Egret over HTTPS and never listens for an inbound one, so the operator opens no inbound port.

## Enrolment and the two fingerprints

The install command carries an enrolment code. The connector makes an ECDSA P-256 key pair on the server, persists it on durable storage, sends the public key with the code, and shows two fingerprints at stderr: the server key and Egret's pinned document key. A person confirms both out of band against what Egret shows. The connector never confirms the values it computed itself: it trusts only when the operator supplies the expected fingerprints (`BAORI_EXPECT_SERVER_FINGERPRINT` and `BAORI_EXPECT_DOCUMENT_FINGERPRINT`) and both match. An abandoned or declined enrolment stays untrusted, applies nothing, and a re-run cannot grant trust without a fresh confirmation.

## The managed secret store, per environment

The enrolment code and the pinned Egret document key come from a managed secret store, mounted as files and read through the `_FILE` form of each configuration key (`BAORI_ENROL_CODE_FILE`, `BAORI_EGRET_DOCUMENT_KEY_FILE`). Each environment documents its own value. The last applied sequence numbers and hashes and the signed documents the connector holds live on a durable volume (`BAORI_CONNECTOR_STATE` on `/var/lib/connector`), not on a tmpfs, so a restart never re-accepts an older document.

## Signed sync, never older, the closed action list

Every outbound request is signed with the server key over method, path, body hash, time and a one-time number; the seen-number set is bounded and evicts past the sixty-second tolerance. Desired-state documents and permission snapshots are verified against the pinned keys, which change only by a root-signed rotation, and a document or a rotation not newer than the last applied is refused. The connector runs only a closed list of actions through the Runner seam, with no shell and no free path, and keeps a local timestamped audit record of every state-changing action. Observed state leaves the server as codes, numbers, identifiers and times alone.

## Ports

`runtime-server` publishes host port 4317 and `connector-runtime` publishes host port 4318, so both profiles can run on one host.
