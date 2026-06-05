package index

import (
	"math"
	"math/rand"
	"runtime"
	"sync"
)

const maxProbes = 128

type IVF struct {
	K         int
	Centroids []float32
	CellStart []int32
	PointVec  []int16
	Fraud     []bool
	N         int
}

type Index struct {
	flat [NumBuckets]*Bucket
	ivf  [NumBuckets]*IVF
}

func BuildIndex(vecs []int16, fraud []bool, n, ivfMin, targetCell, iters int) *Index {
	b := BuildBucketed(vecs, fraud, n)
	ix := &Index{}
	for k := 0; k < NumBuckets; k++ {
		bk := &b.Buckets[k]
		if bk.N == 0 {
			continue
		}
		if bk.N < ivfMin {
			ix.flat[k] = bk
			continue
		}
		K := bk.N / targetCell
		if K < 16 {
			K = 16
		}
		if K > 4096 {
			K = 4096
		}
		ix.ivf[k] = buildIVF(bk, K, iters)
	}
	return ix
}

func (ix *Index) Frauds(q *[Dims]float64, probes int) int {
	k := keyFromQuery(q)
	if iv := ix.ivf[k]; iv != nil {
		return iv.frauds(q, probes)
	}
	if fl := ix.flat[k]; fl != nil {
		return fl.bruteForce(q)
	}
	return 0
}

func buildIVF(bk *Bucket, K, iters int) *IVF {
	n := bk.N
	centroids, assign := kmeans(bk.Vecs, n, K, iters)

	cellStart := make([]int32, K+1)
	for i := 0; i < n; i++ {
		cellStart[assign[i]+1]++
	}
	for c := 0; c < K; c++ {
		cellStart[c+1] += cellStart[c]
	}
	pv := make([]int16, n*Dims)
	pf := make([]bool, n)
	cur := make([]int32, K)
	copy(cur, cellStart[:K])
	for i := 0; i < n; i++ {
		c := assign[i]
		pos := cur[c]
		cur[c]++
		copy(pv[int(pos)*Dims:int(pos)*Dims+Dims], bk.Vecs[i*Dims:i*Dims+Dims])
		pf[pos] = bk.Fraud[i]
	}
	return &IVF{K: K, Centroids: centroids, CellStart: cellStart, PointVec: pv, Fraud: pf, N: n}
}

func kmeans(points []int16, n, K, iters int) (centroids []float32, assign []int32) {
	centroids = make([]float32, K*Dims)
	rng := rand.New(rand.NewSource(1))
	perm := rng.Perm(n)
	for c := 0; c < K; c++ {
		src := perm[c]
		for d := 0; d < Dims; d++ {
			centroids[c*Dims+d] = float32(points[src*Dims+d])
		}
	}
	assign = make([]int32, n)
	for it := 0; it < iters; it++ {
		assignStep(points, n, K, centroids, assign)
		sums := make([]float64, K*Dims)
		counts := make([]int, K)
		for i := 0; i < n; i++ {
			c := int(assign[i])
			counts[c]++
			base := i * Dims
			cb := c * Dims
			for d := 0; d < Dims; d++ {
				sums[cb+d] += float64(points[base+d])
			}
		}
		for c := 0; c < K; c++ {
			if counts[c] == 0 {
				continue
			}
			inv := 1.0 / float64(counts[c])
			for d := 0; d < Dims; d++ {
				centroids[c*Dims+d] = float32(sums[c*Dims+d] * inv)
			}
		}
	}
	return centroids, assign
}

func assignStep(points []int16, n, K int, centroids []float32, assign []int32) {
	workers := runtime.NumCPU()
	chunk := (n + workers - 1) / workers
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		lo := w * chunk
		hi := lo + chunk
		if hi > n {
			hi = n
		}
		if lo >= hi {
			break
		}
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			for i := lo; i < hi; i++ {
				base := i * Dims
				best := float32(math.MaxFloat32)
				bestC := int32(0)
				for c := 0; c < K; c++ {
					cb := c * Dims
					var sum float32
					for d := 0; d < Dims; d++ {
						diff := float32(points[base+d]) - centroids[cb+d]
						sum += diff * diff
					}
					if sum < best {
						best = sum
						bestC = int32(c)
					}
				}
				assign[i] = bestC
			}
		}(lo, hi)
	}
	wg.Wait()
}

func (iv *IVF) frauds(q *[Dims]float64, probes int) int {
	if probes > maxProbes {
		probes = maxProbes
	}
	var qf [Dims]float64
	var qf32 [Dims]float32
	for d := 0; d < Dims; d++ {
		qf[d] = q[d] * 10000
		qf32[d] = float32(qf[d])
	}

	var bestD [maxProbes]float32
	var bestC [maxProbes]int32
	for i := 0; i < probes; i++ {
		bestD[i] = math.MaxFloat32
	}
	cent := iv.Centroids
	for c := 0; c < iv.K; c++ {
		cb := c * Dims
		var sum float32
		for d := 0; d < Dims; d++ {
			diff := qf32[d] - cent[cb+d]
			sum += diff * diff
		}
		if sum < bestD[probes-1] {
			j := probes - 1
			for j > 0 && bestD[j-1] > sum {
				bestD[j] = bestD[j-1]
				bestC[j] = bestC[j-1]
				j--
			}
			bestD[j] = sum
			bestC[j] = int32(c)
		}
	}

	var d5 [5]float64
	var f5 [5]bool
	for i := range d5 {
		d5[i] = math.MaxFloat64
	}
	pv := iv.PointVec
	pf := iv.Fraud
	for p := 0; p < probes; p++ {
		c := bestC[p]
		start := int(iv.CellStart[c])
		end := int(iv.CellStart[c+1])
		base := start * Dims
		for i := start; i < end; i++ {
			var sum float64
			for d := 0; d < Dims; d++ {
				diff := qf[d] - float64(pv[base+d])
				sum += diff * diff
			}
			base += Dims
			if sum < d5[4] {
				isFraud := pf[i]
				j := 4
				for j > 0 && d5[j-1] > sum {
					d5[j] = d5[j-1]
					f5[j] = f5[j-1]
					j--
				}
				d5[j] = sum
				f5[j] = isFraud
			}
		}
	}
	cnt := 0
	for _, fr := range f5 {
		if fr {
			cnt++
		}
	}
	return cnt
}
