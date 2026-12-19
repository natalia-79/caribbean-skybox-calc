package calculator

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/tariff"
)

func testEngine(t *testing.T) *Engine {
	t.Helper()
	d, err := tariff.Load()
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}
	return New(d)
}

type goldenCase struct {
	Inputs struct {
		ItemValueUSD  float64 `json:"itemValueUsd"`
		WeightLb      float64 `json:"weightLb"`
		Category      string  `json:"category"`
		CustomDutyPct float64 `json:"customDutyPct"`
		CustomOptPct  float64 `json:"customOptPct"`
		CustomVatPct  float64 `json:"customVatPct"`
		Destination   string  `json:"destination"`
		PreAlerted    bool    `json:"preAlerted"`
		FXRate        float64 `json:"fxRate"`
	} `json:"inputs"`
	Result struct {
		Ranked   []goldenQuote `json:"ranked"`
		Unranked []goldenQuote `json:"unranked"`
	} `json:"result"`
}

type goldenQuote struct {
	CourierID         string   `json:"courierId"`
	Rank              *int     `json:"rank"`
	GrandTotalTTD     *float64 `json:"grandTotalTtd"`
	GrandTotalUSD     *float64 `json:"grandTotalUsd"`
	CourierChargesUSD float64  `json:"courierChargesUsd"`
	Incomplete        bool     `json:"incomplete"`
	Customs           *struct {
		CIFUSD      float64 `json:"cifUsd"`
		TotalTaxTTD float64 `json:"totalTaxTtd"`
	} `json:"customs"`
}

func eq(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return math.Abs(*a-*b) < 0.005
}

// TestParityWithBrowserEngine checks the Go engine against quotes produced by
// the TypeScript engine in src/engine. Set LANDEDTT_GOLDEN to the fixture path.
func TestParityWithBrowserEngine(t *testing.T) {
	path := os.Getenv("LANDEDTT_GOLDEN")
	if path == "" {
		path = "testdata/browser_engine_golden.json"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []goldenCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	e := testEngine(t)
	mismatches := 0
	for ci, c := range cases {
		in := Inputs{ItemValueUSD: c.Inputs.ItemValueUSD, WeightLb: c.Inputs.WeightLb, Category: c.Inputs.Category,
			CustomDutyPct: &c.Inputs.CustomDutyPct, CustomOptPct: &c.Inputs.CustomOptPct, CustomVatPct: &c.Inputs.CustomVatPct,
			Destination: c.Inputs.Destination, PreAlerted: &c.Inputs.PreAlerted, FXRate: &c.Inputs.FXRate}
		got := e.Compare(in)
		check := func(kind string, want []goldenQuote, have []CourierQuote) {
			if len(want) != len(have) {
				t.Errorf("case %d %s: len want %d got %d", ci, kind, len(want), len(have))
				mismatches++
				return
			}
			for i := range want {
				w, g := want[i], have[i]
				bad := w.CourierID != g.CourierID || w.Incomplete != g.Incomplete || !eq(w.GrandTotalTTD, g.GrandTotalTTD) ||
					!eq(w.GrandTotalUSD, g.GrandTotalUSD) || math.Abs(w.CourierChargesUSD-g.CourierChargesUSD) > 0.005
				if (w.Rank == nil) != (g.Rank == nil) || (w.Rank != nil && *w.Rank != *g.Rank) {
					bad = true
				}
				if (w.Customs == nil) != (g.Customs == nil) || (w.Customs != nil && (math.Abs(w.Customs.CIFUSD-g.Customs.CIFUSD) > 0.005 || math.Abs(w.Customs.TotalTaxTTD-g.Customs.TotalTaxTTD) > 0.005)) {
					bad = true
				}
				if bad {
					mismatches++
					if mismatches < 25 {
						wj := fmt.Sprintf("%s total=%v charges=%v customs=%+v rank=%v", w.CourierID, deref(w.GrandTotalTTD), w.CourierChargesUSD, w.Customs, w.Rank)
						gj := fmt.Sprintf("%s total=%v charges=%v customs=%+v rank=%v", g.CourierID, deref(g.GrandTotalTTD), g.CourierChargesUSD, g.Customs, g.Rank)
						t.Errorf("case %d %s[%d] inputs=%+v\n want %s\n got  %s", ci, kind, i, c.Inputs, wj, gj)
					}
				}
			}
		}
		check("ranked", c.Result.Ranked, got.Ranked)
		check("unranked", c.Result.Unranked, got.Unranked)
	}
	t.Logf("%d cases, %d mismatches", len(cases), mismatches)
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
