package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"rinha/internal/index"
	"rinha/internal/vectorize"
)

type reqPayload struct {
	Transaction struct {
		Amount       float64 `json:"amount"`
		Installments int     `json:"installments"`
		RequestedAt  string  `json:"requested_at"`
	} `json:"transaction"`
	Customer struct {
		AvgAmount      float64  `json:"avg_amount"`
		TxCount24h     int      `json:"tx_count_24h"`
		KnownMerchants []string `json:"known_merchants"`
	} `json:"customer"`
	Merchant struct {
		ID        string  `json:"id"`
		MCC       string  `json:"mcc"`
		AvgAmount float64 `json:"avg_amount"`
	} `json:"merchant"`
	Terminal struct {
		IsOnline    bool    `json:"is_online"`
		CardPresent bool    `json:"card_present"`
		KmFromHome  float64 `json:"km_from_home"`
	} `json:"terminal"`
	LastTransaction *struct {
		Timestamp     string  `json:"timestamp"`
		KmFromCurrent float64 `json:"km_from_current"`
	} `json:"last_transaction"`
}

func toRaw(p *reqPayload) vectorize.Raw {
	km := make([][]byte, len(p.Customer.KnownMerchants))
	for i, s := range p.Customer.KnownMerchants {
		km[i] = []byte(s)
	}
	r := vectorize.Raw{
		Amount:         p.Transaction.Amount,
		Installments:   p.Transaction.Installments,
		RequestedAt:    []byte(p.Transaction.RequestedAt),
		AvgAmount:      p.Customer.AvgAmount,
		TxCount24h:     p.Customer.TxCount24h,
		KnownMerchants: km,
		MerchantID:     []byte(p.Merchant.ID),
		MCC:            []byte(p.Merchant.MCC),
		MerchantAvg:    p.Merchant.AvgAmount,
		IsOnline:       p.Terminal.IsOnline,
		CardPresent:    p.Terminal.CardPresent,
		KmFromHome:     p.Terminal.KmFromHome,
	}
	if p.LastTransaction != nil {
		r.HasLast = true
		r.LastTimestamp = []byte(p.LastTransaction.Timestamp)
		r.KmFromCurrent = p.LastTransaction.KmFromCurrent
	}
	return r
}

type testFile struct {
	Entries []struct {
		Request          reqPayload `json:"request"`
		ExpectedApproved bool       `json:"expected_approved"`
	} `json:"entries"`
}

func main() {
	refsPath := flag.String("refs", "/data/references.json.gz", "path to references.json.gz")
	testPath := flag.String("test", "/data/test-data.json", "path to test-data.json")
	sample := flag.Int("sample", 2000, "number of random test entries to check")
	mode := flag.String("mode", "ivf", "search mode: brute|bucket|ivf")
	latN := flag.Int("lat", 2000, "queries for single-thread latency measurement")
	cell := flag.Int("cell", 1000, "ivf target points per cell")
	probes := flag.Int("probes", 16, "ivf cells probed per query")
	ivfMin := flag.Int("ivfmin", 50000, "min bucket size to use ivf (else flat)")
	iters := flag.Int("iters", 10, "kmeans iterations")
	sweep := flag.String("sweep", "", "comma-separated probe counts to sweep, e.g. 16,32,64")
	blob := flag.String("blob", "", "open prebuilt blob instead of building in-memory")
	flag.Parse()

	t0 := time.Now()
	var refs *index.Refs
	var bucketed *index.Bucketed
	var ix *index.Index
	if *blob != "" {
		var err error
		ix, _, err = index.Open(*blob)
		if err != nil {
			fmt.Println("open blob:", err)
			os.Exit(1)
		}
		*mode = "ivf"
		fmt.Printf("opened blob %s in %s\n", *blob, time.Since(t0))
	} else {
		vecs, fraud, n, err := index.LoadGz(*refsPath)
		if err != nil {
			fmt.Println("load refs:", err)
			os.Exit(1)
		}
		refs = &index.Refs{Vecs: vecs, Fraud: fraud, N: n}
		bucketed = index.BuildBucketed(vecs, fraud, n)
		if *mode == "ivf" {
			tb := time.Now()
			ix = index.BuildIndex(vecs, fraud, n, *ivfMin, *cell, *iters)
			fmt.Printf("built ivf index in %s (cell=%d ivfmin=%d iters=%d)\n",
				time.Since(tb), *cell, *ivfMin, *iters)
		}
		fmt.Printf("loaded %d references in %s, mode=%s\n", n, time.Since(t0), *mode)
		for k := 0; k < index.NumBuckets; k++ {
			if bucketed.Buckets[k].N > 0 {
				fmt.Printf("  bucket %2d (null=%d on=%d cp=%d unk=%d): %d\n",
					k, (k>>3)&1, (k>>2)&1, (k>>1)&1, k&1, bucketed.Buckets[k].N)
			}
		}
	}

	tf, err := os.ReadFile(*testPath)
	if err != nil {
		fmt.Println("read test:", err)
		os.Exit(1)
	}
	var tfile testFile
	if err := json.Unmarshal(tf, &tfile); err != nil {
		fmt.Println("parse test:", err)
		os.Exit(1)
	}
	total := len(tfile.Entries)

	frauds := func(v *[index.Dims]float64, p int) int {
		switch *mode {
		case "brute":
			return refs.BruteForceFrauds(v)
		case "ivf":
			return ix.Frauds(v, p)
		default:
			return bucketed.Frauds(v)
		}
	}

	idxs := rand.New(rand.NewSource(42)).Perm(total)
	if *sample < total {
		idxs = idxs[:*sample]
	}

	probeList := []int{*probes}
	if *sweep != "" {
		probeList = nil
		for _, s := range strings.Split(*sweep, ",") {
			if p, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
				probeList = append(probeList, p)
			}
		}
	}

	ln := *latN
	if ln > len(idxs) {
		ln = len(idxs)
	}
	pre := make([]vectorize.Raw, ln)
	for i := 0; i < ln; i++ {
		pre[i] = toRaw(&tfile.Entries[idxs[i]].Request)
	}

	for _, p := range probeList {
		var match, fp, fn int64
		var wg sync.WaitGroup
		jobs := make(chan int, 256)
		workers := runtime.NumCPU()
		t1 := time.Now()
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for ti := range jobs {
					e := &tfile.Entries[ti]
					raw := toRaw(&e.Request)
					v := vectorize.Vectorize(&raw)
					approved := frauds(&v, p) < 3
					if approved == e.ExpectedApproved {
						atomic.AddInt64(&match, 1)
					} else if approved {
						atomic.AddInt64(&fn, 1)
					} else {
						atomic.AddInt64(&fp, 1)
					}
				}
			}()
		}
		for _, ti := range idxs {
			jobs <- ti
		}
		close(jobs)
		wg.Wait()
		checked := int64(len(idxs))
		corr := time.Since(t1)

		durs := make([]time.Duration, ln)
		for i := 0; i < ln; i++ {
			s := time.Now()
			v := vectorize.Vectorize(&pre[i])
			_ = frauds(&v, p)
			durs[i] = time.Since(s)
		}
		sort.Slice(durs, func(a, b int) bool { return durs[a] < durs[b] })
		fmt.Printf("probes=%-3d match=%d/%d (%.4f%%) FP=%d FN=%d | lat p50=%s p99=%s max=%s | corr %s\n",
			p, match, checked, 100*float64(match)/float64(checked), fp, fn,
			durs[ln/2], durs[ln*99/100], durs[ln-1], corr)
	}
}
