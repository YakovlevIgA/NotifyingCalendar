# Stage 1: Build
FROM golang:1.24-alpine AS builder

RUN apk add --no-cache git ca-certificates bash

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o myapp ./cmd

# Stage 2: Minimal image
FROM alpine:latest

RUN apk add --no-cache ca-certificates bash tzdata

WORKDIR /app

COPY --from=builder /app/myapp .
COPY ./migrations /app/migrations



ENV PORT=:8080
ENV LOG_LEVEL=debug

EXPOSE 8080

ENTRYPOINT ["./myapp"]
