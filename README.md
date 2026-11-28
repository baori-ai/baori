# Baori

Build agents your team can understand and control.

Baori is a framework for production AI agents. You write steps and a flow in TypeScript, declare what the agent may do in `agent.yaml`, and a Go runtime (the guard) runs it: keys held, calls fenced, risky actions approved by a person, every step visible on a living view, and the evidence kept.

A baori is a stepwell: steps that lead people down to something powerful and essential. Baori gives developers understandable steps to reach the power of AI.

## Status

Design complete, first slice in progress. Nothing here is released yet.

- `docs/requirements.md`: the full requirements, the one document to read first.
- `docs/launch-scope.md`: the ten items that ship before the public launch, with what exists today.
- `packages/contract`: the contract everything meets at: JSON Schemas for the plan, `agent.yaml` and the event stream, with the refund agent as the hand-written example and tests that validate it.

## Try it

```bash
npm install
npm run build
cd examples/acme-shop/agents
npm run dev
```

This needs Go, as it builds the guard, and no key. It prints a command that starts a refund on fakes, which pauses for an approval, and a command that answers it. See [the CLI](docs/modules/framework/features/cli/business.md). It runs on Mac and Linux only, from a clone of this repository, and `kill -9` on it leaves its guard running. See [its limits](docs/modules/framework/features/cli/business.md#limits).

## Working in this repository

```bash
npm install
npm test --workspace packages/contract
```

Node 25 or later. Go 1.26 or later for the runtime.

### Building behind a TLS-inspecting proxy

A proxy that re-signs TLS breaks `dnf install` in the runtime image's amazonlinux stage and Go module downloads in its
golang stage, since neither trusts the proxy's CA. Keep `docker/runtime/Dockerfile` as it is and build from a local copy
outside the repository that adds the CA to both stages through a named build context:

```bash
# In ~/proxy-build/Dockerfile, a copy of docker/runtime/Dockerfile, add to the golang and amazonlinux stages:
#   COPY --from=proxyca proxy-ca.pem /etc/pki/ca-trust/source/anchors/proxy-ca.pem   (amazonlinux, then update-ca-trust)
#   COPY --from=proxyca proxy-ca.pem /usr/local/share/ca-certificates/proxy-ca.crt  (golang, then update-ca-certificates)
docker buildx build --build-context proxyca=$HOME/proxy-ca -f ~/proxy-build/Dockerfile .
```

For `go` on the host, point it at the CA with `SSL_CERT_FILE=$HOME/proxy-ca/proxy-ca.pem`, or set `GOPROXY` to a module
proxy the network allows. Never commit the corporate CA or a Dockerfile that names it.

## Licence

MIT.
