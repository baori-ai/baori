# The compiled plan

An agent's code and its `agent.yaml` are compiled into one plan. The plan is the single description of what the agent will do, in order: which steps run, what each one reads, when it is skipped, what happens if it fails, and how much it may spend.

Two things read the plan and nothing else: the runtime, which runs it, and the living view, which draws it. Because both read the same document, the picture can never show something the agent will not do.

Every step has a title, the words a person reads under its box ("Large refund when order total is over 100"). The promise that a plan read top to bottom is a paragraph a support lead or an auditor can follow stays open: derived titles are short and do not yet say who approves, the currency or the limit, and [the follow-up issue](https://github.com/baori-ai/baori/issues/5) tracks making them read better.

Nobody writes a plan in a project. The build produces it, at zero tokens.
