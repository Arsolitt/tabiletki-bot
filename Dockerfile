FROM golang:1.27 AS builder
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags "-s -w" -o /out/tabiletki_bot ./cmd/tabiletki_bot

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
LABEL org.opencontainers.image.title="tabiletki_bot" \
      org.opencontainers.image.description="Telegram bot that reminds about medication intake" \
      org.opencontainers.image.source="https://github.com/Arsolitt/tabiletki_bot" \
      org.opencontainers.image.licenses="MIT"
COPY --from=builder /out/tabiletki_bot /tabiletki_bot
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/tabiletki_bot"]
