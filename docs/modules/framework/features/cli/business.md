# The CLI

The `baori` command is how a developer gets from an agent's files to a run. `baori build` turns every agent under `app/` into a plan. `baori dev` also starts the guard and the worker on fakes and prints what to do next, so a developer can follow one printed command to a run that pauses for an approval, answer it with a second printed command, and watch it finish with no key and no tokens.

From `examples/acme-shop`, `npm run dev` starts the 140 EUR refund: it pauses at `largeRefund`, one answer carries it to the end, and `fourEyes` skips.

The page where a person watches the run comes in the next step of the build. Until then the events are on the printed address.

Dev runs on this machine only, on fakes only. Nothing offers live mode or a remote address.

Technical detail is in [technical.md](technical.md), and each command and flag in [api.md](api.md).
