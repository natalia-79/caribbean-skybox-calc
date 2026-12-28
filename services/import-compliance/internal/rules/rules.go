// Package rules loads and validates the sample Trinidad and Tobago import
// compliance ruleset used by the import-compliance service.
package rules

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

//go:embed data/tt-import-rules.json
var embedded []byte

// Outcome is the screening result for an item or a cart.
type Outcome string

const (
	// OutcomeClear means no sample rule matched and nothing needs review.
	OutcomeClear Outcome = "clear"
	// OutcomeReview means the item could not be screened or needs a manual check.
	OutcomeReview Outcome = "review"
	// OutcomeRestricted means a matched rule requires a permit or licence.
	OutcomeRestricted Outcome = "restricted"
	// OutcomeProhibited means a matched rule treats the item as prohibited.
	OutcomeProhibited Outcome = "prohibited"
)

// Rank orders outcomes by severity.
func (o Outcome) Rank() int {
	switch o {
	case OutcomeProhibited:
		return 3
	case OutcomeRestricted:
		return 2
	case OutcomeReview:
		return 1
	default:
		return 0
	}
}

func (o Outcome) valid() bool {
	switch o {
	case OutcomeReview, OutcomeRestricted, OutcomeProhibited:
		return true
	}
	return false
}

// Rule is one sample screening rule.
type Rule struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Outcome    Outcome  `json:"outcome"`
	HSPrefixes []string `json:"hs_prefixes"`
	Keywords   []string `json:"keywords"`
	Agencies   []string `json:"agencies"`
	Permits    []string `json:"permits"`
	Summary    string   `json:"summary"`
	Checklist  []string `json:"checklist"`

	hsDigits []string
	patterns []*regexp.Regexp
}

// Ruleset is a versioned collection of sample rules.
type Ruleset struct {
	ID              string   `json:"id"`
	Version         string   `json:"version"`
	Status          string   `json:"status"`
	Disclaimer      string   `json:"disclaimer"`
	SourcesToVerify []string `json:"sources_to_verify"`
	Rules           []*Rule  `json:"rules"`
}

// Digits strips everything except ASCII digits from an HS code.
func Digits(hs string) string {
	var b strings.Builder
	for _, r := range hs {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Load parses and validates the embedded sample ruleset.
func Load() (*Ruleset, error) { return Parse(embedded) }

// Parse decodes and validates a ruleset document.
func Parse(data []byte) (*Ruleset, error) {
	var rs Ruleset
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rs); err != nil {
		return nil, fmt.Errorf("decode ruleset: %w", err)
	}
	if err := rs.validate(); err != nil {
		return nil, err
	}
	return &rs, nil
}

func (rs *Ruleset) validate() error {
	if rs.ID == "" || rs.Version == "" {
		return fmt.Errorf("ruleset id and version are required")
	}
	if rs.Status != "sample" {
		return fmt.Errorf("ruleset status must be \"sample\", got %q", rs.Status)
	}
	if strings.TrimSpace(rs.Disclaimer) == "" {
		return fmt.Errorf("ruleset disclaimer is required")
	}
	if len(rs.Rules) == 0 {
		return fmt.Errorf("ruleset has no rules")
	}
	seen := map[string]bool{}
	for i, r := range rs.Rules {
		if r.ID == "" || r.Title == "" {
			return fmt.Errorf("rule %d: id and title are required", i)
		}
		if seen[r.ID] {
			return fmt.Errorf("rule %q: duplicate id", r.ID)
		}
		seen[r.ID] = true
		if !r.Outcome.valid() {
			return fmt.Errorf("rule %q: invalid outcome %q", r.ID, r.Outcome)
		}
		if len(r.HSPrefixes) == 0 && len(r.Keywords) == 0 {
			return fmt.Errorf("rule %q: needs at least one hs prefix or keyword", r.ID)
		}
		for _, p := range r.HSPrefixes {
			d := Digits(p)
			if len(d) < 2 || len(d) > 10 || len(d)%2 != 0 {
				return fmt.Errorf("rule %q: invalid hs prefix %q", r.ID, p)
			}
			r.hsDigits = append(r.hsDigits, d)
		}
		for _, k := range r.Keywords {
			k = strings.ToLower(strings.TrimSpace(k))
			if k == "" {
				return fmt.Errorf("rule %q: empty keyword", r.ID)
			}
			re, err := regexp.Compile(`(?i)(^|[^a-z0-9])` + regexp.QuoteMeta(k) + `(s|es)?([^a-z0-9]|$)`)
			if err != nil {
				return fmt.Errorf("rule %q: keyword %q: %w", r.ID, k, err)
			}
			r.patterns = append(r.patterns, re)
		}
	}
	return nil
}

// Match describes how a rule matched an item.
type Match struct {
	Rule  *Rule
	ByHS  string // matched HS prefix, if any
	ByKey string // matched keyword, if any
}

// Matches returns every rule that matches the HS code or description.
func (rs *Ruleset) Matches(hsCode, description string) []Match {
	hs := Digits(hsCode)
	desc := strings.ToLower(description)
	var out []Match
	for _, r := range rs.Rules {
		m := Match{Rule: r}
		if hs != "" {
			for _, p := range r.hsDigits {
				if strings.HasPrefix(hs, p) {
					m.ByHS = p
					break
				}
			}
		}
		if desc != "" {
			for i, re := range r.patterns {
				if re.MatchString(desc) {
					m.ByKey = strings.ToLower(strings.TrimSpace(r.Keywords[i]))
					break
				}
			}
		}
		if m.ByHS != "" || m.ByKey != "" {
			out = append(out, m)
		}
	}
	return out
}

// Find returns the rule with the given id.
func (rs *Ruleset) Find(id string) *Rule {
	for _, r := range rs.Rules {
		if r.ID == id {
			return r
		}
	}
	return nil
}
