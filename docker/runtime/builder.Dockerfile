# The server builder image (I18): Node and builder.mjs, nothing else. The connector runs one container of it per build
# under a VM-class runtime (gVisor runsc by default, Kata accepted) as user 2000 with a read-only root, quotas, the
# build's scratch volume at /build and the build's internal network, whose only way out is the egress proxy to the
# package registry. No secret, connection key or BAORI_* value is ever in it. Build from the repo root:
#   docker build -f docker/runtime/builder.Dockerfile -t baori-builder .

FROM node:24-bookworm-slim
# /build is owned by the build user, so a new scratch volume mounted there starts owned by it too.
RUN install -d -o 2000 -g 2000 /build && install -d /opt/builder
COPY docker/runtime/builder.mjs /opt/builder/builder.mjs
USER 2000:2000
WORKDIR /build
CMD ["node", "/opt/builder/builder.mjs", "build"]
