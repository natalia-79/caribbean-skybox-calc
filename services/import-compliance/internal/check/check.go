// Package check screens carts of import items against the sample ruleset.
package check

import (
	"fmt"
	"sort"
	"strings"

	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/rules"
)

// Limits for request validation.
const (
	MaxItems       = 100
	MaxDescription = 300
	MaxQuantity    = 1_000_000
)

// Item is one line of a cart.
type Item struct {
	Description   string   `json:"description,omitempty"`
	HSCode        string   `json:"hs_code,omitempty"`
	Quantity      *float64 `json:"quantity,omitempty"`
	OriginCountry string   `json:"origin_country,omitempty"`
	Category      string   `json:"category,omitempty"`
}

// Request is a cart to screen.
type Request struct {
	Reference string `json:"reference,omitempty"`
	Items     []Item `json:"items"`
}

// ValidationError lists problems with a request.
type ValidationError struct {
	Problems []string `json:"problems"`
}

func (e *ValidationError) Error() string { return strings.Join(e.Problems, "; ") }

// MatchedRule is a rule that applied to an item.
type MatchedRule struct {
	ID        string        `json:"id"`
	Title     string        `json:"title"`
	Outcome   rules.Outcome `json:"outcome"`
	MatchedBy []string      `json:"matched_by"`
	Agencies  []string      `json:"agencies"`
	Permits   []string      `json:"permits"`
	Summary   string        `json:"summary"`
}

// ItemResult is the screening result for one cart line.
type ItemResult struct {
	Index         int           `json:"index"`
	Description   string        `json:"description,omitempty"`
	HSCode        string        `json:"hs_code,omitempty"`
	Quantity      *float64      `json:"quantity,omitempty"`
	OriginCountry string        `json:"origin_country,omitempty"`
	Outcome       rules.Outcome `json:"outcome"`
	MatchedRules  []MatchedRule `json:"matched_rules"`
	Warnings      []string      `json:"warnings"`
}

// Permit groups a required permit with the items that triggered it.
type Permit struct {
	Permit   string   `json:"permit"`
	Agencies []string `json:"agencies"`
	Items    []int    `json:"items"`
	RuleIDs  []string `json:"rule_ids"`
}

// RulesetInfo identifies the ruleset used.
type RulesetInfo struct {
	ID              string   `json:"id"`
	Version         string   `json:"version"`
	Status          string   `json:"status"`
	Disclaimer      string   `json:"disclaimer"`
	SourcesToVerify []string `json:"sources_to_verify"`
}

// Summary counts item outcomes.
type Summary struct {
	Items      int `json:"items"`
	Clear      int `json:"clear"`
	Review     int `json:"review"`
	Restricted int `json:"restricted"`
	Prohibited int `json:"prohibited"`
}

// Result is the screening result for a cart.
type Result struct {
	Reference string        `json:"reference,omitempty"`
	Ruleset   RulesetInfo   `json:"ruleset"`
	Outcome   rules.Outcome `json:"outcome"`
	Summary   Summary       `json:"summary"`
	Items     []ItemResult  `json:"items"`
	Permits   []Permit      `json:"required_permits"`
	Warnings  []string      `json:"warnings"`
	Checklist []string      `json:"checklist"`
}

// Checker screens carts.
type Checker struct {
	rs *rules.Ruleset
}

// New returns a Checker backed by rs.
func New(rs *rules.Ruleset) *Checker { return &Checker{rs: rs} }

// Ruleset returns the ruleset in use.
func (c *Checker) Ruleset() *rules.Ruleset { return c.rs }

// Validate checks a request and returns a *ValidationError when invalid.
func Validate(req Request) error {
	var problems []string
	if len(req.Items) == 0 {
		problems = append(problems, "items must contain at least one item")
	}
	if len(req.Items) > MaxItems {
		problems = append(problems, fmt.Sprintf("items must contain at most %d items", MaxItems))
	}
	if len(req.Reference) > 100 {
		problems = append(problems, "reference must be at most 100 characters")
	}
	for i, it := range req.Items {
		prefix := fmt.Sprintf("items[%d]", i)
		desc := strings.TrimSpace(it.Description)
		hs := strings.TrimSpace(it.HSCode)
		if desc == "" && hs == "" && strings.TrimSpace(it.Category) == "" {
			problems = append(problems, prefix+": description, hs_code or category is required")
		}
		if len(desc) > MaxDescription {
			problems = append(problems, fmt.Sprintf("%s: description must be at most %d characters", prefix, MaxDescription))
		}
		if hs != "" {
			d := rules.Digits(hs)
			if strings.Trim(hs, "0123456789. -") != "" || len(d) < 2 || len(d) > 10 {
				problems = append(problems, prefix+": hs_code must contain 2 to 10 digits, optionally separated by dots or spaces")
			}
		}
		if it.Quantity != nil && (*it.Quantity <= 0 || *it.Quantity > MaxQuantity) {
			problems = append(problems, fmt.Sprintf("%s: quantity must be greater than 0 and at most %d", prefix, MaxQuantity))
		}
		if len(it.OriginCountry) > 60 {
			problems = append(problems, prefix+": origin_country must be at most 60 characters")
		}
	}
	if len(problems) > 0 {
		return &ValidationError{Problems: problems}
	}
	return nil
}

func addUnique(list []string, vals ...string) []string {
	for _, v := range vals {
		found := false
		for _, x := range list {
			if x == v {
				found = true
				break
			}
		}
		if !found && v != "" {
			list = append(list, v)
		}
	}
	return list
}

// Check validates and screens a cart.
func (c *Checker) Check(req Request) (*Result, error) {
	if err := Validate(req); err != nil {
		return nil, err
	}
	res := &Result{
		Reference: req.Reference,
		Ruleset: RulesetInfo{
			ID: c.rs.ID, Version: c.rs.Version, Status: c.rs.Status,
			Disclaimer: c.rs.Disclaimer, SourcesToVerify: c.rs.SourcesToVerify,
		},
		Outcome:  rules.OutcomeClear,
		Items:    make([]ItemResult, 0, len(req.Items)),
		Permits:  []Permit{},
		Warnings: []string{},
	}
	permitIdx := map[string]int{}
	checklist := []string{}
	agenciesAll := []string{}

	for i, it := range req.Items {
		ir := ItemResult{
			Index: i, Description: strings.TrimSpace(it.Description), HSCode: strings.TrimSpace(it.HSCode),
			Quantity: it.Quantity, OriginCountry: strings.TrimSpace(it.OriginCountry),
			Outcome: rules.OutcomeClear, MatchedRules: []MatchedRule{}, Warnings: []string{},
		}
		text := strings.TrimSpace(it.Description + " " + it.Category)
		matches := c.rs.Matches(it.HSCode, text)
		sort.SliceStable(matches, func(a, b int) bool {
			return matches[a].Rule.Outcome.Rank() > matches[b].Rule.Outcome.Rank()
		})
		hsDigits := rules.Digits(it.HSCode)
		for _, m := range matches {
			mr := MatchedRule{
				ID: m.Rule.ID, Title: m.Rule.Title, Outcome: m.Rule.Outcome, MatchedBy: []string{},
				Agencies: nonNil(m.Rule.Agencies), Permits: nonNil(m.Rule.Permits), Summary: m.Rule.Summary,
			}
			if m.ByHS != "" {
				mr.MatchedBy = append(mr.MatchedBy, "hs_code:"+m.ByHS)
			}
			if m.ByKey != "" {
				mr.MatchedBy = append(mr.MatchedBy, "keyword:"+m.ByKey)
			}
			ir.MatchedRules = append(ir.MatchedRules, mr)
			if m.Rule.Outcome.Rank() > ir.Outcome.Rank() {
				ir.Outcome = m.Rule.Outcome
			}
			if m.ByHS != "" && m.ByKey == "" && text != "" {
				ir.Warnings = addUnique(ir.Warnings, fmt.Sprintf("Matched %q by HS code only; confirm the description fits this rule.", m.Rule.Title))
			}
			if m.ByKey != "" && m.ByHS == "" && hsDigits != "" {
				ir.Warnings = addUnique(ir.Warnings, fmt.Sprintf("Matched %q by description only; the HS code %s is not listed for this rule.", m.Rule.Title, ir.HSCode))
			}
			for _, p := range m.Rule.Permits {
				idx, ok := permitIdx[p]
				if !ok {
					idx = len(res.Permits)
					permitIdx[p] = idx
					res.Permits = append(res.Permits, Permit{Permit: p, Agencies: []string{}, Items: []int{}, RuleIDs: []string{}})
				}
				pm := &res.Permits[idx]
				pm.Agencies = addUnique(pm.Agencies, m.Rule.Agencies...)
				if !containsInt(pm.Items, i) {
					pm.Items = append(pm.Items, i)
				}
				pm.RuleIDs = addUnique(pm.RuleIDs, m.Rule.ID)
			}
			agenciesAll = addUnique(agenciesAll, m.Rule.Agencies...)
			checklist = addUnique(checklist, m.Rule.Checklist...)
		}
		if len(matches) == 0 {
			if hsDigits == "" && text == "" {
				ir.Outcome = rules.OutcomeReview
			} else {
				ir.Outcome = rules.OutcomeReview
				ir.Warnings = addUnique(ir.Warnings, "No sample rule matched. This does not mean the item can be imported freely; check with the Customs and Excise Division.")
			}
		}
		if hsDigits == "" {
			ir.Warnings = addUnique(ir.Warnings, "No HS code supplied; matching used the description only.")
		} else if len(hsDigits) < 6 {
			ir.Warnings = addUnique(ir.Warnings, "HS code has fewer than 6 digits; matching may be broad.")
		}
		if ir.Outcome == rules.OutcomeProhibited {
			checklist = addUnique(checklist, fmt.Sprintf("Item %d: do not ship until the Customs and Excise Division confirms the position.", i))
		}
		res.Items = append(res.Items, ir)
		res.Summary.Items++
		switch ir.Outcome {
		case rules.OutcomeProhibited:
			res.Summary.Prohibited++
		case rules.OutcomeRestricted:
			res.Summary.Restricted++
		case rules.OutcomeReview:
			res.Summary.Review++
		default:
			res.Summary.Clear++
		}
		if ir.Outcome.Rank() > res.Outcome.Rank() {
			res.Outcome = ir.Outcome
		}
	}

	if res.Summary.Prohibited > 0 {
		res.Warnings = addUnique(res.Warnings, fmt.Sprintf("%d item(s) matched a rule treated as prohibited in the sample ruleset.", res.Summary.Prohibited))
	}
	if res.Summary.Review > 0 {
		res.Warnings = addUnique(res.Warnings, fmt.Sprintf("%d item(s) need manual review.", res.Summary.Review))
	}
	res.Warnings = addUnique(res.Warnings, "Results come from a sample ruleset and must be verified with official sources.")

	if res.Summary.Prohibited > 0 {
		checklist = addUnique([]string{"Remove or hold items flagged as prohibited until the Customs and Excise Division confirms the position."}, checklist...)
	}
	if len(res.Permits) > 0 {
		checklist = addUnique(checklist, "Apply for the listed permits before the goods are shipped.")
	}
	if len(agenciesAll) > 0 {
		checklist = addUnique(checklist, "Confirm current requirements with: "+strings.Join(agenciesAll, "; ")+".")
	}
	checklist = addUnique(checklist,
		"Confirm the HS classification of each item.",
		"Keep invoices, packing lists and any permits with the shipment documents.",
		"Verify this screening with the Trinidad and Tobago Customs and Excise Division and the Ministry of Trade and Industry.")
	res.Checklist = checklist
	return res, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
