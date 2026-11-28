---
id: "TD-01M6P9JT3SZVSCS6E8EPN00PDK"
title: "A sealed tool can still signal the front and any process of the same user"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "packages/baori/api.md"
  - "packages/baori/src/worker/sealed/channel.ts"
found_in:
  change: "01M6NMPKCAZH3ZXR5FAAFA6Z0N"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "74e24991-53bc-43c7-9fba-c152607fac47"
created_at: "2026-11-05T16:44:57.308Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A sealed tool still reaches parts of its own process that `packages/baori/src/worker/sealed/channel.ts` says it never finds. Measured on Node 25.8.1 on the real worker, by the second review pass:

- A tool that replaces `process.nextTick` hears every later call message whole: `/execute` bodies with their input and context, from any other call. `tappedRead` wraps whatever it finds there, and the tool's function gets `(receive, message)`.
- A tool that defines an accessor on `process.nextTick` runs inside the read window, where `process.channel` and `process.disconnect` are shown. The probe saw both. From reading, not run: `process.connected` can be set there. This is against the words of AC-11, "none is reachable", and the doc comment on `tappedRead`.
- `process._getActiveHandles()` returns a `Pipe`. That it is the channel's is inferred, not checked.
- `process.kill(process.ppid, 0)` succeeds. Node's permission model does not gate signals, so a tool can signal the front and any process of the same user. From reading, not sent: `SIGKILL` would take the front with it.

## Why it is not fixed here

It is the same class as TD-01M6NW5GDS2G52W9ZHA0SA4KZM, the forged reply through file descriptor 3: FR-39 keeps the promise at a seat belt for trusted code, and project code is trusted on fakes. Nothing here goes past the machine.

## Follow-up

The owner accepted this as a named limit, with no code change (D-01M6P9QH9QVBRS6638PZ18JTXE), and `packages/baori/api.md` states it: a tool in the sealed child can hook `process.nextTick`, hear a later `/execute` whole, and see `process.channel` and `process.disconnect` during the read, and `process.kill(process.ppid, 0)` works. Tools share a process with the code answering them, so this is no wall against hostile code. AC-11 holds for code that looks, not code that hooks. The sandbox step before live mode must not rely on any of this.

## Why it stays open after the hardening sweep (8 November 2026)

The sweep before live money found no fix to build now that is not the sandbox step:

- Hearing a later `/execute` through a hooked `process.nextTick`, and seeing the channel during the read, end only when no later call runs in the tool's process. That is one sealed child per call, which breaks fake systems that keep state across calls in the one child (see TD-01M6NW5GDS2G52W9ZHA0SA4KZM).
- `process.kill` is not gated by Node's permission model at all, on any flag Node 25 has; only an operating system boundary (another user, a container) stops a signal.
- RL-a00e puts the sandbox after the milestone.

A half fix is not shipped: the limit stays stated in `packages/baori/api.md`, and nothing describes the worker as sealed against these routes.

## Narrowed by hardening sweep 2 (14 November 2026): open on signals only

The nextTick, read window and Pipe routes are closed: each call runs in its own sealed child, used once, so no later call is read in the process a tool ran in (TD-01M6NW5GDS2G52W9ZHA0SA4KZM, closed). Tests in `packages/baori/test/worker-sealed-attacks.test.ts` perform each route and are refused: `AC-15: a sealed tool that hooks process.nextTick hears no later /execute` and `AC-15: a sealed tool that taps the channel pipe cannot reach a later read window`.

The agreed fix does not close signals, and this entry records why rather than half fixing it. `process.kill` is not gated by Node's permission model on any flag Node 25 has, so a sealed tool can still send a signal to the front and to any process of the same user. Only an operating system boundary stops that: another user, or a container. `AC-16: TD-01M6P9JT3S stays open on signals, process.kill(process.ppid, 0) still succeeds from a sealed tool` pins today's behaviour, so the day it changes the test says so. The sandbox step before live mode must put the sealed processes behind such a boundary.

## Why it stays open after the loose ends change (17 November 2026)

No mechanism closes the signal route on every supported platform, macOS and Linux, without privilege, so under ruling R2 and D-01M6P9QH9QVBRS6638PZ18JTXE this stays open and no JavaScript patch is shipped: replacing `process.kill` in the child is bypassable through `process._debugProcess` and other built-ins, a half fix. Sources read on 17 November 2026:

- Node's permission model page (nodejs.org/api/permissions.html, docs for v26.13.1) lists what the model restricts: native modules, network, child process, worker threads, inspector, file system, WASI, FFI and OpenSSL store loaders. Signals are not on the list. Its section on `process._debugProcess()` says that cross-process signalling is an operating system capability, not gated by any permission scope, and that restricting it is the operator's job: separate OS users per process, OS-level process isolation, or seccomp and AppArmor profiles on Linux.
- Node's process page (nodejs.org/api/process.html) describes `process.kill` as a plain signal sender, like the kill system call, with no permission check.
- Linux kill(2) (man7.org/linux/man-pages/man2/kill.2.html): a sender needs CAP_KILL in the target's user namespace, or its real or effective user id must equal the target's real or saved set-user-id. A child of the same user passes.
- macOS kill(2) (the installed man page): the sender's real or effective user id must match the receiver's, or the sender must be the super-user. A child of the same user passes.
- Running the sealed child as another uid needs `setuid`, which needs root on both systems. A PID namespace (man7.org pid_namespaces(7)) hides the front from the child, but exists on Linux only and, without root, needs an unprivileged user namespace (user_namespaces(7)), which some distributions turn off. seccomp is Linux only. On macOS, `sandbox-exec` is marked deprecated in its own man page, so it is not a supported mechanism.

What holds today: `AC-54: TD-01M6P9JT3S stays open, a sealed tool runs as the front's user and still signals it` in `packages/baori/test/worker-sealed-attacks.test.ts` pins that the sealed child shares the front's uid and that `process.kill(process.ppid, 0)` succeeds, beside the AC-16 pin. The day an OS boundary is added, these tests fail and say so.

What an operator does instead:

- Run the guard and the worker as a dedicated OS user that runs nothing else, so a signal reaches only those processes.
- Or run them in a container, one per project, so a signal reaches nothing outside it.
- Or, on Linux, start the worker in its own PID namespace (for example `unshare --user --pid --fork` where unprivileged user namespaces are allowed), so the front's pid is not visible.
- Keep the sandbox step before live mode: live mode must put the sealed processes behind one of these boundaries, and nothing describes the worker as sealed against signals.

## Ruling R2 recorded (change 01M8GHKMM2QRQEVQD6NTV1MG49)

This entry stays open under D-01M6P9QH9QVBRS6638PZ18JTXE and ruling R2, recorded at decisions:1084 of `docs/decisions-during-build.md`. No JavaScript half fix is made: replacing `process.kill` in the child is bypassable and would read as a wall that is not there. The pins at `packages/baori/test/worker-sealed-attacks.test.ts` lines 66 and 75 stay as they are, so the day an operating system boundary exists they fail and say so.
