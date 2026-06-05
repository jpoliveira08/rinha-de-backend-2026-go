package index

import "math"

const NumBuckets = 16

type Bucketed struct {
	Buckets [NumBuckets]Bucket
}

type Bucket struct {
	Vecs  []int16
	Fraud []bool
	N     int
}

func keyFromInt16(v []int16) int {
	k := 0
	if v[5] == -10000 {
		k |= 8
	}
	if v[9] != 0 {
		k |= 4
	}
	if v[10] != 0 {
		k |= 2
	}
	if v[11] != 0 {
		k |= 1
	}
	return k
}

func keyFromQuery(q *[Dims]float64) int {
	k := 0
	if q[5] < 0 {
		k |= 8
	}
	if q[9] != 0 {
		k |= 4
	}
	if q[10] != 0 {
		k |= 2
	}
	if q[11] != 0 {
		k |= 1
	}
	return k
}

func BuildBucketed(vecs []int16, fraud []bool, n int) *Bucketed {
	b := &Bucketed{}
	var counts [NumBuckets]int
	for i := 0; i < n; i++ {
		counts[keyFromInt16(vecs[i*Dims:i*Dims+Dims])]++
	}
	for k := 0; k < NumBuckets; k++ {
		b.Buckets[k].Vecs = make([]int16, 0, counts[k]*Dims)
		b.Buckets[k].Fraud = make([]bool, 0, counts[k])
	}
	for i := 0; i < n; i++ {
		seg := vecs[i*Dims : i*Dims+Dims]
		bk := &b.Buckets[keyFromInt16(seg)]
		bk.Vecs = append(bk.Vecs, seg...)
		bk.Fraud = append(bk.Fraud, fraud[i])
		bk.N++
	}
	return b
}

func (b *Bucketed) Frauds(q *[Dims]float64) int {
	return b.Buckets[keyFromQuery(q)].bruteForce(q)
}

func (bk *Bucket) bruteForce(q *[Dims]float64) int {
	var qf [Dims]float64
	for k := 0; k < Dims; k++ {
		qf[k] = q[k] * 10000
	}
	var d5 [5]float64
	var f5 [5]bool
	for i := range d5 {
		d5[i] = math.MaxFloat64
	}
	vecs := bk.Vecs
	base := 0
	for i := 0; i < bk.N; i++ {
		var sum float64
		for k := 0; k < Dims; k++ {
			diff := qf[k] - float64(vecs[base+k])
			sum += diff * diff
		}
		base += Dims
		if sum < d5[4] {
			isFraud := bk.Fraud[i]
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
	cnt := 0
	for _, fr := range f5 {
		if fr {
			cnt++
		}
	}
	return cnt
}
