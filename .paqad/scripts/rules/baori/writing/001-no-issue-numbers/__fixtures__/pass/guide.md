# Retries

## 2. When a step fails

A step that fails is retried three times, then the run stops.
See [the retry section](https://example.com/docs/retries#3-backoff) for the backoff.
The tool call id is `lookups.order#1`, which is a counter, not a ticket.
