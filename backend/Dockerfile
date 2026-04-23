FROM golang:alpine AS dev
WORKDIR /app
RUN go install github.com/air-verse/air@latest
COPY go.mod go.sum ./
RUN go mod download
COPY . .
CMD ["air"]

FROM dev AS builder
RUN go build -o main ./cmd/server/main.go  

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/main .
EXPOSE 9090
CMD ["./main"]
