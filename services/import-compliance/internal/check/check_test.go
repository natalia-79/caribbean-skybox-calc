package check

import (
	"errors"
	"strings"
	"testing"

	"github.com/natalia-79/caribbean-skybox-calc/services/import-compliance/internal/rules"
)

func newChecker(t *testing.T) *Checker {
	t.Helper()
	rs, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	return New(rs)
}

func qty(v float64) *float64 { return &v }

func TestCheckOutcomes(t *testing.T) {
	c := newChecker(t)
	cases := []struct {
		name    string
		item    Item
		outcome rules.Outcome
		rule    string
	}{
		{"router by hs and keyword", Item{Description: "wifi router", HSCode: "8517.62"}, rules.OutcomeRestricted, "radio-equipment"},
		{"firearms by hs", Item{HSCode: "930200"}, rules.OutcomeRestricted, "firearms"},
		{"fireworks plural", Item{Description: "Fireworks assortment"}, rules.OutcomeRestricted, "explosives"},
		{"counterfeit", Item{Description: "counterfeit designer bag"}, rules.OutcomeProhibited, "counterfeit-goods"},
		{"narcotics", Item{Description: "cannabis seeds"}, rules.OutcomeProhibited, "narcotics"},
		{"seeds", Item{Description: "tomato seeds", HSCode: "1209.91"}, rules.OutcomeRestricted, "plants"},
		{"puppy", Item{Description: "puppy"}, rules.OutcomeRestricted, "live-animals"},
		{"rum", Item{Description: "bottle of rum", HSCode: "2208.40"}, rules.OutcomeRestricted, "alcohol"},
		{"vapes", Item{Description: "disposable vapes"}, rules.OutcomeRestricted, "tobacco"},
		{"used tyres", Item{Description: "used tyres"}, rules.OutcomeRestricted, "used-tyres"},
		{"used clothing review", Item{Description: "used clothing bale", HSCode: "6309.00"}, rules.OutcomeReview, "used-goods"},
		{"unmatched is review", Item{Description: "cotton t-shirt", HSCode: "6109.10"}, rules.OutcomeReview, ""},
		{"category used for matching", Item{Category: "pesticides"}, rules.OutcomeRestricted, "pesticides"},
		{"switchblade", Item{Description: "switchblade"}, rules.OutcomeProhibited, "offensive-weapons"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := c.Check(Request{Items: []Item{tc.item}})
			if err != nil {
				t.Fatal(err)
			}
			got := res.Items[0]
			if got.Outcome != tc.outcome || res.Outcome != tc.outcome {
				t.Fatalf("outcome = %s/%s, want %s (matches %+v)", got.Outcome, res.Outcome, tc.outcome, got.MatchedRules)
			}
			if tc.rule != "" {
				found := false
				for _, m := range got.MatchedRules {
					if m.ID == tc.rule {
						found = true
					}
				}
				if !found {
					t.Fatalf("expected rule %s in %+v", tc.rule, got.MatchedRules)
				}
			} else if len(got.MatchedRules) != 0 {
				t.Fatalf("expected no matches, got %+v", got.MatchedRules)
			}
		})
	}
}

func TestCheckCartAggregation(t *testing.T) {
	c := newChecker(t)
	res, err := c.Check(Request{Reference: "SBX-1", Items: []Item{
		{Description: "wifi router", HSCode: "8517.62", Quantity: qty(2)},
		{Description: "cotton t-shirt"},
		{Description: "fireworks"},
		{Description: "tomato seeds", HSCode: "1209.91"},
		{Description: "counterfeit watch"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != rules.OutcomeProhibited {
		t.Errorf("overall = %s, want prohibited", res.Outcome)
	}
	want := Summary{Items: 5, Review: 1, Restricted: 3, Prohibited: 1}
	if res.Summary != want {
		t.Errorf("summary = %+v, want %+v", res.Summary, want)
	}
	if res.Reference != "SBX-1" {
		t.Errorf("reference = %q", res.Reference)
	}
	if res.Ruleset.Status != "sample" || res.Ruleset.Disclaimer == "" {
		t.Errorf("ruleset info incomplete: %+v", res.Ruleset)
	}
	permits := map[string]Permit{}
	for _, p := range res.Permits {
		permits[p.Permit] = p
	}
	plant, ok := permits["Plant import permit (sample reference)"]
	if !ok || len(plant.Items) != 1 || plant.Items[0] != 3 {
		t.Errorf("plant permit = %+v", plant)
	}
	if len(res.Permits) != 4 {
		t.Errorf("expected 4 distinct permits, got %d: %+v", len(res.Permits), res.Permits)
	}
	joined := strings.Join(res.Checklist, "\n")
	for _, want := range []string{"prohibited", "Apply for the listed permits", "Verify this screening"} {
		if !strings.Contains(joined, want) {
			t.Errorf("checklist missing %q: %v", want, res.Checklist)
		}
	}
	if !strings.Contains(strings.Join(res.Warnings, " "), "sample ruleset") {
		t.Errorf("warnings should mention the sample ruleset: %v", res.Warnings)
	}
}

func TestCheckDeduplicatesPermits(t *testing.T) {
	c := newChecker(t)
	res, err := c.Check(Request{Items: []Item{{Description: "tomato seeds"}, {Description: "flower bulbs"}}})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, p := range res.Permits {
		if p.Permit == "Plant import permit (sample reference)" {
			count++
			if len(p.Items) != 2 {
				t.Errorf("plant permit items = %v, want [0 1]", p.Items)
			}
		}
	}
	if count != 1 {
		t.Errorf("plant permit listed %d times", count)
	}
}

func TestCheckMismatchWarnings(t *testing.T) {
	c := newChecker(t)
	res, err := c.Check(Request{Items: []Item{
		{Description: "phone case", HSCode: "9302.00"},
		{Description: "air rifle", HSCode: "9503.00"},
		{HSCode: "9302"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	w0 := strings.Join(res.Items[0].Warnings, " ")
	if !strings.Contains(w0, "by HS code only") {
		t.Errorf("item 0 warnings = %q", w0)
	}
	w1 := strings.Join(res.Items[1].Warnings, " ")
	if !strings.Contains(w1, "by description only") {
		t.Errorf("item 1 warnings = %q", w1)
	}
	w2 := strings.Join(res.Items[2].Warnings, " ")
	if !strings.Contains(w2, "fewer than 6 digits") {
		t.Errorf("item 2 warnings = %q", w2)
	}
	if res.Items[2].Outcome != rules.OutcomeRestricted {
		t.Errorf("short HS 9302 should match firearms, got %s", res.Items[2].Outcome)
	}
}

func TestCheckMostSevereRuleWins(t *testing.T) {
	c := newChecker(t)
	res, err := c.Check(Request{Items: []Item{{Description: "counterfeit cigarettes", HSCode: "2402.20"}}})
	if err != nil {
		t.Fatal(err)
	}
	it := res.Items[0]
	if it.Outcome != rules.OutcomeProhibited {
		t.Fatalf("outcome = %s, want prohibited", it.Outcome)
	}
	if len(it.MatchedRules) < 2 || it.MatchedRules[0].Outcome != rules.OutcomeProhibited {
		t.Fatalf("matches should be sorted by severity: %+v", it.MatchedRules)
	}
}

func TestValidate(t *testing.T) {
	many := make([]Item, MaxItems+1)
	for i := range many {
		many[i] = Item{Description: "shirt"}
	}
	cases := []struct {
		name string
		req  Request
		want string
	}{
		{"no items", Request{}, "at least one item"},
		{"too many", Request{Items: many}, "at most 100"},
		{"empty item", Request{Items: []Item{{}}}, "description, hs_code or category is required"},
		{"bad hs letters", Request{Items: []Item{{HSCode: "85AB"}}}, "hs_code must contain"},
		{"short hs", Request{Items: []Item{{HSCode: "8"}}}, "hs_code must contain"},
		{"long hs", Request{Items: []Item{{HSCode: "12345678901"}}}, "hs_code must contain"},
		{"zero quantity", Request{Items: []Item{{Description: "x", Quantity: qty(0)}}}, "quantity"},
		{"negative quantity", Request{Items: []Item{{Description: "x", Quantity: qty(-3)}}}, "quantity"},
		{"huge quantity", Request{Items: []Item{{Description: "x", Quantity: qty(MaxQuantity + 1)}}}, "quantity"},
		{"long description", Request{Items: []Item{{Description: strings.Repeat("a", MaxDescription+1)}}}, "description must be"},
		{"long reference", Request{Reference: strings.Repeat("r", 101), Items: []Item{{Description: "x"}}}, "reference"},
		{"long origin", Request{Items: []Item{{Description: "x", OriginCountry: strings.Repeat("o", 61)}}}, "origin_country"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.req)
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected validation error, got %v", err)
			}
			if !strings.Contains(ve.Error(), tc.want) {
				t.Fatalf("error %q does not mention %q", ve.Error(), tc.want)
			}
		})
	}
	for _, hs := range []string{"85", "8517.62", "8517 62 00", "8517-62", "8517620010"} {
		if err := Validate(Request{Items: []Item{{HSCode: hs}}}); err != nil {
			t.Errorf("hs %q rejected: %v", hs, err)
		}
	}
}

func TestCheckReturnsValidationError(t *testing.T) {
	c := newChecker(t)
	if _, err := c.Check(Request{}); err == nil {
		t.Fatal("expected error for empty cart")
	}
	if c.Ruleset() == nil {
		t.Fatal("Ruleset() nil")
	}
}
