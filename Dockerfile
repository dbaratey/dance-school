FROM node:22-bookworm-slim AS ui
WORKDIR /ui
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.24-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /bin/takt ./cmd/app && \
    CGO_ENABLED=0 go build -trimpath -o /bin/mockcrm ./cmd/mockcrm

FROM debian:bookworm-slim
WORKDIR /srv
COPY --from=backend /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=backend /bin/takt /bin/mockcrm ./
COPY --from=ui /ui/dist ./web/dist
RUN mkdir -p /srv/.local && chown 65534:65534 /srv/.local
USER 65534:65534
CMD ["./takt"]
