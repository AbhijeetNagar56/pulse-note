FROM golang:1.27 AS builder
WORKDIR /app

COPY go.mod go.sum* ./

RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/pulse-note .

FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/pulse-note /pulse-note

USER 65532:65532
EXPOSE 8080

ENTRYPOINT ["/pulse-note"]