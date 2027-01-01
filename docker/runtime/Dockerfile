# The Baori runtime image: one image on public.ecr.aws/lambda/provided:al2023 holding the Go guard and the pinned Node
# worker. One entry (bootstrap, runtime/cmd/bootstrap) runs it two ways: as a Lambda image (the default CMD), where it
# streams a function address request's answer from the guard, and as a long-running server when the entrypoint is
# overridden to run bootstrap directly with AWS_LAMBDA_RUNTIME_API unset (how Egret's compose file runs it). Build from the repo root:
#   docker build -f docker/runtime/Dockerfile -t baori-runtime .
# Behind a TLS-inspecting proxy, add its CA to the two build stages that reach the network (never the runtime image):
# set BAORI_DOCKER_EXTRA_CA to the PEM file for npm run test:dockerproofs, or
#   docker buildx build --build-context extra-ca=<folder> --build-arg EXTRA_CA_FILE=<file.pem> ...
# The build gets that whole folder, so give one that holds the PEM file and nothing else.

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
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/guard ./cmd/guard && \
    CGO_ENABLED=0 GOOS=linux go build -o /out/bootstrap ./cmd/bootstrap

# A pinned Node runtime, copied in from Amazon Linux 2023 so its glibc matches the Lambda base exactly. Node and its
# shared libraries are staged together so the multi-stage copy carries everything the runtime needs.
FROM amazonlinux:2023 AS node
ARG EXTRA_CA_FILE=""
RUN --mount=type=bind,from=extra-ca,target=/extra-ca \
    if [ -n "$EXTRA_CA_FILE" ]; then \
      cp "/extra-ca/$EXTRA_CA_FILE" /etc/pki/ca-trust/source/anchors/extra-ca.pem && update-ca-trust; \
    fi
RUN dnf install -y nodejs && node --version | tee /node-version.txt && \
    mkdir -p /nodedeps && cp -L $(ldd /usr/bin/node | awk '{print $3}' | grep '^/') /nodedeps/

FROM public.ecr.aws/lambda/provided:al2023
COPY --from=build /out/guard /var/task/guard
COPY --from=build /out/bootstrap /var/task/bootstrap
COPY --from=node /usr/bin/node /var/task/node
COPY --from=node /nodedeps/ /lib64/
COPY --from=node /node-version.txt /var/task/node-version.txt
COPY docker/runtime/worker.mjs /var/task/worker.mjs
# The pace of long loops on this host: lanes, checkpoint and slice. It is Baori's own file, held by the image signature.
COPY docker/runtime/slice-policy.json /var/task/slice-policy.json
# The applied settings folder (read-only in the guard) and the guard's own state folder are owned by 2000, so a
# volume the guard mounts first starts with that owner and the connector, the same user, can write the applied file.
RUN mkdir -p /var/task/plans && chmod +x /var/task/bootstrap /var/task/guard /var/task/node && \
    install -d -o 2000 -g 2000 /var/task/plans /var/lib/policy-feed /var/lib/connector-applied /var/lib/guard && \
    chown -R 2000:2000 /var/task
# The guard serves on this port in server mode; the published port reaches it. Lambda ignores EXPOSE.
EXPOSE 4317
# Settings the bootstrap reads, with their defaults. The worker listens on the loopback inside the container only, so
# it is never published. BAORI_WORKER_PORT 0 takes any free port and the worker writes it to BAORI_WORKER_PORT_FILE.
# BAORI_GUARD_CONSOLE is an optional http(s) console address, passed to the guard as --console; it has no default.
ENV BAORI_WORKER_PORT=4318 BAORI_WORKER_PORT_FILE=/tmp/baori-worker.port
# A fixed non-root user so the server runs unprivileged; the guard and worker bind only loopback and ports above 1024.
USER 2000:2000
# provided:al2023 runs ${LAMBDA_TASK_ROOT}/bootstrap under the RIE; keep its own entrypoint. Compose overrides the
# entrypoint to /var/task/bootstrap directly for the server mode.
CMD [ "bootstrap" ]
