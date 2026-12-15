# Build stage: pinned Go toolchain (PLAN.md §3). Includes gcc, so -race
# works in the test container too.
FROM golang:1.27-trixie@sha256:6fe2543c0b54c17b8b2f76b53fa15c6b4136bcf5bbb2f3f142546d688ca39ae8 AS build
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
# -s -w to drop debug info. -X injects the VERSION file's content as
# about.Version (§9); the mockapi binary does not link internal/about,
# so the flag is a no-op there.
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)" -o /out/dashboard ./cmd/dashboard
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/sigurs/home-dashboard/internal/about.Version=$(cat VERSION)" -o /out/mockapi ./cmd/mockapi

# Runtime stage: digest pinned at first pull (recorded in NOTES.md).
FROM gcr.io/distroless/static-debian13:nonroot@sha256:89e00a7e78df216bcbf495e7f43135f03ddbd3e98024a4104731872d6c8cf3c6 AS dashboard
COPY --from=build /out/dashboard /dashboard
# Links the image published to ghcr.io (see the workflow) to its repository.
LABEL org.opencontainers.image.source="https://github.com/Sigurs/home-dashboard"
USER 65532
EXPOSE 8080
ENTRYPOINT ["/dashboard"]

# The local test double (phase 6, §10): same pinned base, same hardening,
# different binary and port.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:89e00a7e78df216bcbf495e7f43135f03ddbd3e98024a4104731872d6c8cf3c6 AS mockapi
COPY --from=build /out/mockapi /mockapi
USER 65532
EXPOSE 8081
ENTRYPOINT ["/mockapi"]