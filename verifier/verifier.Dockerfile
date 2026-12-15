# syntax=docker/dockerfile:1.7
# Builds the committee verifier from the self-contained ./verifier Go module:
# the image depends on verifier/go.mod + go.sum only (plus the local ../contracts
# replace target), not on the root module.
FROM golang:1.27.3-alpine@sha256:d200d2dd76b03a99b52651fd1325aff7dcd35422c35c01bac56571b0507f3deb AS builder

# Layer 1: download dependencies first to leverage Docker layer caching.
# contracts is copied to /build/contracts because verifier/go.mod replaces
# contracts/v2 with ../contracts (relative to /build/verifier).
WORKDIR /build/verifier
COPY verifier/go.mod verifier/go.sum ./
COPY ./contracts /build/contracts
RUN --mount=type=cache,target=/go/pkg/mod,id=canton-go-mod \
    go mod download

# Layer 2: build the application
COPY verifier/ ./
RUN --mount=type=cache,target=/root/.cache/go-build,id=canton-go-build \
    --mount=type=cache,target=/go/pkg/mod,id=canton-go-mod \
    CGO_ENABLED=0 go build -ldflags='-s -w' -o /bin/committeeverifier ./cmd/committeeverifier

FROM alpine:3.24.3@sha256:be2656061b536c1883c4034790e21d0a09c5aaaf51968b89368a3c0371ea2c9a

RUN apk --no-cache add ca-certificates

COPY --from=builder /bin/committeeverifier /bin/

CMD ["/bin/committeeverifier"]
