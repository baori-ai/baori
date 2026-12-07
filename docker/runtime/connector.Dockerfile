# The Egret control-plane connector image: the one std-lib Go connector command on a small non-root base. It runs
# beside the runtime server, enrols with Egret, syncs observed state outbound over HTTPS, and applies signed documents
# through the closed action list. Build from the repo root:
#   docker build -f docker/runtime/connector.Dockerfile -t baori-connector .
# Behind a TLS-inspecting proxy, add its CA to the build stage only (never the image): set BAORI_DOCKER_EXTRA_CA to the
# PEM file for npm run test:dockerproofs, or pass --build-context extra-ca=<folder> --build-arg EXTRA_CA_FILE=<file.pem>.

# extra-ca is empty unless a build context of that name is given; EXTRA_CA_FILE names the one PEM file in it to trust.
FROM scratch AS extra-ca

# Behind a TLS-inspecting proxy, add its CA to the build stage that reaches the network (never the final image):
#   docker buildx build --build-context extra-ca=<folder> --build-arg EXTRA_CA_FILE=<file.pem> ...

# extra-ca is empty unless a build context of that name is given; EXTRA_CA_FILE names the one PEM file in it to trust.
FROM scratch AS extra-ca

FROM golang:1.27-bookworm AS build
ARG EXTRA_CA_FILE=""
RUN --mount=type=bind,from=extra-ca,target=/extra-ca \
    if [ -n "$EXTRA_CA_FILE" ]; then \
      cp "/extra-ca/$EXTRA_CA_FILE" /usr/local/share/ca-certificates/extra-ca.crt && update-ca-certificates; \
    fi
WORKDIR /src/runtime
COPY runtime/go.mod runtime/go.sum ./
RUN go mod download
COPY runtime ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/connector ./cmd/connector && mkdir -p /out/state /out/applied /out/policy-feed

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/connector /connector
# The durable state directory, the applied settings directory and the policy feed directory are owned by the
# connector's user, so the connector-state, connector-applied and policy-feed volumes mounted here are writable. The
# policy feed is written at mode 0600 and the guard reads it only when it owns it, so the connector runs as the runtime
# image's user, 2000.
COPY --from=build --chown=2000:2000 /out/state /var/lib/connector
COPY --from=build --chown=2000:2000 /out/applied /var/lib/connector-applied
COPY --from=build --chown=2000:2000 /out/policy-feed /var/lib/policy-feed
# A fixed non-root user; the connector is outbound only and binds its health endpoint on the loopback alone.
USER 2000:2000
HEALTHCHECK --interval=2s --timeout=3s --retries=30 CMD ["/connector", "health"]
ENTRYPOINT ["/connector"]
