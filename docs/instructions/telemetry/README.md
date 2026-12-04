# Traces in Langfuse or Grafana

From a running agent to its traces in Langfuse or Grafana in five minutes. The guard exports one OpenTelemetry trace per run, in the GenAI semantic conventions, over OTLP/HTTP JSON. Nothing is exported until one `otlp` connection is declared.

## What a trace holds

- `invoke_agent <agent>`: the run, from start to end, with its outcome. A failed run carries its error code, never the error text.
- `baori.step <path>`: each step, with its kind and status.
- `chat <model>`: each model attempt, with `gen_ai.provider.name`, `gen_ai.request.model` and the token counts.
- `execute_tool <tool>`: each connector tool call, with its outcome. A tool the project wrote has none, and a run on fakes (`baori dev`) has none, because no connector is called.
- `baori.approval`: each approval, from its request to its answer or expiry.

The spans follow the GenAI conventions at the schema url `https://opentelemetry.io/schemas/1.37.0`.

With `captureContent` off, the default, no span holds a prompt, an answer, an input, an output, a subject id, a personal field, a header or a key. To keep content, set it on the agent:

```yaml
data:
  captureContent: true
```

Then the run's input and each step's output are added, with a subject id shown as its digest and a personal field as `hidden:personal`, as in the events. `RUN_STARTED` keeps the run input only with it on.

## Langfuse

1. **Start Langfuse locally**, pinned:

   ```sh
   curl -fsSLo docker-compose.yml https://raw.githubusercontent.com/langfuse/langfuse/v4.82.0/docker-compose.yml
   LANGFUSE_IMAGE_TAG=4.82.0 docker compose up -d
   ```

   You should see Langfuse at http://localhost:3000. Sign up, create a project and copy its public and secret keys.

2. **Put the auth header in `.env`.** It is `Basic` and the base64 of `public:secret`:

   ```sh
   echo "LANGFUSE_AUTH=Basic $(printf 'pk-lf-...:sk-lf-...' | base64)" >> .env
   ```

3. **Declare the connection** in `config/connections.ts`:

   ```ts
   traces: {
     driver: 'otlp',
     url: 'http://localhost:3000/api/public/otel',
     headers: { authorization: env('LANGFUSE_AUTH') },
   },
   ```

   For Langfuse Cloud the url is `https://cloud.langfuse.com/api/public/otel`.

4. **Build and start**: `npx baori build`, then `npx baori dev`. You should see `the guard exports each run's trace` with `connection=traces` in the guard's log.

5. **Run the agent once** and open Tracing in Langfuse. You should see one trace named `invoke_agent <agent>` with its steps under it.

## Grafana

1. **Start Grafana with Tempo and a collector**, pinned:

   ```sh
   docker run -d --name lgtm -p 3000:3000 -p 4318:4318 grafana/otel-lgtm:0.41.0
   ```

   You should see Grafana at http://localhost:3000 (admin, admin).

2. **Declare the connection** in `config/connections.ts`. The local collector needs no header:

   ```ts
   traces: { driver: 'otlp', url: 'http://localhost:4318' },
   ```

   For Grafana Cloud, use the OTLP endpoint of your stack, such as `https://otlp-gateway-prod-eu-west-2.grafana.net/otlp`, with `headers: { authorization: env('GRAFANA_OTLP_AUTH') }`, the `Basic` base64 of the instance id and a token.

3. **Build and start**: `npx baori build`, then `npx baori dev`. You should see `the guard exports each run's trace` in the guard's log.

4. **Run the agent once**, open Explore, choose Tempo and search by service name `baori-guard`. You should see the run's trace.

## The pinned versions

Read on the vendors' own pages on 17 November 2026:

- Langfuse `v4.82.0`, the latest release on https://github.com/langfuse/langfuse/releases/latest (published 17 November 2026). Its `docker-compose.yml` reads `LANGFUSE_IMAGE_TAG` to pin the web, worker and gateway images to one release, so the command above sets it. The OTLP endpoint is `/api/public/otel` with a `Basic` header, as https://langfuse.com/integrations/native/opentelemetry states; that page also names an optional `x-langfuse-ingestion-version: 4` header for real-time ingestion in Langfuse 4, which a connection can add to its `headers`.
- grafana/otel-lgtm `0.41.0`, the latest release on https://github.com/grafana/docker-otel-lgtm/releases/latest (published 13 November 2026), with the image tag `0.41.0` on Docker Hub.

## When no trace arrives

5. **Read the guard's log.** `trace export dropped a trace` names the connection and why. `reason=unreachable` means no collector answered at the url: check it is running and the host and port are right. A `status` is the collector's answer: 401 or 403 is the auth header, 404 is the url's path (the guard adds `/v1/traces` to it). `partly dropped` means the collector refused some spans. No line at all means the connection is not declared, or the build was not run after declaring it.

## The rules

- The url is a plain setting: its host joins the connection's hosts, and the guard sends traces only to that host and port. A collector on a private network or this machine is reached only at its exact declared host and port. Plain `http` is accepted only for `localhost`.
- Auth headers are read through `env()` only and sent only to the collector. They never appear in a span, an event or a log line.
- A collector that is down, slow or refusing never fails, delays or blocks a run. A send is retried up to 4 times after a 429, 502, 503 or 504, honouring `Retry-After`, then dropped with one log line. Transport errors, when no collector answers, are retried the same way; after that the traces that end in the next 30 seconds are dropped at once, each with its own line, so every line comes within a minute of its run. When the guard stops, waiting traces get two seconds, and the rest are dropped with one log line.
- The guard sends traces with no OpenTelemetry SDK: a small OTLP/HTTP JSON sender on the standard library.
