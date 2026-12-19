package calculator

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

func (e *Engine) fx(in Inputs) float64 {
	if in.FXRate != nil && *in.FXRate > 0 {
		return *in.FXRate
	}
	return e.data.FXRate.USDSellingRate
}

func (e *Engine) preAlerted(in Inputs) bool {
	return in.PreAlerted == nil || *in.PreAlerted
}

func (e *Engine) freightUSDOf(f FreightResult, fx float64) float64 {
	if f.FreightUSD != nil {
		return *f.FreightUSD
	}
	if f.FreightTTD != nil {
		return TTDToUSD(*f.FreightTTD, fx)
	}
	return 0
}

// effectiveWeight returns the weight used for a courier's freight. When
// dimensions are supplied, couriers that bill dimensional weight use the
// greater of actual and volumetric weight.
func (e *Engine) effectiveWeight(courierID string, in Inputs) (float64, bool) {
	if in.Dimensions.Complete() && dimensionalCouriers[courierID] {
		vol := in.Dimensions.VolumetricLb()
		if vol > in.WeightLb {
			return vol, true
		}
	}
	return in.WeightLb, false
}

func excluded(c CourierQuote) CourierQuote { return c }

// QuoteCourier quotes a single courier.
func (e *Engine) QuoteCourier(courierID string, in Inputs) (CourierQuote, error) {
	c, ok := e.data.CourierByID(courierID)
	if !ok {
		return CourierQuote{}, fmt.Errorf("unknown courier %q", courierID)
	}
	fx := e.fx(in)
	weight, dimensional := e.effectiveWeight(courierID, in)
	freight := e.Freight(courierID, weight)
	notes := append([]string{}, freight.Notes...)
	if in.Dimensions.Complete() && dimensionalCouriers[courierID] {
		filtered := notes[:0]
		for _, n := range notes {
			if n != "This calculator uses actual entered weight because package dimensions were not collected." {
				filtered = append(filtered, n)
			}
		}
		notes = filtered
		if !dimensional {
			notes = append(notes, fmt.Sprintf("Actual weight %s lb is at least the dimensional weight %s lb; billable weight uses actual weight.", num(in.WeightLb), num(Round2(in.Dimensions.VolumetricLb()))))
		}
	}
	if dimensional {
		notes = append(notes, fmt.Sprintf("Dimensional weight %s lb exceeds actual %s lb; billable weight uses dimensional weight.", num(Round2(weight)), num(in.WeightLb)))
	}
	lines := []LineItem{e.usdLine("item", "Item cost", in.ItemValueUSD, fx, "")}
	incompleteReasons := []string{}
	badges := []string{}

	unranked := func(reason string, billed *float64) CourierQuote {
		return CourierQuote{
			CourierID: c.ID, OfficialName: c.OfficialName, Calculable: false, Ranked: false,
			ExclusionReason: reason, BilledWeightLb: billed, Lines: lines,
			Incomplete: true, IncompleteReasons: []string{reason}, Notes: nonNil(notes),
			Badges: []string{"Not ranked"},
		}
	}

	if courierID == "ezone" {
		q := unranked("Rate unit unconfirmed — check directly with eZone", nil)
		q.Notes = nonNil(freight.Notes)
		q.Badges = []string{"Rate unit unconfirmed"}
		return q, nil
	}
	if !freight.Calculable {
		reason := freight.Reason
		if reason == "" {
			reason = "Freight cannot be calculated from published rates."
		}
		return unranked(reason, freight.BilledWeightLb), nil
	}

	if freight.FreightTTD != nil {
		note := ""
		if len(freight.Notes) > 0 {
			note = freight.Notes[0]
		}
		lines = append(lines, e.ttdLine("freight", "Base air freight", *freight.FreightTTD, fx, note))
	} else {
		v := 0.0
		if freight.FreightUSD != nil {
			v = *freight.FreightUSD
		}
		lines = append(lines, e.usdLine("freight", "Base air freight", v, fx, ""))
	}

	freightUSD := e.freightUSDOf(freight, fx)
	billedWeight := weight
	if freight.BilledWeightLb != nil {
		billedWeight = *freight.BilledWeightLb
	}
	tobago := in.Destination == "tobago"
	value := in.ItemValueUSD

	var fuelUSD, fuelTTD, handlingUSD, handlingTTD, insuranceUSD, tobagoUSD, tobagoTTD, otherUSD float64

	switch courierID {
	case "jetpak":
		lines = append(lines, e.line("fuel", "Fuel surcharge", nil, nil, "not_published", "Not published"))
		hf := c.Fee("handling_fee")
		if hf == "" {
			hf = "Included"
		}
		lines = append(lines, e.line("handling", "Handling / admin / service fee", ptr(0), ptr(0), "included", hf))
		lines = append(lines, e.unpublished("insurance", "Insurance"), e.unpublished("brokerage", "Brokerage"))
		if value > 2500 {
			otherUSD += 35
			lines = append(lines, e.usdLine("sed", "SED fee", 35, fx, c.Fee("sed_fee")))
		}
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "Tobago surcharge is not published.")
		}
		badges = append(badges, "All-inclusive freight")
	case "csf":
		fuelUSD = Round2(freightUSD * 0.17)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, c.Fee("fuel_surcharge")))
		handlingTTD = 0.63
		lines = append(lines, e.ttdLine("handling", "Handling / admin / service fee", handlingTTD, fx, c.Fee("vat_on_handling")))
		insuranceUSD = math.Max(1, PerHundredOrPart(value, 1))
		lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")))
		lines = append(lines, e.unpublished("brokerage", "Brokerage"))
		if tobago {
			tobagoUSD = 2
			lines = append(lines, e.usdLine("tobago", "Tobago fee", tobagoUSD, fx, c.Fee("tobago_surcharge")))
		}
		notes = append(notes, "Insurance uses the published USD 1 per USD 100 or part rule, with the published USD 1.00 minimum.")
	case "swiftbox":
		fuelUSD = Round2(freightUSD * 0.2)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, c.Fee("fuel_surcharge")))
		lines = append(lines, e.line("handling", "Handling / admin / service fee", ptr(0), ptr(0), "included", "No separate handling fee published"))
		insuranceUSD = math.Max(2, PerHundredOrPart(math.Min(value, 500), 1))
		if insuranceUSD < 2 {
			insuranceUSD = 2
		}
		lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")))
		br := c.Fee("brokerage")
		if br == "" {
			br = "No brokerage fee"
		}
		lines = append(lines, e.line("brokerage", "Brokerage", ptr(0), ptr(0), "included", br))
		if tobago {
			if in.WeightLb <= 50 {
				tobagoTTD = 30
				lines = append(lines, e.ttdLine("tobago", "Tobago fee", tobagoTTD, fx, c.Fee("tobago_delivery")))
			} else {
				lines = append(lines, e.line("tobago", "Tobago fee", nil, nil, "not_published", "Higher Tobago fee over 50 lb is not published"))
				incompleteReasons = append(incompleteReasons, "Swiftbox Tobago fee over 50 lb is not published.")
			}
		}
	case "aeropost":
		lines = append(lines, e.unpublished("fuel", "Fuel surcharge"))
		service := 4.99
		if e.preAlerted(in) {
			service = 2.99
		}
		handlingUSD = Round2(service * (1 + e.data.TaxRules.VAT.RatePct/100)) // matches browser expression order
		lines = append(lines, e.usdLine("handling", "Handling / admin / service fee", handlingUSD, fx,
			fmt.Sprintf("%s VAT applied at the official %s%% rate.", c.Fee("service_charge"), num(e.data.TaxRules.VAT.RatePct))))
		lines = append(lines, e.unpublished("insurance", "Insurance"))
		lines = append(lines, e.line("brokerage", "Brokerage", ptr(0), ptr(0), "not_applicable", "Published brokerage applies only to commercial shipments requiring formal entry."))
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "aeropost Tobago fee is not published.")
		}
		if e.preAlerted(in) {
			notes = append(notes, "Pre-alerted service charge used.")
		} else {
			notes = append(notes, "Not pre-alerted service charge used.")
		}
	case "web_source":
		fuelUSD = Round2(freightUSD * 0.17)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, c.Fee("fuel_surcharge")))
		lines = append(lines, e.unpublished("handling", "Handling / admin / service fee"))
		insuranceUSD = PerHundredOrPart(value, 1)
		lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")+" Included here as the published optional insurance."))
		lines = append(lines, e.unpublished("brokerage", "Brokerage"))
		if value >= 2500 {
			otherUSD += 25
			lines = append(lines, e.usdLine("eei", "EEI / SED fee", 25, fx, c.Fee("eei_fee")))
		}
		if tobago {
			note := c.Fee("tobago_delivery")
			if note == "" {
				note = "Not published"
			}
			lines = append(lines, e.line("tobago", "Tobago fee", nil, nil, "not_published", note))
			incompleteReasons = append(incompleteReasons, "Web Source Tobago fee depends on size and/or weight and is not published as an amount.")
		}
	case "tropical_express":
		fuelUSD = Round2(freightUSD * 0.19)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, "19% of air freight. The published figure is 19%; this calculator applies it to freight."))
		lines = append(lines, e.unpublished("handling", "Handling / admin / service fee"), e.unpublished("insurance", "Insurance"))
		lines = append(lines, e.line("brokerage", "Brokerage", nil, nil, "excluded_unconfirmed", "3% brokerage is published, but the calculation base is not. Brokerage is omitted from the total."))
		incompleteReasons = append(incompleteReasons, "Tropical Express brokerage base is not published, so 3% brokerage is omitted.")
		if value > 2500 {
			otherUSD += 75
			lines = append(lines, e.usdLine("sed", "SED fee", 75, fx, c.Fee("sed_fee")))
		}
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "Tropical Express Tobago fee is not published.")
		}
		badges = append(badges, "Member rates")
	case "ship_blue_sky":
		fuelUSD = Round2(freightUSD * 0.17)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, "17% on all shipments, applied here to air freight."))
		handlingUSD = Round2(billedWeight * 0.75)
		lines = append(lines, e.usdLine("handling", "Handling / admin / service fee", handlingUSD, fx, c.Fee("admin_fee")))
		insuranceUSD = PerHundredOrPart(math.Min(value, 300), 1)
		lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")))
		lines = append(lines, e.unpublished("brokerage", "Brokerage"))
		if tobago {
			tobagoUSD = 2
			lines = append(lines, e.usdLine("tobago", "Tobago fee", tobagoUSD, fx, c.Fee("tobago_delivery")))
		}
	case "islanders":
		fuelUSD = Round2(freightUSD * 0.17)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, c.Fee("fuel_surcharge")))
		lines = append(lines, e.unpublished("handling", "Handling / admin / service fee"))
		insuranceUSD = PerHundredOrPart(value, 1)
		lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")))
		lines = append(lines, e.unpublished("brokerage", "Brokerage"))
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "Islanders Tobago skybox fee is not published.")
		}
	case "trinebox":
		if freight.FreightTTD != nil {
			fuelTTD = Round2(*freight.FreightTTD * 0.13)
			lines = append(lines, e.ttdLine("fuel", "Fuel surcharge", fuelTTD, fx, c.Fee("fuel_surcharge")))
		} else {
			fuelUSD = Round2(freightUSD * 0.13)
			lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, c.Fee("fuel_surcharge")))
		}
		handlingTTD = Round2(20 * (1 + e.data.TaxRules.VAT.RatePct/100))
		lines = append(lines, e.ttdLine("handling", "Handling / admin / service fee", handlingTTD, fx,
			fmt.Sprintf("%s. VAT applied at %s%%.", c.Fee("handling_fee"), num(e.data.TaxRules.VAT.RatePct))))
		if value > 100 {
			insuranceUSD = PerHundredOrPart(value, 2.5)
			lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")))
		} else {
			lines = append(lines, e.line("insurance", "Insurance", ptr(0), ptr(0), "included", "Published cover up to USD 100; additional insurance applies above USD 100."))
		}
		lines = append(lines, e.unpublished("brokerage", "Brokerage"))
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "Trinebox Tobago fee is not published.")
		}
	case "dexpress":
		lines = append(lines, e.unpublished("fuel", "Fuel surcharge"), e.unpublished("handling", "Handling / admin / service fee"),
			e.unpublished("insurance", "Insurance"), e.unpublished("brokerage", "Brokerage"))
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "DExpress Tobago fee is not published.")
		}
		badges = append(badges, "Currency shown as $")
	case "first_class":
		fuelUSD = Round2(freightUSD * 0.17)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, c.Fee("fuel_surcharge")))
		lines = append(lines, e.unpublished("handling", "Handling / admin / service fee"))
		insuranceUSD = PerHundredOrPart(value, 1)
		lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")))
		lines = append(lines, e.unpublished("brokerage", "Brokerage"))
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "First Class Tobago fee is not published.")
		}
	case "jet_box":
		fuelUSD = Round2(billedWeight * 0.77)
		lines = append(lines, e.usdLine("fuel", "Fuel surcharge", fuelUSD, fx, c.Fee("fuel_surcharge")))
		handlingTTD = 15
		lines = append(lines, e.ttdLine("handling", "Handling / admin / service fee", handlingTTD, fx, c.Fee("handling_fee")))
		insuranceUSD = PerHundredOrPart(value, 1)
		lines = append(lines, e.usdLine("insurance", "Insurance", insuranceUSD, fx, c.Fee("insurance")))
		lines = append(lines, e.line("brokerage", "Brokerage", ptr(0), ptr(0), "included", "Customs brokerage & clearance included"))
		if tobago {
			lines = append(lines, e.unpublished("tobago", "Tobago fee"))
			incompleteReasons = append(incompleteReasons, "Jet Box advertises door-to-door delivery in T&T, but a separate Tobago fee is not published.")
		}
	}

	fuelForCIF := fuelUSD
	if fuelTTD != 0 {
		fuelForCIF += TTDToUSD(fuelTTD, fx)
	}
	cifUSD := Round2(value + insuranceUSD + freightUSD + fuelForCIF)
	dutyPct, optPct, vatPct := e.TaxRates(in)
	customs := CustomsTaxes(cifUSD, fx, dutyPct, optPct, vatPct)

	lines = append(lines,
		e.line("cif", "CIF customs value", ptr(customs.CIFUSD), ptr(customs.CIFTTD), "calculated", e.data.TaxRules.CustomsValue.Formula),
		e.line("duty", "Import Duty", ptr(TTDToUSD(customs.DutyTTD, fx)), ptr(customs.DutyTTD), "calculated", fmt.Sprintf("%s%% of CIF", num(dutyPct))),
		e.line("opt", "Online Purchase Tax", ptr(TTDToUSD(customs.OptTTD, fx)), ptr(customs.OptTTD), "calculated", fmt.Sprintf("%s%% of CIF", num(optPct))),
		e.line("vat", "VAT", ptr(TTDToUSD(customs.VatTTD, fx)), ptr(customs.VatTTD), "calculated", fmt.Sprintf("%s%% of (CIF + Duty + OPT)", num(vatPct))),
	)

	charges := Round2(freightUSD + fuelUSD + TTDToUSD(fuelTTD, fx) + handlingUSD + ttdPart(handlingTTD, fx) +
		insuranceUSD + tobagoUSD + ttdPart(tobagoTTD, fx) + otherUSD)
	chargesTTD := USDToTTD(charges, fx)
	grandTTD := Round2(USDToTTD(value, fx) + chargesTTD + customs.TotalTaxTTD)
	grandUSD := TTDToUSD(grandTTD, fx)
	lines = append(lines, e.line("total", "Grand Total", ptr(grandUSD), ptr(grandTTD), "calculated", ""))

	if len(incompleteReasons) > 0 {
		badges = append(badges, "Published fees only")
	}

	return CourierQuote{
		CourierID: c.ID, OfficialName: c.OfficialName, Calculable: true, Ranked: true,
		BilledWeightLb: freight.BilledWeightLb, Lines: lines, Customs: &customs,
		CourierChargesUSD: charges, CourierChargesTTD: chargesTTD,
		GrandTotalUSD: ptr(grandUSD), GrandTotalTTD: ptr(grandTTD),
		Incomplete: len(incompleteReasons) > 0, IncompleteReasons: incompleteReasons,
		Notes: nonNil(notes), Badges: nonNil(badges),
	}, nil
}

func ttdPart(ttd, fx float64) float64 {
	if ttd != 0 {
		return TTDToUSD(ttd, fx)
	}
	return 0
}

// Compare quotes every courier and ranks them by grand total TTD. Complete
// quotes rank ahead of quotes with unpublished fees.
func (e *Engine) Compare(in Inputs) Comparison {
	duty, opt, vat := e.TaxRates(in)
	var calculable, unranked []CourierQuote
	for _, c := range e.data.Couriers {
		q, err := e.QuoteCourier(c.ID, in)
		if err != nil {
			continue
		}
		if q.Ranked && q.GrandTotalTTD != nil {
			calculable = append(calculable, q)
		} else {
			unranked = append(unranked, q)
		}
	}
	sort.SliceStable(calculable, func(i, j int) bool {
		a, b := calculable[i], calculable[j]
		if *a.GrandTotalTTD != *b.GrandTotalTTD {
			return *a.GrandTotalTTD < *b.GrandTotalTTD
		}
		return localeCompare(a.OfficialName, b.OfficialName) < 0
	})
	ranked := make([]CourierQuote, 0, len(calculable))
	for _, q := range calculable {
		if !q.Incomplete {
			ranked = append(ranked, q)
		}
	}
	for _, q := range calculable {
		if q.Incomplete {
			ranked = append(ranked, q)
		}
	}
	for i := range ranked {
		r := i + 1
		ranked[i].Rank = &r
	}
	if ranked == nil {
		ranked = []CourierQuote{}
	}
	if unranked == nil {
		unranked = []CourierQuote{}
	}
	weight := WeightInfo{ActualLb: in.WeightLb, Basis: "actual"}
	if in.Dimensions.Complete() {
		v := Round2(in.Dimensions.VolumetricLb())
		weight.VolumetricLb = &v
		weight.Basis = "actual; dimensional weight applied for couriers that bill it"
	}
	out := Comparison{Inputs: in, DutyPct: duty, OptPct: opt, VatPct: vat, Weight: weight, Ranked: ranked, Unranked: unranked}
	for i := range ranked {
		if !ranked[i].Incomplete {
			best := ranked[i]
			out.Best = &best
			break
		}
	}
	if out.Best == nil && len(ranked) > 0 {
		best := ranked[0]
		out.Best = &best
	}
	return out
}

// localeCompare approximates String.prototype.localeCompare for ASCII names:
// letters compare case-insensitively, with lowercase ordered before uppercase
// when the letters are otherwise equal.
func localeCompare(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		if la < lb {
			return -1
		}
		return 1
	}
	switch {
	case a == b:
		return 0
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}
