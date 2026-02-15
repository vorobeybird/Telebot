# Build stage
FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -o telebot .

# Runtime stage
FROM alpine:latest

WORKDIR /root/

COPY --from=builder /app/telebot .
COPY .env .

CMD ["./telebot"]
