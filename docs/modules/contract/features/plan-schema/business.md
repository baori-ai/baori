# The compiled plan

An agent's code and its `agent.yaml` are compiled into one plan. The plan is the single description of what the agent will do, in order: which steps run, what each one reads, when it is skipped, what happens if it fails, and how much it may spend.

Two things read the plan and nothing else: the runtime, which runs it, and the living view, which draws it. Because both read the same document, the picture can never show something the agent will not do.

Every step has a title, the words a person reads under its box ("When order total is over 100, support lead approves within 2 days"). Read top to bottom, a plan's titles are a paragraph a support lead or an auditor can follow: what happens, who approves, above what limit and by when, with no code to open. A title does not name a currency.

Nobody writes a plan in a project. The build produces it, at zero tokens.
