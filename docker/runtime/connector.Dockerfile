# The Egret control-plane connector image: the one std-lib Go connector command on a small non-root base. It runs
# beside the runtime server, enrols with Egret, syncs observed state outbound over HTTPS, and applies signed documents
# through the closed action list. Build from the repo root:
#   docker build -f docker/runtime/connector.Dockerfile -t baori-connector .

FROM golang:1.27-bookworm AS build
WORKDIR /src/runtime
COPY runtime/go.mod runtime/go.sum ./
RUN go mod download
COPY runtime ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/connector ./cmd/connector && mkdir -p /out/state /out/policy-feed

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/connector /connector
# The durable state directory and the policy feed directory are owned by the connector's user, so the connector-state
# and policy-feed volumes mounted here are writable. The policy feed is written at mode 0600 and the guard reads it
# only when it owns it, so the connector runs as the runtime image's user, 2000.
COPY --from=build --chown=2000:2000 /out/state /var/lib/connector
COPY --from=build --chown=2000:2000 /out/policy-feed /var/lib/policy-feed
# A fixed non-root user; the connector is outbound only and binds its health endpoint on the loopback alone.
USER 2000:2000
HEALTHCHECK --interval=2s --timeout=3s --retries=30 CMD ["/connector", "health"]
ENTRYPOINT ["/connector"]
