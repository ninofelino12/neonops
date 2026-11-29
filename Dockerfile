# NeonOps - Multi-stage Dockerfile

# Stage 1: Build
FROM golang:1.23-alpine AS builder

RUN apk add --no-cache git make

WORKDIR /app

# Download dependencies
COPY go.mod go.sum ./
RUN go mod download

# Build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -buildvcs=false -o /neonops .

# Stage 2: Runtime
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /neonops .

# Non-root user
RUN addgroup -g 1001 neonops && \
    adduser -u 1001 -G neonops -s /bin/sh -D neonops && \
    chown -R neonops:neonops /app

USER neonops

EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://localhost:3000/livez || exit 1

ENTRYPOINT ["./neonops"]
