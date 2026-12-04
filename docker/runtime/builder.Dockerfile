# The server builder image (I18): Node, builder.mjs and a pinned baori CLI, nothing else. The connector runs one
# container of it per build under a VM-class runtime (gVisor runsc by default, Kata accepted) as user 2000 with a
# read-only root, quotas, the build's scratch volume at /build and the build's internal network, whose only way out is
# the egress proxy to the package registry. No secret, connection key or BAORI_* value is ever in it. The verify run
# uses the baori CLI built here from this repository into /opt/runner, never the one a project's npm ci installed.
# Both stages are pinned by digest. Build from the repo root:
#   docker build -f docker/runtime/builder.Dockerfile -t baori-builder .
# Behind a TLS-inspecting proxy, add its CA to the build stage only (never the image): set BAORI_DOCKER_EXTRA_CA to the
# PEM file for npm run test:dockerproofs, or pass --build-context extra-ca=<folder> --build-arg EXTRA_CA_FILE=<file.pem>.

# extra-ca is empty unless a build context of that name is given; EXTRA_CA_FILE names the one PEM file in it to trust.
FROM scratch AS extra-ca

# Behind a TLS-inspecting proxy, add its CA to the build stage that reaches the network (never the final image):
#   docker buildx build --build-context extra-ca=<folder> --build-arg EXTRA_CA_FILE=<file.pem> ...

# extra-ca is empty unless a build context of that name is given; EXTRA_CA_FILE names the one PEM file in it to trust.
FROM scratch AS extra-ca

FROM node:25-bookworm-slim@sha256:81db02c4b671288a03915da9534dbd54f96d0e7c24d80ccc54f5b36b2e684370 AS runner
ARG EXTRA_CA_FILE=""
WORKDIR /opt/runner
COPY package.json package-lock.json tsconfig.base.json ./
COPY packages ./packages
# npm reads the CA from NODE_EXTRA_CA_CERTS for this one command only: the bind mount is never part of a layer.
RUN --mount=type=bind,from=extra-ca,target=/extra-ca \
    if [ -n "$EXTRA_CA_FILE" ]; then export NODE_EXTRA_CA_CERTS="/extra-ca/$EXTRA_CA_FILE"; fi && \
    npm ci --ignore-scripts --no-audit --no-fund && npm run build && npm prune --omit=dev --ignore-scripts

FROM node:25-bookworm-slim@sha256:81db02c4b671288a03915da9534dbd54f96d0e7c24d80ccc54f5b36b2e684370
# /build is owned by the build user, so a new scratch volume mounted there starts owned by it too.
RUN install -d -o 2000 -g 2000 /build && install -d /opt/builder
COPY --from=runner /opt/runner /opt/runner
COPY docker/runtime/builder.mjs /opt/builder/builder.mjs
USER 2000:2000
WORKDIR /build
CMD ["node", "/opt/builder/builder.mjs", "build"]
