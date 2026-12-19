// Package tariff loads and exposes the verified LandedTT courier, tax and FX dataset.
package tariff

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed data/tt-skybox-data.json
var embedded []byte

// RateTier is a per-pound tier such as "2 - 5" lb.
type RateTier struct {
	WeightLb     string   `json:"weight_lb"`
	RateUSDPerLb *float64 `json:"rate_usd_per_lb,omitempty"`
}

// RateStructure holds the published pricing model for a courier.
type RateStructure struct {
	Type                string             `json:"type"`
	Tiers               []RateTier         `json:"tiers,omitempty"`
	TableUSDTotal       map[string]float64 `json:"table_usd_total,omitempty"`
	PerLbFrom6Lb        *float64           `json:"per_lb_from_6lb,omitempty"`
	Note                string             `json:"note,omitempty"`
	EachAdditionalLbUSD *float64           `json:"each_additional_lb_usd,omitempty"`
	Over35LbUSDPerLb    *float64           `json:"over_35lb_usd_per_lb,omitempty"`
	Above15Lb           string             `json:"above_15lb,omitempty"`
	Above99Lb           string             `json:"above_99lb,omitempty"`
	PerLb11To50         *float64           `json:"per_lb_11_to_50,omitempty"`
	PerLb51Plus         *float64           `json:"per_lb_51_plus,omitempty"`
	PerLb16To99         *float64           `json:"per_lb_16_to_99,omitempty"`
	RateUSDPerLb        *float64           `json:"rate_usd_per_lb,omitempty"`
	Rounding            string             `json:"rounding,omitempty"`
	VolumetricWeight    string             `json:"volumetric_weight,omitempty"`
	UnitNote            string             `json:"unit_note,omitempty"`
	Table               json.RawMessage    `json:"table,omitempty"`
}

// Courier is a skybox courier record.
type Courier struct {
	ID            string             `json:"id"`
	OfficialName  string             `json:"official_name"`
	WebsiteURL    string             `json:"website_url"`
	RatesPageURL  string             `json:"rates_page_url"`
	SignupURL     string             `json:"signup_url"`
	PrealertURL   *string            `json:"prealert_url"`
	Currency      string             `json:"currency"`
	RateStructure RateStructure      `json:"rate_structure"`
	ExtraFees     map[string]*string `json:"extra_fees"`
	TransitTime   *string            `json:"transit_time"`
	Notes         []string           `json:"notes"`
	Sources       []string           `json:"sources"`
	DateVerified  string             `json:"date_verified"`
}

// Fee returns a published extra-fee description, or "" when unpublished.
func (c Courier) Fee(key string) string {
	if v, ok := c.ExtraFees[key]; ok && v != nil {
		return *v
	}
	return ""
}

// Category holds duty, OPT and VAT rates for an item category.
type Category struct {
	Category   string   `json:"category"`
	DutyPct    float64  `json:"duty_pct"`
	OptPct     float64  `json:"opt_pct"`
	VatPct     float64  `json:"vat_pct"`
	Items      []string `json:"items"`
	Note       string   `json:"note,omitempty"`
	Confidence string   `json:"confidence"`
	Source     string   `json:"source"`
}

// WorkedExample is an official customs worked example.
type WorkedExample struct {
	Item         string  `json:"item"`
	InvoiceUSD   float64 `json:"invoice_usd"`
	InsuranceUSD float64 `json:"insurance_usd"`
	FreightUSD   float64 `json:"freight_usd"`
	CIFUSD       float64 `json:"cif_usd"`
	FX           float64 `json:"fx"`
	CIFTTD       float64 `json:"cif_ttd"`
	DutyPct      float64 `json:"duty_pct"`
	DutyTTD      float64 `json:"duty_ttd"`
	OptTTD       float64 `json:"opt_ttd"`
	VatTTD       float64 `json:"vat_ttd"`
	TotalTTD     float64 `json:"total_ttd"`
}

// TaxRules holds the T&T customs formulas and default rates.
type TaxRules struct {
	CurrencyOfAssessment string `json:"currency_of_assessment"`
	CustomsValue         struct {
		Name    string `json:"name"`
		Formula string `json:"formula"`
		Source  string `json:"source"`
	} `json:"customs_value"`
	OnlinePurchaseTax struct {
		RatePct float64 `json:"rate_pct"`
		Formula string  `json:"formula"`
	} `json:"online_purchase_tax"`
	VAT struct {
		RatePct float64 `json:"rate_pct"`
		Formula string  `json:"formula"`
	} `json:"vat"`
	TotalFormula           string          `json:"total_formula"`
	WorkedExamplesOfficial []WorkedExample `json:"worked_examples_official"`
}

// FXRate holds the Central Bank USD/TTD reference rates.
type FXRate struct {
	Pair             string  `json:"pair"`
	Source           string  `json:"source"`
	SourceURL        string  `json:"source_url"`
	LatestDateOnPage string  `json:"latest_date_on_page"`
	USDBuyingRate    float64 `json:"usd_buying_rate"`
	USDSellingRate   float64 `json:"usd_selling_rate"`
}

// Dataset is the full verified LandedTT dataset.
type Dataset struct {
	Dataset          string     `json:"dataset"`
	LastVerifiedDate string     `json:"last_verified_date"`
	Couriers         []Courier  `json:"couriers"`
	TaxRules         TaxRules   `json:"tax_rules"`
	Categories       []Category `json:"categories"`
	FXRate           FXRate     `json:"fx_rate"`
	Disclaimer       string     `json:"disclaimer"`
}

// Load parses the embedded dataset.
func Load() (*Dataset, error) {
	return Parse(embedded)
}

// Embedded returns the raw embedded dataset bytes.
func Embedded() []byte { return embedded }

// Parse parses a dataset from JSON bytes and checks basic invariants.
func Parse(b []byte) (*Dataset, error) {
	var d Dataset
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("decode dataset: %w", err)
	}
	if len(d.Couriers) == 0 {
		return nil, fmt.Errorf("dataset has no couriers")
	}
	if len(d.Categories) == 0 {
		return nil, fmt.Errorf("dataset has no categories")
	}
	if d.FXRate.USDSellingRate <= 0 {
		return nil, fmt.Errorf("dataset fx selling rate must be positive")
	}
	if d.TaxRules.VAT.RatePct <= 0 {
		return nil, fmt.Errorf("dataset VAT rate must be positive")
	}
	return &d, nil
}

// CourierByID finds a courier by id.
func (d *Dataset) CourierByID(id string) (Courier, bool) {
	for _, c := range d.Couriers {
		if c.ID == id {
			return c, true
		}
	}
	return Courier{}, false
}

// CategoryByName finds a category by its exact name.
func (d *Dataset) CategoryByName(name string) (Category, bool) {
	for _, c := range d.Categories {
		if c.Category == name {
			return c, true
		}
	}
	return Category{}, false
}

// TableTotals decodes a courier's generic "table" object of weight -> total.
func (r RateStructure) TableTotals() map[string]float64 {
	out := map[string]float64{}
	if len(r.Table) == 0 {
		return out
	}
	_ = json.Unmarshal(r.Table, &out)
	return out
}

// CourierIDs returns courier ids in dataset order.
func (d *Dataset) CourierIDs() []string {
	ids := make([]string, 0, len(d.Couriers))
	for _, c := range d.Couriers {
		ids = append(ids, c.ID)
	}
	return ids
}

// CategoryNames returns category names sorted alphabetically.
func (d *Dataset) CategoryNames() []string {
	names := make([]string, 0, len(d.Categories))
	for _, c := range d.Categories {
		names = append(names, c.Category)
	}
	sort.Strings(names)
	return names
}

// Deref returns the value of p or 0 when nil.
func Deref(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}
