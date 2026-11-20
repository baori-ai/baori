# The Baori runtime image: one image on public.ecr.aws/lambda/provided:al2023 holding the Go guard and the pinned Node
# worker. One entry (bootstrap) runs it two ways: as a Lambda image under the Runtime Interface Emulator (the default
# CMD, how Phase A proved it), and as a long-running server when the entrypoint is overridden to run bootstrap directly
# with AWS_LAMBDA_RUNTIME_API unset (how Egret's compose file runs it). Build from the repo root:
#   docker build -f docker/runtime/Dockerfile -t baori-runtime .

FROM golang:1.26-bookworm AS build
WORKDIR /src/runtime
COPY runtime/go.mod runtime/go.sum ./
RUN go mod download
COPY runtime ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/guard ./cmd/guard
COPY docker/runtime/bootstrap.go /src/bootstrap/bootstrap.go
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
COPY docker/runtime/worker.mjs /var/task/worker.mjs
RUN mkdir -p /var/task/plans && chmod +x /var/task/bootstrap /var/task/guard /var/task/node && \
    install -d -o 2000 -g 2000 /var/task/plans && chown -R 2000:2000 /var/task
# The guard serves on this port in server mode; the published port reaches it. Lambda ignores EXPOSE.
EXPOSE 4317
# A fixed non-root user so the server runs unprivileged; the guard and worker bind only loopback and ports above 1024.
USER 2000:2000
# provided:al2023 runs ${LAMBDA_TASK_ROOT}/bootstrap under the RIE; keep its own entrypoint. Compose overrides the
# entrypoint to /var/task/bootstrap directly for the server mode.
CMD [ "bootstrap" ]
