# syntax=docker/dockerfile:1.7
ARG SERVICE=frontend

FROM node:22-alpine AS frontend-build
WORKDIR /app
RUN corepack enable
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN --mount=type=cache,id=rema-pnpm-store,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile --ignore-scripts
COPY frontend/ ./
RUN pnpm build

FROM node:22-alpine AS frontend-runtime
ENV NODE_ENV=production \
    NITRO_HOST=0.0.0.0 \
    NITRO_PORT=3000
WORKDIR /app
COPY --from=frontend-build --chown=node:node /app/.output ./.output
USER node
EXPOSE 3000
CMD ["node", ".output/server/index.mjs"]

FROM golang:1.26-alpine AS backend-build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,id=rema-go-mod,target=/go/pkg/mod go mod download
COPY backend/ ./
RUN --mount=type=cache,id=rema-go-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/rema-api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot AS backend-runtime
ENV PORT=8080
COPY --from=backend-build --chown=65532:65532 /out/rema-api /rema-api
EXPOSE 8080
USER 65532:65532
CMD ["/rema-api"]

FROM ${SERVICE}-runtime AS runtime
