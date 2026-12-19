package calculator

import (
	"math"
	"testing"
)

func TestCustomsTaxesOfficialWorkedExamples(t *testing.T) {
	e := testEngine(t)
	examples := e.Dataset().TaxRules.WorkedExamplesOfficial
	if len(examples) == 0 {
		t.Fatal("no official worked examples in dataset")
	}
	for _, ex := range examples {
		cif := ex.InvoiceUSD + ex.InsuranceUSD + ex.FreightUSD
		if math.Abs(cif-ex.CIFUSD) > 0.001 {
			t.Errorf("%s: CIF components %.2f != %.2f", ex.Item, cif, ex.CIFUSD)
		}
		// The official clothing example charges 7% OPT; laptops are duty-free.
		optPct := 7.0
		got := CustomsTaxes(cif, ex.FX, ex.DutyPct, optPct, 12.5)
		for _, c := range []struct {
			name      string
			got, want float64
		}{
			{"cif_ttd", got.CIFTTD, ex.CIFTTD},
			{"duty", got.DutyTTD, ex.DutyTTD},
			{"opt", got.OptTTD, ex.OptTTD},
			{"vat", got.VatTTD, ex.VatTTD},
			{"total", got.TotalTaxTTD, ex.TotalTTD},
		} {
			if math.Abs(c.got-c.want) > 0.011 {
				t.Errorf("%s %s: got %.2f want %.2f", ex.Item, c.name, c.got, c.want)
			}
		}
	}
}

func TestCategoryTaxRates(t *testing.T) {
	e := testEngine(t)
	cases := []struct {
		category       string
		duty, opt, vat float64
	}{
		{"Laptops / computers", 0, 0, 0},
		{"Phones / tablets", 0, 0, 0},
		{"Books", 0, 7, 12.5},
		{"Clothing / apparel", 20, 7, 12.5},
		{"Jewellery / watches", 30, 7, 12.5},
		{"Auto parts", 30, 7, 12.5},
	}
	for _, c := range cases {
		d, o, v := e.TaxRates(Inputs{Category: c.category})
		if d != c.duty || o != c.opt || v != c.vat {
			t.Errorf("%s: got %v/%v/%v want %v/%v/%v", c.category, d, o, v, c.duty, c.opt, c.vat)
		}
	}
	duty, opt, vat := 5.0, 0.0, 12.5
	d, o, v := e.TaxRates(Inputs{Category: "custom", CustomDutyPct: &duty, CustomOptPct: &opt, CustomVatPct: &vat})
	if d != 5 || o != 0 || v != 12.5 {
		t.Errorf("custom rates: got %v/%v/%v", d, o, v)
	}
}

func TestZeroRatedCategoryHasNoTaxes(t *testing.T) {
	e := testEngine(t)
	res := e.Compare(Inputs{ItemValueUSD: 900, WeightLb: 4, Category: "Laptops / computers", Destination: "trinidad"})
	for _, q := range res.Ranked {
		if q.Customs != nil && q.Customs.TotalTaxTTD != 0 {
			t.Errorf("%s: laptop taxes should be zero, got %.2f", q.CourierID, q.Customs.TotalTaxTTD)
		}
	}
}

func TestFreightTiers(t *testing.T) {
	e := testEngine(t)
	cases := []struct {
		courier string
		weight  float64
		usd     float64
	}{
		{"jetpak", 1, 5},
		{"jetpak", 3, 12.9},
		{"jetpak", 5, 21.5},
		{"jetpak", 10, 37},
		{"jetpak", 1.2, 8.6},
		{"swiftbox", 2, 4.98},
		{"swiftbox", 2.1, 7.47},
		{"csf", 6, 21},
		{"aeropost", 0.5, 5.65},
		{"aeropost", 3, 13.6},
		{"aeropost", 4, 17.1},
		{"jet_box", 10, 26},
		{"jet_box", 60, 144},
	}
	for _, c := range cases {
		f := e.Freight(c.courier, c.weight)
		if !f.Calculable || f.FreightUSD == nil {
			t.Errorf("%s %.1f lb: not calculable", c.courier, c.weight)
			continue
		}
		if math.Abs(*f.FreightUSD-c.usd) > 0.001 {
			t.Errorf("%s %.1f lb: freight %.2f want %.2f", c.courier, c.weight, *f.FreightUSD, c.usd)
		}
	}
	if f := e.Freight("trinebox", 1); f.FreightTTD == nil || *f.FreightTTD != 30 {
		t.Errorf("trinebox 1 lb should be TTD 30")
	}
	if f := e.Freight("dexpress", 120); f.Calculable {
		t.Errorf("dexpress above 99 lb should not be calculable")
	}
	if f := e.Freight("unknown", 2); f.Calculable {
		t.Errorf("unknown courier should not be calculable")
	}
}

func TestEzoneIsUnranked(t *testing.T) {
	e := testEngine(t)
	res := e.Compare(Inputs{ItemValueUSD: 80, WeightLb: 2, Category: "Clothing / apparel", Destination: "trinidad"})
	if len(res.Unranked) != 1 || res.Unranked[0].CourierID != "ezone" {
		t.Fatalf("expected ezone unranked, got %+v", res.Unranked)
	}
	if len(res.Ranked) != len(e.Dataset().Couriers)-1 {
		t.Errorf("ranked %d couriers", len(res.Ranked))
	}
	for i := 1; i < len(res.Ranked); i++ {
		prev, cur := res.Ranked[i-1], res.Ranked[i]
		if !prev.Incomplete && cur.Incomplete {
			continue
		}
		if prev.Incomplete == cur.Incomplete && *prev.GrandTotalTTD > *cur.GrandTotalTTD {
			t.Errorf("ranking not sorted at %d", i)
		}
		if prev.Incomplete && !cur.Incomplete {
			t.Errorf("incomplete quote ranked ahead of complete quote at %d", i)
		}
	}
	if res.Best == nil || res.Best.Incomplete {
		t.Errorf("best quote should be a complete quote")
	}
}

func TestDimensionalWeight(t *testing.T) {
	e := testEngine(t)
	dims := &Dimensions{LengthIn: 24, WidthIn: 18, HeightIn: 18} // 7776 / 139 = 55.94 lb
	base := Inputs{ItemValueUSD: 200, WeightLb: 10, Category: "Clothing / apparel", Destination: "trinidad"}
	withDims := base
	withDims.Dimensions = dims

	plain, _ := e.QuoteCourier("jet_box", base)
	dim, _ := e.QuoteCourier("jet_box", withDims)
	if !(*dim.GrandTotalTTD > *plain.GrandTotalTTD) {
		t.Errorf("jet box should bill dimensional weight: plain %.2f dim %.2f", *plain.GrandTotalTTD, *dim.GrandTotalTTD)
	}
	plainSwift, _ := e.QuoteCourier("swiftbox", base)
	dimSwift, _ := e.QuoteCourier("swiftbox", withDims)
	if *plainSwift.GrandTotalTTD != *dimSwift.GrandTotalTTD {
		t.Errorf("swiftbox bills actual weight only")
	}
	res := e.Compare(withDims)
	if res.Weight.VolumetricLb == nil || math.Abs(*res.Weight.VolumetricLb-55.94) > 0.01 {
		t.Errorf("volumetric weight: %+v", res.Weight)
	}
	if !UsesDimensionalWeight("trinebox") || UsesDimensionalWeight("jetpak") {
		t.Errorf("dimensional courier classification wrong")
	}
}

func TestTobagoMarksUnpublishedFees(t *testing.T) {
	e := testEngine(t)
	res := e.Compare(Inputs{ItemValueUSD: 80, WeightLb: 2, Category: "Clothing / apparel", Destination: "tobago"})
	incomplete := 0
	for _, q := range res.Ranked {
		if q.Incomplete {
			incomplete++
		}
	}
	if incomplete == 0 {
		t.Error("expected Tobago quotes with unpublished fees to be marked incomplete")
	}
}

func TestFXConversionAndRounding(t *testing.T) {
	if USDToTTD(100, 6.7716) != 677.16 {
		t.Errorf("usd->ttd: %v", USDToTTD(100, 6.7716))
	}
	if TTDToUSD(677.16, 6.7716) != 100 {
		t.Errorf("ttd->usd: %v", TTDToUSD(677.16, 6.7716))
	}
	if TTDToUSD(10, 0) != 0 {
		t.Error("division by zero fx should return 0")
	}
	if Round2(10.094999999999999) != 10.09 {
		t.Errorf("round2 half-cent boundary: %v", Round2(10.094999999999999))
	}
	if CeilWholeLb(2) != 2 || CeilWholeLb(2.01) != 3 || CeilHalfLb(1.2) != 1.5 {
		t.Error("weight rounding")
	}
	if PerHundredOrPart(250, 1) != 3 || PerHundredOrPart(0, 1) != 0 {
		t.Error("per hundred or part")
	}
}

func TestUnknownCourierError(t *testing.T) {
	e := testEngine(t)
	if _, err := e.QuoteCourier("nope", Inputs{WeightLb: 1}); err == nil {
		t.Error("expected error for unknown courier")
	}
}
