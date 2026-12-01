FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/go-pdf-generator ./cmd/server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata \
	&& adduser -D -H -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/go-pdf-generator /usr/local/bin/go-pdf-generator
COPY --from=builder /src/templates /app/templates

USER appuser
EXPOSE 8484

ENTRYPOINT ["/usr/local/bin/go-pdf-generator"]
