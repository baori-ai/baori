# Checking plans, manifests and events

Anyone holding a plan, a manifest or an event can ask the contract "is this valid?" and get either "yes" or a list of problems, each saying where it is and what is wrong. The build uses the same check and prints the same message, so a developer sees the problem in words they can act on.

The same package also walks a plan step by step, including parallel groups, sub-agents and fallbacks, which is what the view and the tests use to go through every box.
