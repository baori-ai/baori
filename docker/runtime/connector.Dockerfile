# The Egret control-plane connector image: the one std-lib Go connector command on a small non-root base. It runs
# beside the runtime server, enrols with Egret, and syncs observed state outbound over HTTPS. Build from the repo root:
#   docker build -f docker/runtime/connector.Dockerfile -t baori-connector .

FROM golang:1.26-bookworm AS build
WORKDIR /src/runtime
COPY runtime/go.mod runtime/go.sum ./
RUN go mod download
COPY runtime ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/connector ./cmd/connector

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/connector /connector
# A fixed non-root user; the connector is outbound only and binds nothing.
USER 65532:65532
ENTRYPOINT ["/connector"]
