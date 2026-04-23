FROM golang:1.26-alpine AS dev
WORKDIR /app
RUN apk add --no-cache python3 py3-pip ffmpeg nodejs aria2 quickjs && \
    python3 -m venv /opt/venv && \
    /opt/venv/bin/pip install -U yt-dlp brotli requests
ENV PATH="/opt/venv/bin:$PATH"
ENV YTDLP_JS_RUNTIME="quickjs"
RUN go install github.com/air-verse/air@latest
COPY go.mod go.sum ./
RUN go mod download
COPY . .
CMD ["air"]

FROM dev AS builder
RUN go build -o main ./cmd/worker/main.go

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/main .
CMD ["./main"]
