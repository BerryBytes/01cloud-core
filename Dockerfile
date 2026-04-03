# syntax=docker/dockerfile:experimental
FROM golangci/golangci-lint:v1.62 AS base

WORKDIR /app
RUN go version
COPY go.* ./
RUN --mount=type=ssh go mod download
COPY . .
RUN --mount=type=ssh go mod tidy

FROM base as lint
RUN golangci-lint run --timeout 10m0s ./...

FROM base as test
RUN go test -v -coverprofile=cover.out ./...
RUN go tool cover -func=cover.out

FROM base as builder
RUN --mount=type=ssh CGO_ENABLED=0 GOOS=linux go build -o main .

FROM alpine as final
WORKDIR /app
RUN touch .env
RUN apk add curl
RUN curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
RUN install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl
RUN install -o root -g root -m 0755 kubectl /bin/kubectl
COPY --from=builder /app/main .
COPY --from=builder /app/*.yaml ./
CMD ["./main"]
