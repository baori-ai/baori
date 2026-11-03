# Retrying a step

A failed step is retried three times, then the run stops.
The writing rules ban the word "just" in prose; this line only names it.
Call `retry({ just: true })` when the flag is needed.
See [the guide](https://example.com/just-in-time) for timings.

```ts
const easy = retry(step) // code samples are not prose
```
