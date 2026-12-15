package main

import (
	"net/http"

	"github.com/priyansh-codeit/hirePLZ/internal/vercelhttp"
	"github.com/vercel/go-bridge/go/bridge"
)

func main() {
	bridge.Start(http.HandlerFunc(vercelhttp.Handler))
}
