# The stand-in Egret for the compose connector profile (Egret build-brief section 36): a test image that issues
# single-use enrolment codes, takes the connector's enrol request and signed syncs, and answers with desired-state
# documents signed by a test document key. It is never part of a release. Build from the repo root:
#   docker build -f docker/runtime/standin-egret.Dockerfile -t baori-stand-in-egret .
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
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/standinegret ./cmd/standinegret

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/standinegret /standinegret
USER 65532:65532
EXPOSE 8443
ENTRYPOINT ["/standinegret"]
