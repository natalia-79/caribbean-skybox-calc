package calculator

import (
	"fmt"
	"math"
	"strconv"

	"github.com/natalia-79/caribbean-skybox-calc/services/rate-engine/internal/tariff"
)

// FreightResult is the base air freight for one courier.
type FreightResult struct {
	FreightUSD     *float64
	FreightTTD     *float64
	BilledWeightLb *float64
	Calculable     bool
	Reason         string
	Notes          []string
}

func fptr(v float64) *float64 { x := v; return &x }

func lookup(table map[string]float64, key string) (*float64, bool) {
	v, ok := table[key]
	if !ok {
		return nil, false
	}
	return fptr(v), true
}

func billedNote(entered, billed float64) string {
	if billed != entered {
		return fmt.Sprintf("Entered %s lb billed as %s lb.", num(entered), num(billed))
	}
	return ""
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (e *Engine) courier(id string) tariff.Courier {
	c, _ := e.data.CourierByID(id)
	return c
}

func (e *Engine) jetpakFreight(w float64) FreightResult {
	c := e.courier("jetpak")
	billed := math.Max(1, CeilWholeLb(w))
	tiers := c.RateStructure.Tiers
	tier := func(i int) float64 {
		if i < len(tiers) {
			return tariff.Deref(tiers[i].RateUSDPerLb)
		}
		return 0
	}
	rate := tier(2)
	if billed == 1 {
		rate = tier(0)
	} else if billed <= 5 {
		rate = tier(1)
	}
	return FreightResult{FreightUSD: fptr(Round2(billed * rate)), BilledWeightLb: fptr(billed), Calculable: true,
		Notes: nonNil([]string{c.RateStructure.Rounding, billedNote(w, billed)})}
}

func (e *Engine) csfFreight(w float64) FreightResult {
	c := e.courier("csf")
	table := c.RateStructure.TableUSDTotal
	if w <= 5 {
		billed := math.Max(0.5, CeilHalfLb(w))
		key := strconv.FormatFloat(billed, 'f', 1, 64)
		total, ok := lookup(table, key)
		if !ok {
			return FreightResult{BilledWeightLb: fptr(billed), Reason: fmt.Sprintf("CSF table has no published total for %s lb.", key), Notes: []string{}}
		}
		notes := []string{}
		if billed != w {
			notes = append(notes, fmt.Sprintf("CSF publishes 0.5 lb table steps through 5 lb; %s lb uses the %s lb published total.", num(w), key))
		}
		return FreightResult{FreightUSD: total, BilledWeightLb: fptr(billed), Calculable: true, Notes: notes}
	}
	note := c.RateStructure.Note
	if note == "" {
		note = "6.0 lbs and over charged per lb."
	}
	return FreightResult{FreightUSD: fptr(Round2(w * tariff.Deref(c.RateStructure.PerLbFrom6Lb))), BilledWeightLb: fptr(w), Calculable: true,
		Notes: []string{note, "CSF does not publish a rounding rule for weights of 6 lb and over; freight uses the entered weight."}}
}

func (e *Engine) swiftboxFreight(w float64) FreightResult {
	c := e.courier("swiftbox")
	billed := math.Max(1, CeilWholeLb(w))
	return FreightResult{FreightUSD: fptr(Round2(billed * tariff.Deref(c.RateStructure.RateUSDPerLb))), BilledWeightLb: fptr(billed), Calculable: true,
		Notes: nonNil([]string{c.RateStructure.Rounding, billedNote(w, billed)})}
}

func (e *Engine) aeropostFreight(w float64) FreightResult {
	c := e.courier("aeropost")
	table := c.RateStructure.TableUSDTotal
	additional := tariff.Deref(c.RateStructure.EachAdditionalLbUSD)
	over35 := tariff.Deref(c.RateStructure.Over35LbUSDPerLb)
	if w <= 0.5 {
		total, ok := lookup(table, "0.5")
		notes := []string{}
		if w < 0.5 {
			notes = append(notes, "aeropost publishes a 0.5 lb rate; lighter weights use that published 0.5 lb total.")
		}
		return FreightResult{FreightUSD: total, BilledWeightLb: fptr(0.5), Calculable: ok, Notes: notes}
	}
	billed := math.Max(1, CeilWholeLb(w))
	notes := []string{}
	if billed != w {
		notes = append(notes, fmt.Sprintf("aeropost table is published at whole-pound steps after 0.5 lb; %s lb uses the %s lb calculation.", num(w), num(billed)))
	}
	if billed <= 3 {
		total, ok := lookup(table, num(billed))
		r := FreightResult{FreightUSD: total, BilledWeightLb: fptr(billed), Calculable: ok, Notes: notes}
		if !ok {
			r.Reason = fmt.Sprintf("aeropost has no published total for %s lb.", num(billed))
		}
		return r
	}
	three := table["3"]
	if billed <= 35 {
		return FreightResult{FreightUSD: fptr(Round2(three + (billed-3)*additional)), BilledWeightLb: fptr(billed), Calculable: true, Notes: notes}
	}
	thirtyFive := three + 32*additional
	notes = append(notes, "aeropost lists USD 3.15 per lb over 35 lb without stating whether that rate replaces the whole shipment. This calculator applies USD 3.15 only to pounds above 35, after the published additional-lb rate through 35 lb.")
	return FreightResult{FreightUSD: fptr(Round2(thirtyFive + (billed-35)*over35)), BilledWeightLb: fptr(billed), Calculable: true, Notes: notes}
}

func (e *Engine) webSourceFreight(w float64) FreightResult {
	c := e.courier("web_source")
	table := c.RateStructure.TableUSDTotal
	if w <= 0.5 {
		total, ok := lookup(table, "0.5")
		return FreightResult{FreightUSD: total, BilledWeightLb: fptr(0.5), Calculable: ok, Notes: nonNil([]string{c.RateStructure.Rounding})}
	}
	billed := math.Max(1, CeilWholeLb(w))
	notes := nonNil([]string{c.RateStructure.Rounding, billedNote(w, billed)})
	if billed <= 15 {
		total, ok := lookup(table, num(billed))
		r := FreightResult{FreightUSD: total, BilledWeightLb: fptr(billed), Calculable: ok, Notes: notes}
		if !ok {
			r.Reason = fmt.Sprintf("Web Source has no published total for %s lb.", num(billed))
		}
		return r
	}
	fifteen := table["15"]
	if billed <= 99 {
		notes = append(notes, c.RateStructure.Above15Lb)
		return FreightResult{FreightUSD: fptr(Round2(fifteen + (billed-15)*3.12)), BilledWeightLb: fptr(billed), Calculable: true, Notes: nonNil(notes)}
	}
	ninetyNine := fifteen + (99-15)*3.12
	notes = append(notes, c.RateStructure.Above99Lb)
	return FreightResult{FreightUSD: fptr(Round2(ninetyNine + (billed-99)*3)), BilledWeightLb: fptr(billed), Calculable: true, Notes: nonNil(notes)}
}

func (e *Engine) tropicalFreight(w float64) FreightResult {
	c := e.courier("tropical_express")
	rate := 2.7
	if w <= 5 {
		rate = 3.25
	} else if w <= 25 {
		rate = 2.95
	}
	note := c.RateStructure.Note
	if note == "" {
		note = "SkyBox air freight, member rates"
	}
	return FreightResult{FreightUSD: fptr(Round2(w * rate)), BilledWeightLb: fptr(w), Calculable: true, Notes: []string{note,
		"Tropical Express does not publish a rounding rule; freight uses the entered weight.",
		"Member rates require annual membership of TTD 150.00, which is not added to this package total."}}
}

func (e *Engine) blueSkyFreight(w float64) FreightResult {
	c := e.courier("ship_blue_sky")
	rate := 2.1
	if w <= 1 {
		rate = 3
	} else if w <= 5 {
		rate = 2.5
	} else if w <= 25 {
		rate = 2.2
	}
	return FreightResult{FreightUSD: fptr(Round2(w * rate)), BilledWeightLb: fptr(w), Calculable: true, Notes: nonNil([]string{c.RateStructure.UnitNote,
		"Listed tier prices are treated as USD per lb because a 1 lb shipment at US$3.00 cannot be reconciled with a 2–5 lb total of US$2.50.",
		"Blue Sky does not publish a rounding rule; freight uses the entered weight."})}
}

func (e *Engine) islandersFreight(w float64) FreightResult {
	c := e.courier("islanders")
	table := c.RateStructure.TableUSDTotal
	billed := math.Max(1, CeilWholeLb(w))
	notes := nonNil([]string{c.RateStructure.Rounding, billedNote(w, billed)})
	if billed <= 10 {
		total, ok := lookup(table, num(billed))
		r := FreightResult{FreightUSD: total, BilledWeightLb: fptr(billed), Calculable: ok, Notes: notes}
		if !ok {
			r.Reason = fmt.Sprintf("Islanders has no published total for %s lb.", num(billed))
		}
		return r
	}
	if billed <= 50 {
		notes = append(notes, "11–50 lb uses the published USD 3.10 per lb rate on billed weight.")
		return FreightResult{FreightUSD: fptr(Round2(billed * tariff.Deref(c.RateStructure.PerLb11To50))), BilledWeightLb: fptr(billed), Calculable: true, Notes: notes}
	}
	notes = append(notes, "51 lb and over uses the published USD 3.00 per lb rate on billed weight.")
	return FreightResult{FreightUSD: fptr(Round2(billed * tariff.Deref(c.RateStructure.PerLb51Plus))), BilledWeightLb: fptr(billed), Calculable: true, Notes: notes}
}

func (e *Engine) trineboxFreight(w float64) FreightResult {
	c := e.courier("trinebox")
	notes := nonNil([]string{c.RateStructure.VolumetricWeight, "This calculator uses actual entered weight because package dimensions were not collected."})
	if w <= 1 {
		notes = append(notes, "Trinebox publishes the 1 lb rate as TTD 30.00. Weights at or under 1 lb use that published 1 lb charge.")
		return FreightResult{FreightTTD: fptr(30), BilledWeightLb: fptr(1), Calculable: true, Notes: notes}
	}
	rate := 2.8
	if w <= 25 {
		rate = 3.38
	} else if w <= 50 {
		rate = 2.95
	}
	notes = append(notes, "Trinebox does not publish a rounding rule for weights above 1 lb; freight uses the entered weight.")
	return FreightResult{FreightUSD: fptr(Round2(w * rate)), BilledWeightLb: fptr(w), Calculable: true, Notes: notes}
}

func (e *Engine) dexpressFreight(w float64) FreightResult {
	c := e.courier("dexpress")
	table := c.RateStructure.TableTotals()
	billed := math.Max(1, CeilWholeLb(w))
	notes := nonNil([]string{"DExpress shows rates as $ without an explicit USD label.",
		"DExpress does not publish a rounding rule; fractional weights are billed at the next whole pound to use the published table.",
		billedNote(w, billed)})
	if billed > 99 {
		return FreightResult{BilledWeightLb: fptr(billed), Reason: "DExpress publishes rates only through 99 lb.", Notes: notes}
	}
	if billed <= 15 {
		total, ok := lookup(table, num(billed))
		r := FreightResult{FreightUSD: total, BilledWeightLb: fptr(billed), Calculable: ok, Notes: notes}
		if !ok {
			r.Reason = fmt.Sprintf("DExpress has no published total for %s lb.", num(billed))
		}
		return r
	}
	notes = append(notes, "16–99 lb uses the published USD 3.12 per lb rate on billed weight.")
	return FreightResult{FreightUSD: fptr(Round2(billed * tariff.Deref(c.RateStructure.PerLb16To99))), BilledWeightLb: fptr(billed), Calculable: true, Notes: notes}
}

func (e *Engine) firstClassFreight(w float64) FreightResult {
	c := e.courier("first_class")
	table := c.RateStructure.TableUSDTotal
	billed := math.Max(1, CeilWholeLb(w))
	notes := nonNil([]string{"First Class does not publish a rounding rule; fractional weights are billed at the next whole pound to use the published table.", billedNote(w, billed)})
	if billed <= 16 {
		total, ok := lookup(table, num(billed))
		r := FreightResult{FreightUSD: total, BilledWeightLb: fptr(billed), Calculable: ok, Notes: notes}
		if !ok {
			r.Reason = fmt.Sprintf("First Class has no published total for %s lb.", num(billed))
		}
		return r
	}
	return FreightResult{FreightUSD: fptr(Round2(table["16"] + (billed-16)*tariff.Deref(c.RateStructure.EachAdditionalLbUSD))), BilledWeightLb: fptr(billed), Calculable: true, Notes: notes}
}

func (e *Engine) jetBoxFreight(w float64) FreightResult {
	c := e.courier("jet_box")
	rate := 2.4
	if w <= 50 {
		rate = 2.6
	}
	return FreightResult{FreightUSD: fptr(Round2(w * rate)), BilledWeightLb: fptr(w), Calculable: true, Notes: nonNil([]string{c.RateStructure.VolumetricWeight,
		"Jet Box does not publish a rounding rule; freight uses the entered weight."})}
}

func (e *Engine) ezoneFreight() FreightResult {
	c := e.courier("ezone")
	return FreightResult{Reason: "Rate unit unconfirmed — check directly with eZone", Notes: nonNil([]string{c.RateStructure.UnitNote})}
}

// Freight calculates base air freight for a courier at the given weight.
func (e *Engine) Freight(courierID string, w float64) FreightResult {
	switch courierID {
	case "jetpak":
		return e.jetpakFreight(w)
	case "csf":
		return e.csfFreight(w)
	case "swiftbox":
		return e.swiftboxFreight(w)
	case "aeropost":
		return e.aeropostFreight(w)
	case "web_source":
		return e.webSourceFreight(w)
	case "tropical_express":
		return e.tropicalFreight(w)
	case "ezone":
		return e.ezoneFreight()
	case "ship_blue_sky":
		return e.blueSkyFreight(w)
	case "islanders":
		return e.islandersFreight(w)
	case "trinebox":
		return e.trineboxFreight(w)
	case "dexpress":
		return e.dexpressFreight(w)
	case "first_class":
		return e.firstClassFreight(w)
	case "jet_box":
		return e.jetBoxFreight(w)
	}
	return FreightResult{Reason: "No calculator rule is defined for this courier.", Notes: []string{}}
}

// dimensionalCouriers bill the greater of actual and dimensional weight.
var dimensionalCouriers = map[string]bool{"trinebox": true, "jet_box": true}

// UsesDimensionalWeight reports whether a courier bills dimensional weight.
func UsesDimensionalWeight(id string) bool { return dimensionalCouriers[id] }
