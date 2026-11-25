# The Egret control-plane connector image: the one std-lib Go connector command on a small non-root base. It runs
# beside the runtime server, enrols with Egret, syncs observed state outbound over HTTPS, and applies signed documents
# through the closed action list. Build from the repo root:
#   docker build -f docker/runtime/connector.Dockerfile -t baori-connector .

FROM golang:1.27-bookworm AS build
WORKDIR /src/runtime
COPY runtime/go.mod runtime/go.sum ./
RUN go mod download
COPY runtime ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/connector ./cmd/connector && mkdir -p /out/state

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/connector /connector
# The durable state directory is owned by the connector's user, so the connector-state volume mounted here is writable.
COPY --from=build --chown=65532:65532 /out/state /var/lib/connector
# A fixed non-root user; the connector is outbound only and binds its health endpoint on the loopback alone.
USER 65532:65532
HEALTHCHECK --interval=2s --timeout=3s --retries=30 CMD ["/connector", "health"]
ENTRYPOINT ["/connector"]
