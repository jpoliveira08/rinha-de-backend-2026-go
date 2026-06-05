package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"rinha/internal/index"
)

func main() {
	refsPath := flag.String("refs", "/repo/resources/references.json.gz", "references.json.gz")
	out := flag.String("out", "blob.bin", "output blob path")
	cell := flag.Int("cell", 512, "ivf target points per cell")
	ivfMin := flag.Int("ivfmin", 20000, "min bucket size to use ivf")
	iters := flag.Int("iters", 15, "kmeans iterations")
	flag.Parse()

	t0 := time.Now()
	vecs, fraud, n, err := index.LoadGz(*refsPath)
	if err != nil {
		fmt.Println("load:", err)
		os.Exit(1)
	}
	fmt.Printf("loaded %d refs in %s\n", n, time.Since(t0))

	t1 := time.Now()
	ix := index.BuildIndex(vecs, fraud, n, *ivfMin, *cell, *iters)
	fmt.Printf("built index in %s (cell=%d ivfmin=%d iters=%d)\n", time.Since(t1), *cell, *ivfMin, *iters)

	if err := ix.Write(*out, n); err != nil {
		fmt.Println("write:", err)
		os.Exit(1)
	}
	fi, _ := os.Stat(*out)
	fmt.Printf("wrote %s (%.1f MB) in %s\n", *out, float64(fi.Size())/1e6, time.Since(t0))
}
