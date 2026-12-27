# Build stage: pinned Go toolchain (PLAN.md §3). Includes gcc, so -race
# works in the test container too.
FROM golang:1.27-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
WORKDIR /src

# Copy the module file first so dependency downloads stay cached while
# source changes. (pgx and yaml/v4 since phase 2; more may arrive later.)
COPY go.mod ./
RUN go mod download

COPY . .

# Generate the license list the about package embeds (PLAN.md §9). The
# file is gitignored: every build path (image, test, lint) runs go
# generate before compiling.
RUN go generate ./...

# Static binary: CGO_ENABLED=0, -trimpath for reproducible paths,
# -s -w to drop debug info. -X injects the build argument VERSION as
# about.Version (§9); the mockapi binary does not link internal/about,
# so the flag is a no-op there. ARG comes this late so that a new version
# repeats only the two compile steps.
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/sigurs/home-dashboard/internal/about.Version=${VERSION}" -o /out/dashboard ./cmd/dashboard
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/sigurs/home-dashboard/internal/about.Version=${VERSION}" -o /out/mockapi ./cmd/mockapi

# Runtime stage: digest pinned at first pull (recorded in NOTES.md).
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS dashboard
COPY --from=build /out/dashboard /dashboard
# Links the image published to ghcr.io (see the workflow) to its repository.
LABEL org.opencontainers.image.source="https://github.com/Sigurs/home-dashboard"
USER 65532
EXPOSE 8080
ENTRYPOINT ["/dashboard"]

# The local test double (phase 6, §10): same pinned base, same hardening,
# different binary and port.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS mockapi
COPY --from=build /out/mockapi /mockapi
USER 65532
EXPOSE 8081
ENTRYPOINT ["/mockapi"]

# The SNMP test agent (openspec change snmp-host-metrics): a real snmpd with
# dummy credentials, used by the tests and the local stack only. Its state
# directory must be writable, so run it with a tmpfs on /tmp.
FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e AS snmpd
# The upgrade picks up security fixes newer than the pinned base.
RUN apk upgrade --no-cache && apk add --no-cache net-snmp
COPY internal/checks/testdata/snmpd.conf /etc/snmpd-test.conf
ENV SNMP_PERSISTENT_DIR=/tmp/snmp
USER 65532
EXPOSE 1161/udp
ENTRYPOINT ["snmpd", "-f", "-Lo", "-C", "-c", "/etc/snmpd-test.conf"]
