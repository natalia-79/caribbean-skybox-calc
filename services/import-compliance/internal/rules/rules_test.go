package rules

import (
	"strings"
	"testing"
)

func TestLoadEmbedded(t *testing.T) {
	rs, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if rs.Status != "sample" {
		t.Errorf("status = %q, want sample", rs.Status)
	}
	if !strings.Contains(rs.Disclaimer, "not an official list") {
		t.Errorf("disclaimer should state the ruleset is not official: %q", rs.Disclaimer)
	}
	if len(rs.Rules) < 15 {
		t.Errorf("expected a meaningful ruleset, got %d rules", len(rs.Rules))
	}
	for _, r := range rs.Rules {
		if len(r.Agencies) == 0 {
			t.Errorf("rule %s has no agencies", r.ID)
		}
		if r.Outcome == OutcomeRestricted && len(r.Permits) == 0 {
			t.Errorf("restricted rule %s lists no permits", r.ID)
		}
	}
}

func TestParseRejectsInvalidRulesets(t *testing.T) {
	valid := `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"restricted","keywords":["k"]}]}`
	if _, err := Parse([]byte(valid)); err != nil {
		t.Fatalf("valid ruleset rejected: %v", err)
	}
	cases := map[string]string{
		"not json":          `{`,
		"unknown field":     `{"id":"x","version":"1","status":"sample","disclaimer":"d","official":true,"rules":[]}`,
		"missing id":        `{"version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"restricted","keywords":["k"]}]}`,
		"official status":   `{"id":"x","version":"1","status":"official","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"restricted","keywords":["k"]}]}`,
		"no disclaimer":     `{"id":"x","version":"1","status":"sample","disclaimer":" ","rules":[{"id":"a","title":"A","outcome":"restricted","keywords":["k"]}]}`,
		"no rules":          `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[]}`,
		"duplicate id":      `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"restricted","keywords":["k"]},{"id":"a","title":"B","outcome":"review","keywords":["k"]}]}`,
		"bad outcome":       `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"clear","keywords":["k"]}]}`,
		"no matchers":       `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"review"}]}`,
		"short hs prefix":   `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"review","hs_prefixes":["1"]}]}`,
		"odd hs prefix":     `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"review","hs_prefixes":["123"]}]}`,
		"empty keyword":     `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","title":"A","outcome":"review","keywords":[" "]}]}`,
		"rule missing name": `{"id":"x","version":"1","status":"sample","disclaimer":"d","rules":[{"id":"a","outcome":"review","keywords":["k"]}]}`,
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(doc)); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

func TestDigits(t *testing.T) {
	cases := map[string]string{"8517.62.00": "85176200", " 9302 ": "9302", "HS 1209": "1209", "": "", "abc": ""}
	for in, want := range cases {
		if got := Digits(in); got != want {
			t.Errorf("Digits(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOutcomeRank(t *testing.T) {
	if !(OutcomeProhibited.Rank() > OutcomeRestricted.Rank() && OutcomeRestricted.Rank() > OutcomeReview.Rank() && OutcomeReview.Rank() > OutcomeClear.Rank()) {
		t.Fatal("outcome ranks are not ordered by severity")
	}
}

func ids(ms []Match) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Rule.ID)
	}
	return out
}

func TestMatches(t *testing.T) {
	rs, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, hs, desc string
		want           []string
		wantNone       bool
	}{
		{name: "hs only", hs: "9302.00", want: []string{"firearms"}},
		{name: "keyword only", desc: "Air rifle with scope", want: []string{"firearms"}},
		{name: "plural keyword", desc: "box of fireworks", want: []string{"explosives"}},
		{name: "case insensitive", desc: "WIFI ROUTER", want: []string{"radio-equipment"}},
		{name: "hyphenated keyword", desc: "walkie-talkie set", want: []string{"radio-equipment"}},
		{name: "word boundary", desc: "eggplant dip mix", wantNone: true},
		{name: "substring not matched", desc: "beginner sewing kit", wantNone: true},
		{name: "ordinary goods", desc: "cotton t-shirt", hs: "6109.10", wantNone: true},
		{name: "hs and keyword different rules", hs: "8517.62", desc: "used clothing bundle", want: []string{"radio-equipment", "used-goods"}},
		{name: "chapter prefix", hs: "0106.19", want: []string{"live-animals"}},
		{name: "empty", wantNone: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ids(rs.Matches(tc.hs, tc.desc))
			if tc.wantNone {
				if len(got) != 0 {
					t.Fatalf("expected no matches, got %v", got)
				}
				return
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("matches = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMatchRecordsHow(t *testing.T) {
	rs, _ := Load()
	ms := rs.Matches("8517.62", "wireless router")
	if len(ms) != 1 || ms[0].ByHS != "8517" || ms[0].ByKey != "wireless router" && ms[0].ByKey != "router" {
		t.Fatalf("unexpected match detail: %+v", ms)
	}
}

func TestFind(t *testing.T) {
	rs, _ := Load()
	if r := rs.Find("tobacco"); r == nil || r.Outcome != OutcomeRestricted {
		t.Fatalf("Find(tobacco) = %+v", r)
	}
	if rs.Find("nope") != nil {
		t.Fatal("Find(nope) should be nil")
	}
}
