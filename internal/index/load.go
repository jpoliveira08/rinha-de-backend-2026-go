package index

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
)

const Dims = 14

type refElem struct {
	Vector []float64 `json:"vector"`
	Label  string    `json:"label"`
}

func roundI16(x float64) int16 {
	return int16(math.Round(x))
}

func LoadGz(path string) (vecs []int16, fraud []bool, n int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, 0, err
	}
	defer gz.Close()

	dec := json.NewDecoder(bufio.NewReaderSize(gz, 1<<20))
	if _, err = dec.Token(); err != nil {
		return nil, nil, 0, err
	}

	vecs = make([]int16, 0, 3_000_000*Dims)
	fraud = make([]bool, 0, 3_000_000)
	var e refElem
	for dec.More() {
		if err = dec.Decode(&e); err != nil {
			return nil, nil, 0, err
		}
		for k := 0; k < Dims; k++ {
			vecs = append(vecs, roundI16(e.Vector[k]*10000))
		}
		fraud = append(fraud, e.Label == "fraud")
		n++
	}
	return vecs, fraud, n, nil
}
