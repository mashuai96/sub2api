package main

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

func main() {
	target, err := url.Parse("http://sub-ms-keypin-20261117-app:8080")
	if err != nil {
		panic(err)
	}
	server := &http.Server{Addr: ":8086", Handler: httputil.NewSingleHostReverseProxy(target), ReadHeaderTimeout: 5 * time.Second}
	if err = server.ListenAndServe(); err != nil {
		panic(err)
	}
}
