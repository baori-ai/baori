// A stages module for the runner's own tests: the second check of the first stage fails while the third is still
// running, and the second stage must never start.
export const STAGES = [
  {
    name: 'first',
    checks: [
      { name: 'quick', run: 'node -e "process.exit(0)"', area: 'all' },
      { name: 'broken', run: 'node -e "setTimeout(() => process.exit(3), 300)"', area: 'all' },
      { name: 'slow', run: 'node -e "setTimeout(() => {}, 30000)"', area: 'all' },
    ],
  },
  {
    name: 'second',
    checks: [{ name: 'never', run: 'node -e "console.log(\'second stage ran\')"', area: 'all' }],
  },
]
