package vectorize

import (
	"math"
	"testing"
)

func bs(ss ...string) [][]byte {
	out := make([][]byte, len(ss))
	for i, s := range ss {
		out[i] = []byte(s)
	}
	return out
}

func round4(x float64) float64 {
	if x < 0 {
		return -math.Round(-x*10000) / 10000
	}
	return math.Round(x*10000) / 10000
}

func TestVectorizeDocExamples(t *testing.T) {
	tests := []struct {
		name string
		raw  Raw
		want [14]float64
	}{
		{
			name: "legit tx-1329056812",
			raw: Raw{
				Amount: 41.12, Installments: 2, RequestedAt: []byte("2026-03-11T18:45:53Z"),
				AvgAmount: 82.24, TxCount24h: 3, KnownMerchants: bs("MERC-003", "MERC-016"),
				MerchantID: []byte("MERC-016"), MCC: []byte("5411"), MerchantAvg: 60.25,
				IsOnline: false, CardPresent: true, KmFromHome: 29.23, HasLast: false,
			},
			want: [14]float64{0.0041, 0.1667, 0.05, 0.7826, 0.3333, -1, -1, 0.0292, 0.15, 0, 1, 0, 0.15, 0.006},
		},
		{
			name: "fraud tx-3330991687",
			raw: Raw{
				Amount: 9505.97, Installments: 10, RequestedAt: []byte("2026-03-14T05:15:12Z"),
				AvgAmount: 81.28, TxCount24h: 20, KnownMerchants: bs("MERC-008", "MERC-007", "MERC-005"),
				MerchantID: []byte("MERC-068"), MCC: []byte("7802"), MerchantAvg: 54.86,
				IsOnline: false, CardPresent: true, KmFromHome: 952.27, HasLast: false,
			},
			want: [14]float64{0.9506, 0.8333, 1.0, 0.2174, 0.8333, -1, -1, 0.9523, 1.0, 0, 1, 1, 0.75, 0.0055},
		},
	}
	for _, tt := range tests {
		got := Vectorize(&tt.raw)
		for i := 0; i < 14; i++ {
			if round4(got[i]) != tt.want[i] {
				t.Errorf("%s dim%d = %v (round4 %v), want %v", tt.name, i, got[i], round4(got[i]), tt.want[i])
			}
		}
	}
}

func TestParseTSWeekday(t *testing.T) {
	cases := []struct {
		ts        string
		wantHour  int
		wantDow   int
	}{
		{"2026-03-11T18:45:53Z", 18, 2},
		{"2026-03-14T05:15:12Z", 5, 5},
	}
	for _, c := range cases {
		_, h, dow, ok := parseTS([]byte(c.ts))
		if !ok || h != c.wantHour || dow != c.wantDow {
			t.Errorf("parseTS(%s) = hour %d dow %d ok %v, want hour %d dow %d", c.ts, h, dow, ok, c.wantHour, c.wantDow)
		}
	}
}

func TestMinutesSinceLast(t *testing.T) {
	r := Raw{
		Amount: 384.88, Installments: 3, RequestedAt: []byte("2026-03-11T20:23:35Z"),
		AvgAmount: 769.76, TxCount24h: 3, KnownMerchants: bs("MERC-009", "MERC-001"),
		MerchantID: []byte("MERC-001"), MCC: []byte("5912"), MerchantAvg: 298.95,
		IsOnline: false, CardPresent: true, KmFromHome: 13.71,
		HasLast: true, LastTimestamp: []byte("2026-03-11T14:58:35Z"), KmFromCurrent: 18.86,
	}
	got := Vectorize(&r)
	wantMinutes := (20*60 + 23 + (35.0/60.0)) - (14*60 + 58 + (35.0 / 60.0))
	want5 := wantMinutes / 1440.0
	if round4(got[5]) != round4(want5) {
		t.Errorf("dim5 = %v, want ~%v (minutes=%v)", got[5], want5, wantMinutes)
	}
	if round4(got[6]) != round4(18.86/1000.0) {
		t.Errorf("dim6 = %v, want %v", got[6], 18.86/1000.0)
	}
}
