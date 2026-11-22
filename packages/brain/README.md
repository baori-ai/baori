# @baori/brain

The Brain's first part, See, as a Baori module. Three agents keep a picture of the business, read only: `intake`
files each happening on a thing every 15 minutes, `watch` flags things held too long and happenings no agent handles
each day, and `brief` writes the weekly brief on Monday. They use only tools of the built-in `baori` connection.

```ts
import { entry } from 'baori'

import { scheduleBrain } from '@baori/brain'
import Brief from '@baori/brain/app/brain/agents/brief/Brief.js'
import Intake from '@baori/brain/app/brain/agents/intake/Intake.js'
import Watch from '@baori/brain/app/brain/agents/watch/Watch.js'

scheduleBrain(entry, { intake: Intake, watch: Watch, brief: Brief })
```

List `@baori/brain` in the `modules` of `baori.config.ts`. See [the Brain instructions](../../docs/instructions/brain/README.md)
and [the Brain module](../../docs/modules/brain/index/summary.md) for the tools, the board and retention.

## Install

```sh
npm install @baori/brain
```
