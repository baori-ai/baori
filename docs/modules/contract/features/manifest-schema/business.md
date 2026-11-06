# The manifest (agent.yaml)

Every agent has one YAML file next to its code that says what the agent is and what it may do. It reads like a permission slip: its job, who owns it, how risky it is, which tools it may use and whether each one only reads or also writes, which secrets may go to which hosts, who approves what, and how much it may spend per run and per month.

The manifest declares; the build checks the code against it; the runtime refuses anything it does not list. Used but not declared fails the build. Declared but unused is a warning.

The `risk` level is operational risk (low, medium, high). It sets safer defaults and is never an AI Act category.

The contract defines what a valid manifest looks like, so an editor can autocomplete it through the schema line at the top of the file.

Three parts are worth naming. `knowledge` and `memory` are reserved for later and refuse any field until those fields are designed. `metadata` is the one place a package can add its own fields, and it accepts anything.
