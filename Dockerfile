FROM golang:1.23-alpine AS builder

RUN apk add --no-cache git protobuf

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o /auth-service ./cmd/main.go

FROM alpine:3.19

RUN apk add --no-cache ca-certificates

WORKDIR /app

COPY --from=builder /auth-service .

EXPOSE 50051 8080

CMD ["./auth-service"]
