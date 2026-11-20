# The Phase A Lambda image: one image on public.ecr.aws/lambda/provided:al2023 whose custom runtime bootstrap starts
# the Go guard and the pinned Node worker together and answers a run under the Lambda Runtime Interface Emulator.
# Build from the repo root: docker build -f docker/lambda/Dockerfile -t baori-lambda .

FROM golang:1.26-bookworm AS build
WORKDIR /src/runtime
COPY runtime/go.mod runtime/go.sum ./
RUN go mod download
COPY runtime ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/guard ./cmd/guard
COPY docker/lambda/bootstrap.go /src/bootstrap/bootstrap.go
RUN cd /src/bootstrap && go mod init bootstrap && CGO_ENABLED=0 GOOS=linux go build -o /out/bootstrap .

# A pinned Node runtime, copied in from Amazon Linux 2023 so its glibc matches the Lambda base exactly. Node and its
# shared libraries are staged together so the multi-stage copy carries everything the runtime needs.
FROM amazonlinux:2023 AS node
RUN dnf install -y nodejs && node --version | tee /node-version.txt && \
    mkdir -p /nodedeps && cp -L $(ldd /usr/bin/node | awk '{print $3}' | grep '^/') /nodedeps/

FROM public.ecr.aws/lambda/provided:al2023
COPY --from=build /out/guard /var/task/guard
COPY --from=build /out/bootstrap /var/task/bootstrap
COPY --from=node /usr/bin/node /var/task/node
COPY --from=node /nodedeps/ /lib64/
COPY --from=node /node-version.txt /var/task/node-version.txt
COPY docker/lambda/worker.mjs /var/task/worker.mjs
RUN mkdir -p /var/task/plans && chmod +x /var/task/bootstrap /var/task/guard /var/task/node
# provided:al2023 runs ${LAMBDA_TASK_ROOT}/bootstrap under the RIE; keep its own entrypoint.
CMD [ "bootstrap" ]
