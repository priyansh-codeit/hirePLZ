FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server && \
    CGO_ENABLED=0 go build -o /out/ingest ./cmd/ingest && \
    CGO_ENABLED=0 go build -o /out/alerts ./cmd/alerts

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app
COPY --from=build /out/ /usr/local/bin/
WORKDIR /app
RUN mkdir .hireplz && chown app .hireplz
USER app
ENV API_ADDR=0.0.0.0:8080
EXPOSE 8080
CMD ["server"]
