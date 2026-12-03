# syntax=docker/dockerfile:1
ARG GO_VERSION=1.27.4
ARG GOLANGCI_LINT_VERSION=v2.15.0

FROM golang:${GO_VERSION}-bookworm AS base

WORKDIR /app
RUN go version
COPY go.* ./
RUN --mount=type=ssh go mod download
COPY . .
RUN --mount=type=ssh go mod tidy

FROM base AS lint
ARG GOLANGCI_LINT_VERSION
RUN go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@${GOLANGCI_LINT_VERSION}
RUN golangci-lint config verify
RUN golangci-lint run --timeout 10m0s ./...

FROM base AS test
RUN go test -v -coverprofile=cover.out ./...
RUN go tool cover -func=cover.out

FROM base AS builder
RUN --mount=type=ssh CGO_ENABLED=0 GOOS=linux go build -o main .

FROM alpine AS final
WORKDIR /app
RUN touch .env
RUN apk add curl
RUN curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
RUN install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl
RUN install -o root -g root -m 0755 kubectl /bin/kubectl
COPY --from=builder /app/main .
COPY --from=builder /app/*.yaml ./
CMD ["./main"]
