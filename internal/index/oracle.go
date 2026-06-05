package index

import "math"

type Refs struct {
	Vecs  []int16
	Fraud []bool
	N     int
}

func (r *Refs) BruteForceFrauds(q *[Dims]float64) int {
	var qf [Dims]float64
	for k := 0; k < Dims; k++ {
		qf[k] = q[k] * 10000
	}

	var d5 [5]float64
	var f5 [5]bool
	for i := range d5 {
		d5[i] = math.MaxFloat64
	}

	vecs := r.Vecs
	base := 0
	for i := 0; i < r.N; i++ {
		var sum float64
		for k := 0; k < Dims; k++ {
			diff := qf[k] - float64(vecs[base+k])
			sum += diff * diff
		}
		base += Dims
		if sum < d5[4] {
			isFraud := r.Fraud[i]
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
