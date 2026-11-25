# The stand-in Egret for the compose connector profile (Egret build-brief section 36): a test image that issues
# single-use enrolment codes, takes the connector's enrol request and signed syncs, and answers with desired-state
# documents signed by a test document key. It is never part of a release. Build from the repo root:
#   docker build -f docker/runtime/standin-egret.Dockerfile -t baori-stand-in-egret .

FROM golang:1.27-bookworm AS build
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
