# Spike S2: the range of the estimate

**Status: the runner is built. The five real runs are not done, so there is no result and no number here.**

## The question

The band shows what a change will likely take. Before a project has changes of its own, that range has to come from
somewhere: five changes made from the template, by a person, with the models the template names.

## How it is measured

1. Make a project from the template and run one change on it to the end. Do this five times, each a change of its own.
2. Paqad seals what each change took in `cost.json`, in the evidence folder of the change under
   `.paqad/ledger/feature-evidence/`.
3. Run `node scripts/spike-s2.mjs <cost.json>...` with the five files.

The runner prints the p50 and the p90 of the minutes, the tokens and the price at API prices. Each is a value that was
seen, by nearest rank. It calls the table a result only when every file is a sealed run of a change of its own and
there are at least five. With fewer, with the same change twice or with a file marked `"fixture": true` it prints the
table, says that it is no result and ends with an error.

## What is still open

The five runs spend real model tokens, so the owner starts them. Until then the band keeps showing its estimate only
from the project's own past changes. The table and the date go here after the runs.
