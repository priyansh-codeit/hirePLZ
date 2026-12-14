FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN mkdir -p /out && for cmd in server migrate ingest search-drain embed notify; do CGO_ENABLED=0 go build -trimpath -o "/out/$cmd" "./cmd/$cmd" || exit 1; done

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 hireplz
COPY --from=build /out/ /usr/local/bin/
USER hireplz
EXPOSE 8080
CMD ["server"]
