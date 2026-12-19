// Package calculator implements the LandedTT landed-cost engine: courier freight
// tiers, published surcharges, T&T customs duty, Online Purchase Tax, VAT and
// USD/TTD conversion. Its rules mirror the browser engine in src/engine so the
// API and the static site produce identical quotes.
package calculator

import (
	"math"

	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/tariff"
)

// VolumetricDivisorIn is the cubic-inch divisor used by couriers that bill
// dimensional weight (L x W x H / 139).
const VolumetricDivisorIn = 139.0

// Round2 rounds to two decimal places, half away from zero.
//
// Every amount in this engine is non-negative, and money values are scaled by
// 100 with round-half-up so results match the browser engine's
// Math.round((value + Number.EPSILON) * 100) / 100 exactly. Float arithmetic in
// both runtimes is IEEE-754 double precision, so identical operation order
// yields identical cents.
func Round2(v float64) float64 {
	return math.Floor((v+jsEpsilon)*100+0.5) / 100
}

// jsEpsilon is Number.EPSILON from ECMAScript.
const jsEpsilon = 2.220446049250313e-16

// USDToTTD converts and rounds to cents.
func USDToTTD(usd, fx float64) float64 { return Round2(usd * fx) }

// TTDToUSD converts and rounds to cents.
func TTDToUSD(ttd, fx float64) float64 {
	if fx == 0 {
		return 0
	}
	return Round2(ttd / fx)
}

// CeilWholeLb rounds fractional pounds up to the next whole pound.
func CeilWholeLb(w float64) float64 { return math.Ceil(w - 1e-9) }

// CeilHalfLb rounds up to the next half pound.
func CeilHalfLb(w float64) float64 { return math.Ceil(w*2-1e-9) / 2 }

// PerHundredOrPart charges dollarsPerHundred for every USD 100 or part thereof.
func PerHundredOrPart(valueUSD, dollarsPerHundred float64) float64 {
	if valueUSD <= 0 {
		return 0
	}
	return math.Ceil(valueUSD/100-1e-9) * dollarsPerHundred
}

// Dimensions are optional package dimensions in inches.
type Dimensions struct {
	LengthIn float64 `json:"length_in"`
	WidthIn  float64 `json:"width_in"`
	HeightIn float64 `json:"height_in"`
}

// Complete reports whether all three dimensions are positive.
func (d *Dimensions) Complete() bool {
	return d != nil && d.LengthIn > 0 && d.WidthIn > 0 && d.HeightIn > 0
}

// VolumetricLb returns the dimensional weight in pounds.
func (d *Dimensions) VolumetricLb() float64 {
	if !d.Complete() {
		return 0
	}
	return d.LengthIn * d.WidthIn * d.HeightIn / VolumetricDivisorIn
}

// Inputs describe a shipment to quote.
type Inputs struct {
	ItemValueUSD  float64     `json:"item_value_usd"`
	WeightLb      float64     `json:"weight_lb"`
	Category      string      `json:"category"`
	CustomDutyPct *float64    `json:"custom_duty_pct,omitempty"`
	CustomOptPct  *float64    `json:"custom_opt_pct,omitempty"`
	CustomVatPct  *float64    `json:"custom_vat_pct,omitempty"`
	Destination   string      `json:"destination"`
	PreAlerted    *bool       `json:"pre_alerted,omitempty"`
	FXRate        *float64    `json:"fx_rate,omitempty"`
	Dimensions    *Dimensions `json:"dimensions,omitempty"`
}

// LineItem is one row of a courier quote breakdown.
type LineItem struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	AmountUSD *float64 `json:"amount_usd"`
	AmountTTD *float64 `json:"amount_ttd"`
	Status    string   `json:"status"`
	Note      string   `json:"note,omitempty"`
}

// CustomsBreakdown is the T&T customs assessment.
type CustomsBreakdown struct {
	CIFUSD      float64 `json:"cif_usd"`
	CIFTTD      float64 `json:"cif_ttd"`
	DutyTTD     float64 `json:"duty_ttd"`
	OptTTD      float64 `json:"opt_ttd"`
	VatTTD      float64 `json:"vat_ttd"`
	TotalTaxTTD float64 `json:"total_tax_ttd"`
	DutyPct     float64 `json:"duty_pct"`
	OptPct      float64 `json:"opt_pct"`
	VatPct      float64 `json:"vat_pct"`
}

// CourierQuote is the landed-cost quote for one courier.
type CourierQuote struct {
	CourierID         string            `json:"courier_id"`
	OfficialName      string            `json:"official_name"`
	Calculable        bool              `json:"calculable"`
	Ranked            bool              `json:"ranked"`
	Rank              *int              `json:"rank"`
	ExclusionReason   string            `json:"exclusion_reason,omitempty"`
	BilledWeightLb    *float64          `json:"billed_weight_lb"`
	Lines             []LineItem        `json:"lines"`
	Customs           *CustomsBreakdown `json:"customs"`
	CourierChargesUSD float64           `json:"courier_charges_usd"`
	CourierChargesTTD float64           `json:"courier_charges_ttd"`
	GrandTotalUSD     *float64          `json:"grand_total_usd"`
	GrandTotalTTD     *float64          `json:"grand_total_ttd"`
	Incomplete        bool              `json:"incomplete"`
	IncompleteReasons []string          `json:"incomplete_reasons"`
	Notes             []string          `json:"notes"`
	Badges            []string          `json:"badges"`
}

// WeightInfo describes how billable weight was derived.
type WeightInfo struct {
	ActualLb     float64  `json:"actual_lb"`
	VolumetricLb *float64 `json:"volumetric_lb"`
	Basis        string   `json:"basis"`
}

// Comparison is the ranked comparison across all couriers.
type Comparison struct {
	Inputs   Inputs         `json:"inputs"`
	DutyPct  float64        `json:"duty_pct"`
	OptPct   float64        `json:"opt_pct"`
	VatPct   float64        `json:"vat_pct"`
	Weight   WeightInfo     `json:"weight"`
	Ranked   []CourierQuote `json:"ranked"`
	Unranked []CourierQuote `json:"unranked"`
	Best     *CourierQuote  `json:"best,omitempty"`
}

// Engine quotes shipments against a dataset.
type Engine struct {
	data *tariff.Dataset
}

// New creates an engine.
func New(d *tariff.Dataset) *Engine { return &Engine{data: d} }

// Dataset returns the underlying dataset.
func (e *Engine) Dataset() *tariff.Dataset { return e.data }

func ptr(v float64) *float64 { x := Round2(v); return &x }

func (e *Engine) line(key, label string, usd, ttd *float64, status, note string) LineItem {
	return LineItem{Key: key, Label: label, AmountUSD: usd, AmountTTD: ttd, Status: status, Note: note}
}

func (e *Engine) unpublished(key, label string) LineItem {
	return e.line(key, label, nil, nil, "not_published", "Not published")
}

func (e *Engine) usdLine(key, label string, usd, fx float64, note string) LineItem {
	return e.line(key, label, ptr(usd), ptr(USDToTTD(usd, fx)), "calculated", note)
}

func (e *Engine) ttdLine(key, label string, ttd, fx float64, note string) LineItem {
	return e.line(key, label, ptr(TTDToUSD(ttd, fx)), ptr(ttd), "calculated", note)
}

func orDefault(p *float64, d float64) float64 {
	if p == nil {
		return d
	}
	return *p
}

// TaxRates resolves duty, OPT and VAT percentages for the inputs.
func (e *Engine) TaxRates(in Inputs) (duty, opt, vat float64) {
	cd := orDefault(in.CustomDutyPct, 20)
	co := orDefault(in.CustomOptPct, 7)
	cv := orDefault(in.CustomVatPct, 12.5)
	if in.Category == "custom" {
		return cd, co, cv
	}
	c, ok := e.data.CategoryByName(in.Category)
	if !ok {
		return cd, co, cv
	}
	return c.DutyPct, c.OptPct, c.VatPct
}

// CustomsTaxes applies the official T&T formulas:
//
//	CIF  = item + insurance + freight (+ fuel, treated as freight)
//	Duty = CIF_TTD x duty%
//	OPT  = CIF_TTD x opt%
//	VAT  = (CIF_TTD + Duty + OPT) x vat%
func CustomsTaxes(cifUSD, fx, dutyPct, optPct, vatPct float64) CustomsBreakdown {
	cifTTD := Round2(cifUSD * fx)
	duty := Round2(cifTTD * (dutyPct / 100))
	opt := Round2(cifTTD * (optPct / 100))
	vat := Round2((cifTTD + duty + opt) * (vatPct / 100))
	return CustomsBreakdown{
		CIFUSD: Round2(cifUSD), CIFTTD: cifTTD, DutyTTD: duty, OptTTD: opt, VatTTD: vat,
		TotalTaxTTD: Round2(duty + opt + vat), DutyPct: dutyPct, OptPct: optPct, VatPct: vatPct,
	}
}

func nonNil(s []string) []string {
	out := make([]string, 0, len(s))
	seen := map[string]bool{}
	for _, v := range s {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
