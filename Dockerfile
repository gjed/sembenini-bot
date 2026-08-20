FROM golang:1.27-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /sembenini-bot .

# -------------------------------------------------------
FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /sembenini-bot /sembenini-bot
COPY searches.json /searches.json

WORKDIR /
VOLUME ["/data"]
ENTRYPOINT ["/sembenini-bot"]
