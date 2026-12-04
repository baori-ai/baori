# The CLI

The `baori` command is how a developer gets from an agent's files to a run. `baori build` turns every agent under `app/` into a plan. `baori dev` also starts the guard and the worker on fakes and prints what to do next, so a developer can follow one printed command to a run that pauses for an approval, answer it with a second printed command, and watch it finish with no key and no tokens.

From `examples/acme-shop`, `npm run dev` starts the 140 EUR refund: it pauses at `largeRefund`, one answer carries it to the end, and `fourEyes` skips.

The block's first line links the living view, the page where a person watches the run. `baori explain <agent>` prints a built plan's own sentences as one paragraph. `baori story <run> --url <View link>` saves a finished run on fakes as one HTML file that tells it as a story offline, the same file the living view's Save the story writes. While dev runs, a `baori build` from any terminal lands a new plan with no restart: waiting approvals survive, runs keep the worker they started on, and new runs use the new one.

Dev runs on this machine only, on fakes only. Nothing offers live mode or a remote address.

## Limits

- Mac and Linux only. The stop behaviour is not promised on Windows.
- Dev needs a clone of this repository and Go, as it builds the guard from `runtime/`. In a project outside the repository, `baori dev` stops with `runtime-missing`.
- A project outside the repository needs a real install of Baori, with real folders in `node_modules`. With a symlinked install, as `npm link` makes, `baori build` and `baori dev` stop with `evaluator-stopped`, naming `ERR_ACCESS_DENIED`: [TD-01M6JZ2QWXSY9VHVR9J8H7ANW6](../../../../instructions/tech-debt/TD-01M6JZ2QWXSY9VHVR9J8H7ANW6.md).
- `kill -9` (SIGKILL) on `baori dev` runs no exit hook, so the guard is left running. Stop it by its process id.
- A SIGHUP sent to the `npm run dev` process alone does not stop anything: dev, the guard and the sealed child keep running, as npm does not pass it on. Closing the terminal signals the whole group, and Ctrl+C works.
- A repeated order fails in one dev. Play takes the next of the demo's four samples, so the fifth repeats order A-1001, and the printed command always starts A-1001. The guard's unique rule allows one refund per order, so that run asks for its approval and then fails at the refund, and its failure line says why and that removing `storage/baori.db` resets it, as the claim outlives a restart of dev.
- A rebuild the guard keeps refusing, such as two plan files for one agent, is tried five times and then named in one sentence. Dev then waits for the next build.
- A sample that fails the agent's input schema does not stop dev. Dev still boots and prints it, and the printed command gets a 400 naming the field.

- `baori entries:list` prints every way in, and `baori dev` prints the same table under the view link, or says nothing is reachable. `baori key:create`, `key:list` and `key:revoke` make, show and remove keys; a key is printed once and only its hash is kept. `baori build --target <name>` refuses an open route for anywhere but this machine.

Technical detail is in [technical.md](technical.md), and each command and flag in [api.md](api.md).

## After Ctrl+C

- Ctrl+C stops dev and the guard. It deletes nothing.
- A paused approval is still waiting when dev starts again.
- An answered run keeps its result.
- Runs live in `storage/baori.db` and outlive a restart: a run that was still running is picked up from its record.
