# syntax=docker/dockerfile:1

# --- Stage 1: Build Frontend SPA (React + TypeScript + Vite) ---
FROM node:22-alpine AS web-builder
WORKDIR /src/web

RUN corepack enable && corepack prepare pnpm@10 --activate

COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile

COPY web/ ./
RUN pnpm build

# --- Stage 2: Build Static Go Binary with Embedded Web SPA ---
ARG GO_VERSION=1.27
FROM golang:${GO_VERSION}-alpine AS go-builder
WORKDIR /src

ARG VERSION=dev
ENV CGO_ENABLED=0 \
    GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist

RUN go build -tags embed_web -trimpath \
    -ldflags "-s -w -X github.com/nosignal0k/flow/internal/version.Version=${VERSION}" \
    -o /out/flow ./cmd/flow

# --- Stage 3: Minimal Distroless Non-Root Runtime ---
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=go-builder /out/flow /flow

USER nonroot:nonroot
EXPOSE 8080

ENTRYPOINT ["/flow"]
CMD ["serve"]
