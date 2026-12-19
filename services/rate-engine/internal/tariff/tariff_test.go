package tariff

import (
	"bytes"
	"os"
	"testing"
)

func TestLoadEmbeddedDataset(t *testing.T) {
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Couriers) != 13 {
		t.Errorf("couriers: got %d want 13", len(d.Couriers))
	}
	if len(d.Categories) != 12 {
		t.Errorf("categories: got %d want 12", len(d.Categories))
	}
	if d.FXRate.USDSellingRate != 6.7716 {
		t.Errorf("fx selling rate: %v", d.FXRate.USDSellingRate)
	}
	if d.TaxRules.VAT.RatePct != 12.5 || d.TaxRules.OnlinePurchaseTax.RatePct != 7 {
		t.Errorf("tax defaults: vat %v opt %v", d.TaxRules.VAT.RatePct, d.TaxRules.OnlinePurchaseTax.RatePct)
	}
	if _, ok := d.CourierByID("jetpak"); !ok {
		t.Error("jetpak missing")
	}
	if _, ok := d.CourierByID("missing"); ok {
		t.Error("missing courier should not be found")
	}
	if len(d.CourierIDs()) != 13 || len(d.CategoryNames()) != 12 {
		t.Error("id/name helpers")
	}
	dex, _ := d.CourierByID("dexpress")
	if len(dex.RateStructure.TableTotals()) == 0 {
		t.Error("dexpress table not decoded")
	}
}

func TestEmbeddedMatchesBrowserDataset(t *testing.T) {
	browser, err := os.ReadFile("../../../../src/data/tt-skybox-data.json")
	if err != nil {
		t.Skip("browser dataset not available")
	}
	if !bytes.Equal(bytes.TrimSpace(browser), bytes.TrimSpace(Embedded())) {
		t.Error("embedded dataset differs from src/data/tt-skybox-data.json")
	}
}

func TestParseRejectsInvalidDatasets(t *testing.T) {
	for _, b := range []string{"{", "{}", "{\"couriers\":[]}"} {
		if _, err := Parse([]byte(b)); err == nil {
			t.Errorf("expected error for %q", b)
		}
	}
}
