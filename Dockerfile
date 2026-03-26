FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /ortobot-sanfrancesco .

# -------------------------------------------------------
FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /ortobot-sanfrancesco /ortobot-sanfrancesco
COPY searches.json /searches.json

WORKDIR /
VOLUME ["/data"]
ENTRYPOINT ["/ortobot-sanfrancesco"]
