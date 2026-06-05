package main

import (
	"log"
	"os"
	"runtime"
	"strconv"

	"github.com/valyala/fasthttp"

	"rinha/internal/fastjson"
	"rinha/internal/index"
	"rinha/internal/vectorize"
)

var (
	idx    *index.Index
	probes int
)

var responses = [6][]byte{
	[]byte(`{"approved":true,"fraud_score":0.0}`),
	[]byte(`{"approved":true,"fraud_score":0.2}`),
	[]byte(`{"approved":true,"fraud_score":0.4}`),
	[]byte(`{"approved":false,"fraud_score":0.6}`),
	[]byte(`{"approved":false,"fraud_score":0.8}`),
	[]byte(`{"approved":false,"fraud_score":1.0}`),
}

var contentType = []byte("application/json")

func handler(ctx *fasthttp.RequestCtx) {
	if ctx.IsGet() {
		ctx.SetStatusCode(fasthttp.StatusOK)
		return
	}
	var kmArr [32][]byte
	var r vectorize.Raw
	r.KnownMerchants = kmArr[:0]
	fastjson.Parse(ctx.PostBody(), &r)
	v := vectorize.Vectorize(&r)
	f := idx.Frauds(&v, probes)
	ctx.SetContentTypeBytes(contentType)
	ctx.SetBody(responses[f])
}

func main() {
	blobPath := getenv("BLOB", "blob.bin")
	probes = atoi(getenv("PROBES", "48"))
	addr := getenv("ADDR", ":8080")
	if gmp := os.Getenv("GOMAXPROCS"); gmp != "" {
		runtime.GOMAXPROCS(atoi(gmp))
	}

	ix, _, err := index.Open(blobPath)
	if err != nil {
		log.Fatal("open blob:", err)
	}
	idx = ix

	s := &fasthttp.Server{
		Handler:               handler,
		Name:                  "r",
		DisableKeepalive:      false,
		TCPKeepalive:          true,
		ReduceMemoryUsage:     false,
		NoDefaultServerHeader: true,
		NoDefaultContentType:  true,
	}
	log.Printf("listening on %s probes=%d gomaxprocs=%d", addr, probes, runtime.GOMAXPROCS(0))
	if err := s.ListenAndServe(addr); err != nil {
		log.Fatal(err)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
