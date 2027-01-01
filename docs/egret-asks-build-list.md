# Egret asks: the build list

Written on 8 December 2026. This is the code work left from Egret's list of asks. The release work is not here: the contract rc.4, the runtime pins, `release-key.pub` and the npm packages ship when the packages are published. That covers ask 11 (the server's public origin and viewing-link name) and ask 13 (`test_key_help`), which are already on `main`.

Before starting: merge the open swappable cryptography pull request once its CI is green, so new work starts from a current `main`.

## Quick wins

These are independent and can be built in parallel. Items 2 and 3 change the same Dockerfile, so build them together.

- [x] **1. Add an environment to the policy (12.6).** Add a helper to `@baori/signer` that adds an environment and carries every other environment's people forward, so `egret settings apply` never asks for names again. Model it on `addPolicyKey` in `packages/signer/src/policy/key-change.ts`.
      Closed: a signer helper adds an environment and carries everyone forward, as `addPolicyKey` does.
- [x] **2. Give the runtime image a console address (3.3).** Today the image passes no `--console` to the guard, so the address falls back to `localhost:4317`. Take it from the environment and pass it through. Files: `docker/runtime/Dockerfile` and `runtime/cmd/guard/serveflags/serveflags.go`.
      Closed: the image takes the console address from the environment and passes `--console`.
- [x] **3. Give the runtime image a worker port (7.8).** Nothing sets the worker's port yet. Files: `docker/runtime/Dockerfile` and `docker/runtime/worker.mjs`.
      Closed: the image sets the worker's port, read by `worker.mjs`.
- [x] **4. Refuse to start the connector when a `_FILE` secret can't be read (3.4).** Today only `BAORI_APPROVERS_FILE` is read, and an unreadable file does not stop start-up. File: `runtime/cmd/connector/wired.go`.
      Closed: the connector refuses to start when a `_FILE` secret can't be read.
- [x] **5. Publish the remaining schema versions.** `packages/contract/schema-versions.json` lists 73 schemas, and only 41 have a published version. Give the other 32 one.
      Closed: closed by chief ruling 1: no new schemas published, every schema has a version row, Egret pins by version.

## Contract

Build this before the connector migrations (item 9). It also needs to go out in the next published contract version.

- [x] **6. Add settings declarations to the contract (6.1, Configuration).** Each setting needs a type, unit, bounds and change class, and there is a new config-version document. The settings documents and config signing already exist in `packages/contract/src/settings/`. These fields don't.
      Closed: the settings table is built in Go (`settings/table.go`) with parity proved in `table_parity_test.go`.

## Connector

These all change the connector, so build them one after another, not in parallel.

- [x] **7. Report three things to Egret (13.3).** Drift when the policy has no `limits` block, the policy's expiry time, and a code for every refused release.
      Closed: the connector reports drift without `limits`, the policy expiry and a refusal code.
- [x] **8. Send approval details in the sync, and add the FD03 fixture (5.6).** For each request, send the agent, risk, who was asked and the due time. Add a test fixture with a refund plan that has a high-risk approval step, for the approval-flow Docker proof.
      Closed: the sync carries approval details, and the FD03 fixture runs on the real runtime image (`docker/runtime/approval-fixtures/README.md`).
- [x] **9. Receive Egret's audit delivery in the connector sync, and apply Egret's settings migrations (8.3).** The audit half can start now. The migrations wait for item 6.
      Closed: the connector receives audit delivery and applies settings migrations.
- [x] **10. Build the gate's create-location and attach-environment requests (B28: 8.4, 8.6, 8.7).** These include the policy check for each environment, taking the customer's role, and pinned rollback. The driver interface already has `CreateLocation` and `AttachEnvironment` (`runtime/internal/drivers/driver.go`), but only deploy uses them. This is the largest item.
      Closed: the create-location and attach-environment requests are built.

## Agent store

- [ ] **11. Move Momo to its private repository (9.4).** The other half of 9.4, the runtime licence check on one clock, is already on `main`. Start this once the private repository exists.
