package vectorize

import "bytes"

const (
	maxAmount        = 10000.0
	maxInstallments  = 12.0
	amountVsAvgRatio = 10.0
	maxMinutes       = 1440.0
	maxKm            = 1000.0
	maxTxCount24h    = 20.0
	maxMerchantAvg   = 10000.0
)

func clamp(x float64) float64 {
	if !(x > 0) {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

var mccRiskTable = map[string]float64{
	"5411": 0.15, "5812": 0.30, "5912": 0.20, "5944": 0.45,
	"7801": 0.80, "7802": 0.75, "7995": 0.85, "4511": 0.35,
	"5311": 0.25, "5999": 0.50,
}

func mccRisk(b []byte) float64 {
	if v, ok := mccRiskTable[string(b)]; ok {
		return v
	}
	return 0.5
}

type Raw struct {
	Amount         float64
	Installments   int
	RequestedAt    []byte
	AvgAmount      float64
	TxCount24h     int
	KnownMerchants [][]byte
	MerchantID     []byte
	MCC            []byte
	MerchantAvg    float64
	IsOnline       bool
	CardPresent    bool
	KmFromHome     float64
	HasLast        bool
	LastTimestamp  []byte
	KmFromCurrent  float64
}

func boolDim(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func unknownMerchant(id []byte, known [][]byte) float64 {
	for _, k := range known {
		if bytes.Equal(k, id) {
			return 0
		}
	}
	return 1
}

func Vectorize(r *Raw) [14]float64 {
	var v [14]float64
	reqEpoch, hour, dow, _ := parseTS(r.RequestedAt)

	v[0] = clamp(r.Amount / maxAmount)
	v[1] = clamp(float64(r.Installments) / maxInstallments)
	if r.AvgAmount > 0 {
		v[2] = clamp((r.Amount / r.AvgAmount) / amountVsAvgRatio)
	} else {
		v[2] = 1
	}
	v[3] = float64(hour) / 23.0
	v[4] = float64(dow) / 6.0
	if r.HasLast {
		lastEpoch, _, _, _ := parseTS(r.LastTimestamp)
		minutes := float64(reqEpoch-lastEpoch) / 60.0
		v[5] = clamp(minutes / maxMinutes)
		v[6] = clamp(r.KmFromCurrent / maxKm)
	} else {
		v[5] = -1
		v[6] = -1
	}
	v[7] = clamp(r.KmFromHome / maxKm)
	v[8] = clamp(float64(r.TxCount24h) / maxTxCount24h)
	v[9] = boolDim(r.IsOnline)
	v[10] = boolDim(r.CardPresent)
	v[11] = unknownMerchant(r.MerchantID, r.KnownMerchants)
	v[12] = mccRisk(r.MCC)
	v[13] = clamp(r.MerchantAvg / maxMerchantAvg)
	return v
}
