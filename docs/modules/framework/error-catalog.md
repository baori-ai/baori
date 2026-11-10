# The framework error catalog

Every error the `baori` compiler and command raise is a `BuildError`. Its `code` is one entry below and its `message` is the sentence, with the names of the line filled in. A sentence names the class first (`sibling-read` names the plan id instead), says what is wrong and ends with the fix. It never carries a stack trace, an absolute path or the content of a file. The test `every catalog entry is produced by one of the cases above` in `packages/baori/test/errors.test.ts` proves each entry is raised by at least one test.

`<place>` stands for `on line <n> of the <Agent> flow ("<title>", key <key>)`.

## Wiring

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `missing-input` | `<Class> needs <field> <place>, but no earlier step or input gives <field>. Name a step's key <field>, or give it with .with((c) => ({ <field>: ... })).` | A required input field has no source by name | Rename a key or add `.with` |
| `ambiguous-input` | `<Class> needs <field> <place>, but <a> and <b> both hold <field> there. Pick one with .with((c) => ({ <field>: c.<a>.<field> })).` | Two earlier keys (or the input) hold the field; the nearest is named first | Add `.with` |
| `type-mismatch` | `<Class> needs <field> as a <type> <place>, but <path> is a <type>. Give it with .with((c) => ({ <field>: ... })), or change the schema.` | The one source has another JSON type | Add `.with` or change a schema |
| `later-key` | `<Class> reads <path> <place>, but <key> comes later in the flow. Read only keys of earlier lines, or move this line below <key>.` | A mapping, condition, show or message reads a key set further down | Move the line or read an earlier key |
| `sibling-read` | `<Step> reads <key> inside the <group> group; move it after the group` | A mapping, condition, show, `unique` or fallback reads a key from another child of one parallel group, or that child's group id. `<Step>` is the plan id with its first letter upper-cased, not the class, since the guard gives the same sentence for a hand-written plan. It reads declared reads only | Move the line after the group |
| `unknown-key` | `<Class> reads <path> <place>, but no step of the <Agent> flow has the key <key>. Read input or the key of an earlier step.` | The key exists nowhere in the flow | Fix the path |
| `mapping-field-unknown` | `<Class> gets <field> from its mapping <place>, but its schema has no <field>. Return only <fields> from the mapping.` | A `.with` or `.output` mapping returns an extra field | Remove the field |
| `mapping-field-missing` | `<Class> needs <field> <place>, but its mapping does not give it. Add <field> to the object the mapping returns.` | A mapping leaves out a required field | Add the field |
| `unique-field` | `<Class> lists <field> under unique, but its input <place> does not take <field> from the context. Give <field> from c in the mapping, or list input fields only.` | A `unique` field cannot be resolved to a context path | Read the field from `c` |

## The flow

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `duplicate-key` | `<Class> has the key <key> <place>, which line <n> already uses. Give one of them another key with .as('...').` | Two lines produce one key | `.as(...)` on one line |
| `duplicate-id` | `<Class> is named <key> with .as <place>, but line <n> already uses <key>. Pick another name in .as('...').` | An `.as` name collides | Pick another name |
| `two-waits` | `Lines <a> and <b> of the <Agent> flow both wait without a name, so both would get the id wait. Name each wait with .as('...') on its line.` | Two waits would both be `wait` | `.as(...)` on each wait |
| `approval-without-write` | `<Class> <place> has no write after it to bind. Move it above the write it approves, or remove it.` | An approval is not followed by a write | Move or remove it |
| `approval-after-write` | `<Class> <place> needs the approval <name>, but <name> does not come before it. Move the .approval(...) line for <name> above line <n>.` | The write's `approval:` in agent.yaml names an approval that is later or absent | Move the approval up |
| `misplaced-modifier` | `.<modifier>() on line <n> applies to <kinds> lines, but line <n> is a <kind> line. Move .<modifier>() to a line it applies to.` | A modifier on a line kind it does not apply to, or before any line | Move the modifier |
| `missing-condition` | `The condition labelled '<label>' has no function. Give it as a second argument: .when('<label>', (c) => ...).` | A label was given without the condition | Add the function |
| `unreadable-condition` | `<Class> <place> has a condition too complicated to say in plain words. Write the words yourself: .when('...', (c) => ...).` (a gate's sentence says `.stopUnless('...', (c) => ...)`) | A condition with no label is not one the compiler can read as words; a quoted string with an escape (any backslash) counts as unreadable | Give it a label |
| `unknown-target` | `onFailed().alert('<target>') names a target Baori cannot read. Use '#channel' for Slack or an email address.` | The alert target has no known shape | Use `#channel` or an address |

## Classes and declarations

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `missing-property` | `<Class> has no <property>. Add <property> = z.object({ ... }) to the class.` | A tool without `input` or `output`, a code or AI step without `output`, an agent without `input` or `output` | Add the schema |
| `invalid-schema` | `<Class> has a <property> schema that JSON Schema cannot represent (<reason>). Use a Standard Schema such as z.object({ ... }) made of strings, numbers, booleans, enums, arrays and objects.` | No Standard JSON Schema interface, or a construct such as a date; never widened | Change the schema |
| `undeclared` | `<Class> is used as <name>, but app/<module>/agents/<agent>/agent.yaml does not declare it. Add <name> under <tools \| steps \| agents>:` | A tool, AI step or sub-agent is missing from agent.yaml | Declare it |
| `write-without-access` | `<Class> is declared as a write (<name>) in app/<module>/agents/<agent>/agent.yaml, but the class does not say so. Add access = 'write' to <Class>.` | agent.yaml says write, the class has no `access = 'write'` | Add the access |
| `access-narrowed` | `<Class> writes (access = 'write'), but app/<module>/agents/<agent>/agent.yaml declares <name> as a read. Declare <name> as write under tools:` | agent.yaml calls a write a read | Declare it as write |
| `manifest-widens` | `<Class> is given the host <host> in app/<module>/agents/<agent>/agent.yaml, but connections.<name> in baori.config.ts does not list it, and agent.yaml may only narrow. Remove the host, or add it to the connection.` | agent.yaml adds a host | Remove it or widen the connection |
| `no-approvers` | `<Class> has no approvers. Add approvers to the class, or under approvals.<key> in app/<module>/agents/<agent>/agent.yaml.` | Neither the class nor agent.yaml names approvers | Add approvers |
| `no-channel` | `<Class> has no channel. Add via to the class, or <name> under notifications: in app/<module>/agents/<agent>/agent.yaml.` | A notification has nowhere to go | Add a channel |
| `not-a-step` | `<Class> is not a step. Make it extend Tool, AiStep, CodeStep or Agent.` | A line names a class of the wrong kind | Extend the right base class |
| `not-an-agent` | `The export <name> of <file> is not an Agent class. Export a class that extends Agent.` | The agent module's export is not an Agent | Fix the export |
| `module-failed` | `<file> could not be loaded: importing it throws. Fix the error it throws when imported, and keep its top level free of work.` | The agent module throws when imported | Fix the module |
| `connection-hosts` | `Connection <name> in config/connections.ts lists the hosts <hosts>, but app/<module>/agents/<agent>/agent.yaml gives <SECRET> the hosts <hosts>. Make the hosts of <name> match secrets.<SECRET>.hosts.` | A tool's http connection and its secret disagree on hosts | Make them match |
| `service-mismatch` | `<Class> names the service <service>, but its tool is listed under connections.<name> in baori.config.ts. Remove service from the class, or list the tool under connections.<service>.` | A class's `service` names another system than its connection | Remove the property or move the tool |
| `no-data-class` | `<Class> and <name> under notifications: in app/<module>/agents/<agent>/agent.yaml share no data class, so the message could carry nothing. Give them at least one data class in common.` | The class and agent.yaml data classes do not overlap; the narrower set is their overlap | Share a data class |
| `sub-agent-wider` | `<Class> may not do more than <Parent>, but <excess>. Narrow app/<module>/agents/<agent>/agent.yaml so it stays within <Parent>.` | A sub-agent reaches a host, carries a risk or holds a budget above its parent | Narrow the sub-agent |
| `missing-manifest` | `The agent <agent> has no agent.yaml. Add it at app/agents/<agent>/agent.yaml or app/<module>/agents/<agent>/agent.yaml. Baori reads nothing deeper.` | No manifest | Add it |
| `invalid-manifest` | `app/<module>/agents/<agent>/agent.yaml is not a valid manifest: <problems>. Fix the field the path points to.` | `checkManifest` refused the manifest | Fix the field |

## The project layout

These stop the build before `baori.config.ts` is imported, except `missing-class-file`. In the sentences above, `app/<module>/agents/<agent>/` is the agent's real folder, and is `app/agents/<agent>/` for an agent with no module.

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `no-app-folder` | `There is no app/ folder in <root folder name>. Baori compiles an application from app/. Create app/ and move agents/ and tools/ under it, or compile from the project root.` | The root has no `app/` folder, or `app` is a file | Create `app/` and move the code under it |
| `tool-clash` | `Two tools are named <key>: <file> and <file>. Tool names are unique across the application. Rename one class and its file together, then update agent.yaml and connections in baori.config.ts.` | Two files under `app/tools/` or `app/<module>/tools/` each export a concrete top level class that directly extends `Tool` imported from `baori`, and the classes give one key. Only the tool file itself is read, so tools reaching `Tool` through a shared base, a mixin or another indirect form do not clash, and neither does a class with no name | Rename one class and its file |
| `agent-clash` | `Two agents are named <name>: <file> and <file>. Agent names are unique across the application. Rename one agent's folder and its class file together.` | Two manifests at `app/agents/<name>/` or `app/<module>/agents/<name>/` share a folder name | Rename one agent |
| `misplaced-agent` | `<file> is not where Baori reads an agent. Move the agent folder to app/agents/<name>/ or app/<module>/agents/<name>/.` | An `agent.yaml` somewhere else under `app/`, such as `app/a/b/agents/x/agent.yaml` | Move the folder |
| `reserved-module` | `<file> sits in app/<folder>/, but <folder> is reserved for code shared across modules. Pick another module name for it.` | `app/schemas/agents/x/agent.yaml` or `app/events/tools/X.ts`: a kind folder used as a module | Pick another module name |
| `missing-class-file` | `The agent <name> has no class file <path>. Add it, named exactly like this.` With `agent.ts` still in the folder it adds `Rename agent.ts to <Class>.ts.` | No file named exactly the PascalCase of the agent name beside its `agent.yaml` | Add or rename the file, or pass the `module` override |

## Evaluation and the plan

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `impure-mapping` | `<Class> has a mapping <place> that <throws \| reads the clock \| reads random numbers \| reads the environment \| reads the filesystem>. Mappings must be pure: read only c and return a value.` | The function did more than read `c`; the clock covers `Date`, `Date()`, `performance.now`, `process.hrtime` and `process.uptime`, random numbers cover `Math.random`, `crypto.randomUUID` and `crypto.getRandomValues`, the filesystem covers every read of `node:fs` | Make it pure |
| `denied` | `<Class> has a mapping <place> that reached outside the context (a file, a socket or a process), and Node's permission model refused it. Mappings must be pure: read only c and return a value.` | The child process refused a write, a socket or a process | Make it pure |
| `evaluator-stopped` | `Baori could not evaluate the mappings of <agent in file \| Class>: <it ran longer than the time limit \| it printed more output than Baori keeps \| it printed to standard output or exited early, so its answer could not be read \| it stopped because Node's permission model refused <permission> (ERR_ACCESS_DENIED) \| it stopped on <the child's error line> \| the evaluator stopped before it finished, with no error Baori could read \| it gave no result for <ref>>. The evaluator loads the agent's file and what it imports in a sealed process: it may read only the project and its packages, it has no environment and no node:sqlite, and it cannot write or open a socket. Remove or change what stopped it, and compile again.` | The child timed out, flooded its output, printed to standard output, crashed while loading the agent or a file it imports, or gave no result for a slot of the flow. The error line is the child's own, up to 300 characters, with paths made project-relative or hidden and what looks like a secret hidden | Remove or change what the reason names, such as a `node:sqlite` import, a loop or top-level work |
| `invalid-plan` | `The compiled plan of <Agent> is not valid: <problems>. Fix the class property or the flow line the path points to.` | `checkPlan` refused the compiled plan, for example an empty flow or an `.as` name that is not an id | Fix the line |

## The worker and fakes

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `misplaced-fakes` | `<file> is not where Baori reads a fake. Fakes are shared across modules: move it to app/fakes/.` | A file sits in `app/<module>/fakes/`; decision 46 rule 3 keeps fakes shared | Move it to `app/fakes/` |
| `worker-port-taken` | `The worker cannot listen on port <port>: something else holds it. Stop that process, or pass another port to startWorker, 0 for a free one.` | `startWorker` found its port in use | Free the port or pass another |
| `worker-host-not-local` | `The worker cannot listen on <host>: it runs project code for anyone who reaches its port, so it stays on this machine. Use 127.0.0.1, ::1 or localhost.` | The host is neither a parsed loopback address nor `localhost` | Use a loopback host |
| `worker-plan-mismatch` | `The plan does not fit the flow of <Class> at <step>: <why>. Compile the agent again and start the worker on the new plan.` | The plan given to `startWorker` was compiled from another flow | Compile again |
| `worker-start-failed` | `The worker's sealed process could not start: <reason>. Check that the project's files load without reading or writing anything outside the project, and start the worker again.` | The sealed process stopped before it was ready, or a project file threw as it loaded | Fix what the reason names |
| `fake-nameless-class` | `<Kind>.fake got a class with no name, and a fake crosses to the worker under the name of its class. Give the class a name.` | `AI.fake`, `Tool.fake` or `Agent.fake` got an anonymous class | Name the class |
| `fake-function-from-test` | `<Kind>.fake(<Class>) answers with a function, which cannot cross from this process to the worker. Register it in a file under app/fakes, or answer with a value here.` | `startWorker` found a function answer in the caller's registry | Move it to `app/fakes` or answer with a value |
| `fake-after-worker-start` | `A worker started from this process is running, and it took its fakes when it started. Stop it, change the fakes, and start a new worker.` | A fake or `resetFakes` was called while a worker runs | Stop the worker first |
| `worker-plans-choice` | `startWorker takes plan or plans, not both and not neither.` | `startWorker` got both, neither, or an empty `plans` | Give one |

## The CLI

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `bad-command` | `baori needs a command. Run baori build, baori dev, baori explain, baori story, baori entries:list, baori key:create, baori key:list or baori key:revoke.` or `<word> is not a baori command. Run baori build, baori dev, baori explain, baori story, baori entries:list, baori key:create, baori key:list or baori key:revoke.` | No command, or an unknown one | Run a command |
| `bad-flag` | `baori <command> has no flag <flag>. Run <usage>.`, `baori <command> takes no <word>. Run <usage>.`, `<flag> needs a value. Run <usage>.` or `<flag> takes no value. Run <usage>.` | A flag or word the command does not take | Use the usage shown |
| `bad-port` | `--port takes a port number from 0 to 65535, and <given> is not one. Pass a number, or 0 for a free port.` | A `--port` that is no port number, a host included | Pass a number |
| `no-agents` | `There is no agent under app/ in <folder>. Add app/agents/<name>/agent.yaml and its class file, then try again.` | `app/` holds no `agent.yaml` | Add an agent |
| `plans-folder-link` | `<folder> is a symbolic link, and Baori writes plans only into a real folder of this project. Remove the link and build again.` | `.baori` or `.baori/plans` is a link | Remove the link |
| `bad-samples` | `<file> is not valid JSON. Make it a JSON array holding at least one input, or remove the file.` or the same with `is not a non-empty array` | A `samples.json` dev cannot use | Fix or remove it |
| `go-missing` | `baori dev builds the guard with the Go toolchain, and go is not on your PATH. Install Go, then run baori dev again.` | No `go` to build the guard with | Install Go |
| `runtime-missing` | `baori dev builds the guard from the runtime folder of the Baori repository, and that folder is not beside this package. Run baori dev from a clone of the repository.` | Baori installed without the repository, including a project whose own `runtime/` holds another module | Use a clone, until a prebuilt guard ships |
| `guard-stopped` | `The guard stopped before it was serving: <its own words>. Fix that, then run baori dev again.` | A failed `go build`, a port taken, or a guard that exited early | What the guard said |
| `dev-part-died` | `The <worker or guard> stopped on its own (<how>), so baori dev stopped too. Read its last lines above, then run baori dev again.` | Either process ended with no signal to dev | Read its log |
| `rebuild-kept` | `The rebuild did not land, so the old plans and worker stay: <why>. Fix that, then run baori build again.` | While `baori dev` runs, a landed set of plans that cannot be read, a project that will not load, or a swap the guard refused | What the sentence says, then build again |
| `explain-no-plan` | `There is no built plan for <agent>. Run baori build first, then baori explain <agent>.` | `baori explain` with no built plan at all | Run `baori build` |
| `explain-unknown-agent` | `There is no built plan for <agent>. The built agents are <names>. If it is new, run baori build.` | `baori explain` naming an agent with no plan | Name a built agent, or build it |
| `explain-bad-plan` | `<file> is not a plan baori explain can read. Run baori build to write it again.` | A plan file that does not parse | Run `baori build` |
| `story-no-guard` | `Nothing answers at <url>. Start baori dev, then pass the View link it prints to --url.` | `baori story` with no guard at the address, or one that refuses the read | Start `baori dev`, pass its link |
| `story-not-fakes` | `This guard runs in <mode> mode. A story file holds a run's data as it is, so baori story saves only runs on fakes.` | A guard not on fakes | Save a run on fakes |
| `story-unknown-run` | `The guard has no run <run>. Runs live in its memory, so name one from this baori dev's run list.` | A run id the guard does not have | Name a run from the list |
| `story-run-open` | `Run <run> is <state>, not ended. Save its story once it has finished.` | A run still running, waiting, parked or with a pending approval | Wait for it to end |
| `story-no-template` | `The living view is not built, so there is no story template. Run npm run build, then baori story again.` | No `static/assets/story.html` in the view | Run `npm run build` |


## Entries and keys

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `reserved-key` | `<Class> has the key actor <place>, which every context keeps for who started the run. Give it another key with .as('...').` | A step keyed `actor` | `.as(...)` |
| `entry-later-kind` | `The way in <way> is not offered yet: webhooks and chat are later work. Use http, http:/path or mcp.` | `webhook` or `chat` in `entries/` | Use http or mcp |
| `entry-bad-way` | `The way in <way> is not one entry() reads. Write http, http:/path starting with a slash, or mcp.` | An unknown way or a path with no slash | Fix the way |
| `entry-bad-schedule` | `The schedule <what is wrong>.` | An hour, minute, step or zone out of range, no verb, a calendar verb with no `at()` | What the sentence says |
| `entry-bad-rate-limit` | `The rate limit '<text>' is not a whole count per sec, min, hour or day. Write it like '60/min'.` | A rate limit in another shape | Write `<count>/<per>` |
| `entry-bad-group` | `The group's <what is wrong>.` | A bad prefix or `by`, or a nested group | Fix the group |
| `entry-open-without-public` | `<route> is reached by none but is not marked .public(). ...` | `by: 'none'` with no `.public()` | Mark it or use a key |
| `entry-public-rate-limit` | `<route> is public and has a rate limit, which counts per key and a public call has none. ...` | A rate limit on a public route | Remove one |
| `entries-folder-missing` | `<agent> may be reached by <kinds> in <manifest>, but the project has no entries/ folder. ...` | A declared kind with no `entries/` | Add `entries/agents.ts` |
| `entries-file-failed` | `<file> stopped while the build ran it: <reason>. Fix the file so it only registers ways in.` | An entries file that throws or runs too long | Fix the file |
| `entry-unknown-agent` | `<file> registers a way into <Class>, which is no agent of this project. ...` | A class that is no agent | Name an agent class |
| `invalid-entries` | `The compiled entries do not match the entries schema: <problems>. This is a bug in Baori; please report it.` | A compiler bug | Report it |
| `entry-undeclared-kind` | `<file> routes <agent> by <kind>, but <manifest> does not list <kind> under entry. ...` | A route the manifest does not allow | Add the kind or remove the route |
| `entry-duplicate-path` | `Two routes claim the http path <path>: one in <file> and one in <file>. ...` | Two routes on one path, a trailing slash included | Change one path |
| `entry-reserved-path` | `<file> routes the http path <path>, which the guard keeps for itself (/, /api/, /assets/ and /mcp). ...` | A guard path | Pick another path |
| `entry-schedule-input` | `<file> schedules <agent>, but a scheduled run starts with input {} and <agent> requires <fields>. ...` | A schedule on required input | Make them optional |
| `entry-open-route-target` | `<file> marks the <kind> route <address> .public(), which only localhost dev accepts, and this build is for <target>. ...` | An open route built for another target | Remove `.public()` |
| `key-bad-name` | `A key name is lowercase words joined by hyphens, and <name> is not one. ...` | A bad key name | Rename it |
| `key-reserved` | `DEV_KEY is the built-in dev key: it cannot be made, changed or revoked. Pick another name.` | The name DEV_KEY | Pick another name |
| `key-taken` | `A key named <name> already exists and still works. ...` | A taken name | Pick another or revoke first |
| `key-bad-permission` | `<given> is not a permission. A key holds <agent>:run, <group>:* or operator, and never a bare *. ...` | No `--can`, an unknown form or a bare wildcard | Name a permission |
| `key-bad-expiry` | `--expires takes a whole number of days of 1 or more, written like 30d, and <given> is not one. ...` | `0d`, `30` or `-1d` | Write it like `30d` |
| `key-unknown` | `There is no key named <name>. Run baori key:list to see the keys.` | Revoking a name with no key | List the keys |
| `key-file-broken` | `.baori/keys.json cannot be read: <reason>. Fix or remove the file, then make the keys again.` | A broken keys file | Fix or remove it |

## Config and connections

| Code | Sentence | Cause | Fix |
| --- | --- | --- | --- |
| `env-outside-config` | `env('<KEY>') is read outside config/. Read the key in config/connections.ts and reach the system through this.connection() in the tool.` | env() called anywhere but a file of config/ loaded by the build | Move the read into config/ |
| `env-bad-key` | `The env key '<key>' is not upper case with digits and underscores. Name it like PAYMENTS_KEY.` | A key such as `key` or `2FA` | Rename the key |
| `config-file-failed` | `Loading <file> failed: <reason>` | A file of config/ threw, or the sealed child stopped | Fix the file |
| `connection-bad-name` | `<file> names a connection '<name>'. Name it in kebab-case, starting with a letter, like shop.` | A name with capitals, spaces or a leading digit | Rename it |
| `connection-unknown-driver` | `Connection <name> in <file> uses the driver '<driver>', which Baori does not know. A driver is the package @baori/<driver>; the built-in drivers are fakes, http, mcp and openapi.` | A driver name with no registry entry. The name is only text: nothing is installed or imported | Use a built-in driver, or install the driver's package |
| `connection-bad-address` | `Connection <name> in <file> needs <setting>, the address of its server, written plainly. Add <setting>: 'https://mcp.example.com/mcp'; only the key or token is read with env().` | An mcp connection with no url, a url that is not an address, or a url read through env(). The build needs the address to know the one host the key may go to | Write the address plainly |
| `connection-insecure-address` | `Connection <name> in <file> has a <setting> that is not https, so its key would travel in the clear. Use an https address; http is allowed for localhost only.` | An mcp address with a scheme other than https on a host that is not localhost or a 127 address | Use an https address |
| `connector-bad-tool-name` | `The server of connection <name> lists a tool named "<name>", which Baori cannot use: a tool name holds only letters, digits, underscore and hyphen, at most 64, with a letter in it to start on. Nothing was pinned. Ask the owner of the server to rename the tool.` | An MCP server gave a tool name with a slash, a dot, a quote, a newline, a control character or more than 64 characters, or one with no letter. The name is checked before it becomes a grant, a type or part of a file, and is printed quoted with escape characters written out | Ask the server's owner to rename the tool |
| `connector-tool-name-clash` | `The server of connection <name> lists the tools <a> and <b>, which would both be granted as <name>/<tool>. Nothing was pinned. Ask the owner of the server to rename one of them.` | Two names of one MCP server become the same kebab-case tool name, such as create_issue and createIssue | Ask the server's owner to rename one |
| `connector-bad-pin-name` | `The connection name "<name>" cannot name a pinned file. A connection is named in kebab-case, starting with a letter, like tracker; rename it in config/connections.ts.` | A connection name with a slash, a dot or a capital reached the pinned folder. The path of a pinned file is built only from a checked name and always stays inside .baori/pinned/ | Rename the connection |
| `connector-pin-unreadable` | `.baori/pinned/<name>.json, the pinned tool list of connection <name>, cannot be read. Restore it from git, or delete it and run baori build with the connection's key set to pin the list again.` | The pinned file is not JSON, does not fit the contract, or names another connection | Restore the file from git, or pin again |
| `connection-bad-setting` | `Connection <name> in <file> has the setting <setting>, but the driver <driver> takes <settings>.` or `Connection <name> in <file> gives the secret setting <setting> as a plain value. Read it with env('<KEY>') so the value stays out of every compiled file.` | A setting the driver does not accept, hosts read through env(), or a secret setting given as a plain value: the http `token`, or any header whose name contains auth, cookie, token, secret, key, password or signature. The message names the connection, the file and the setting, never the value | Remove or rename it, or read the secret with env() |
| `connection-no-hosts` | `Connection <name> in <file> states no hosts. Add hosts: ['api.example.com'], the only hosts it may reach.` | An http connection with no hosts or an empty list. An mcp connection takes the host of its address and an openapi connection the hosts of its API description, so their hosts line may be absent | State the hosts |
| `connection-bad-host` | `Connection <name> in <file> lists the host '<host>'. Write a plain host name like api.example.com, with no scheme, path or wildcard.` | A host with a scheme, a path or a wildcard. Case, a trailing dot and a default port are normalised | Write the plain name |
| `connection-tools-list` | `Connection <name> in <file> lists tools, which a connection no longer does. Remove tools and add static readonly connection = '<name>' to the tool <tools>.` | The old per-connection tools list | Declare the connection on the tool |
| `connections-both-forms` | `Both config/connections.ts and config/connections/ exist. Keep one: move every connection into the file, or one connection per file into the folder.` | Both forms at once | Keep one form |
| `connection-duplicate` | `Connection <name> is declared in both <file> and <file>. Keep one of them.` | Two files of config/connections/ naming one connection | Keep one |
| `connection-file-shape` | `<file> declares <n> connections. A file in config/connections/ declares exactly one, with one defineConnections call.` | A folder file with zero or two connections | One connection per file |
| `connection-misplaced` | `<file> calls defineConnections. Connections are declared in config/connections.ts or config/connections/ only; move the call there.` | defineConnections in another config file | Move the call |
| `connection-not-granted` | `<agent> uses the tool <tool>, which needs <name>:<access>, but app/<module>/agents/<agent>/agent.yaml does not grant it. Add <name>:<access> under connections:` | A tool's declared connection is not granted at the tool's access. Read and write are separate grants: a write grant does not cover a read tool | Add the grant |
| `connection-undeclared` | `<tool file> declares the connection <name>, which config/connections.ts does not declare. Add <name> there, or name a declared connection.` | static connection names a connection config/ does not hold | Declare it, or fix the name |
| `connection-call` | `<tool file> declares the connection <name> but calls this.connection('<other>'). ...`, `<tool file> calls this.connection('<name>') but declares no connection. ...` or `<tool file> calls this.connection() with something other than one string literal. ...` | A call that names another connection, a call with no declaration, or a name that is not one string literal. A call inside a comment or a string is ignored | Declare the connection and call it by its literal name |
| `connection-unreachable` | `this.connection('<name>') has no fake in app/fakes/<name>.ts, and this worker runs on fakes, so it reaches nothing. Add app/fakes/<name>.ts exporting <name>` or `this.connection('<name>') is called outside a running tool, so it reaches nothing.` | A tool on fakes reaching a connection with no fake file, or a call outside the worker. Nothing is sent anywhere | Add the fake |
| `connections-in-config` | `baori.config.ts still holds a connections block, which now lives in its own file. Move each connection into config/connections.ts with defineConnections, and keep only the namespace in baori.config.ts.` | The old connections block in baori.config.ts. There is no warning period and no automatic move | Move it to config/connections.ts |
| `env-not-ignored` | `The project .env is not ignored by git, so a secret in it could be committed. Add .env to .gitignore and build again.` | A .env that git does not ignore. Inside a git repo git decides, through `git check-ignore`; outside one the .gitignore patterns are read with the last match winning, so a later `!.env` counts | Add .env to .gitignore |
| `doctor-no-build` | `There is no .baori/connections.json yet. Run baori build, then baori doctor.` | baori doctor before any build | Run `baori build` |
| `doctor-bad-file` | `<file> is not a file baori doctor can read. Run baori build to write it again.` | A connections file or plan that is not valid JSON or does not match the contract | Run `baori build` |

An error inside a sub-agent keeps its code and is prefixed with the parent line: `In <Class> <place>: <sentence>`.
