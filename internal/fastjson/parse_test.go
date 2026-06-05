package fastjson

import (
	"encoding/json"
	"os"
	"testing"

	"rinha/internal/vectorize"
)

type jsonPayload struct {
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

func toRaw(p *jsonPayload) vectorize.Raw {
	km := make([][]byte, len(p.Customer.KnownMerchants))
	for i, s := range p.Customer.KnownMerchants {
		km[i] = []byte(s)
	}
	r := vectorize.Raw{
		Amount: p.Transaction.Amount, Installments: p.Transaction.Installments,
		RequestedAt: []byte(p.Transaction.RequestedAt), AvgAmount: p.Customer.AvgAmount,
		TxCount24h: p.Customer.TxCount24h, KnownMerchants: km,
		MerchantID: []byte(p.Merchant.ID), MCC: []byte(p.Merchant.MCC), MerchantAvg: p.Merchant.AvgAmount,
		IsOnline: p.Terminal.IsOnline, CardPresent: p.Terminal.CardPresent, KmFromHome: p.Terminal.KmFromHome,
	}
	if p.LastTransaction != nil {
		r.HasLast = true
		r.LastTimestamp = []byte(p.LastTransaction.Timestamp)
		r.KmFromCurrent = p.LastTransaction.KmFromCurrent
	}
	return r
}

func TestParseMatchesEncodingJSON(t *testing.T) {
	path := os.Getenv("PAYLOADS")
	if path == "" {
		t.Skip("set PAYLOADS=/path/to/example-payloads.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err != nil {
		t.Fatal(err)
	}
	if len(arr) == 0 {
		t.Fatal("no payloads")
	}
	for idx, raw := range arr {
		var p jsonPayload
		if err := json.Unmarshal(raw, &p); err != nil {
			t.Fatalf("payload %d: %v", idx, err)
		}
		want := vectorize.Vectorize(ptr(toRaw(&p)))

		var fast vectorize.Raw
		fast.KnownMerchants = make([][]byte, 0, 16)
		Parse(raw, &fast)
		got := vectorize.Vectorize(&fast)

		for d := 0; d < 14; d++ {
			if got[d] != want[d] {
				t.Errorf("payload %d dim %d: fast=%v json=%v", idx, d, got[d], want[d])
			}
		}
	}
	t.Logf("compared %d payloads", len(arr))
}

func ptr(r vectorize.Raw) *vectorize.Raw { return &r }
