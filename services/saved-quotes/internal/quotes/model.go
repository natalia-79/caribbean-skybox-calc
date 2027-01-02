// Package quotes implements private, versioned saved quotes backed by PostgreSQL.
package quotes

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxQuotes    = 100
	MaxRevisions = 50
	MaxBody      = 16 * 1024
)

type Inputs struct {
	ItemValueUsd  float64 `json:"itemValueUsd"`
	WeightLb      float64 `json:"weightLb"`
	Category      string  `json:"category"`
	CustomDutyPct float64 `json:"customDutyPct"`
	CustomOptPct  float64 `json:"customOptPct"`
	CustomVatPct  float64 `json:"customVatPct"`
	Destination   string  `json:"destination"`
	PreAlerted    bool    `json:"preAlerted"`
	FxRate        float64 `json:"fxRate"`
}

// Estimate is the calculator result displayed when the user saved the quote.
// It is a snapshot supplied by the client, not a newly calculated price.
type Estimate struct {
	CourierID   string  `json:"courier_id"`
	CourierName string  `json:"courier_name"`
	TotalTTD    float64 `json:"total_ttd"`
	Source      string  `json:"source"`
}

type Snapshot struct {
	Inputs      Inputs    `json:"inputs"`
	Estimate    *Estimate `json:"estimate"`
	Description string    `json:"description"`
}

type CreateRequest struct {
	Name     string    `json:"name"`
	Notes    string    `json:"notes"`
	Snapshot *Snapshot `json:"snapshot"`
}

type PatchRequest struct {
	Version  int       `json:"version"`
	Name     *string   `json:"name,omitempty"`
	Notes    *string   `json:"notes,omitempty"`
	Snapshot *Snapshot `json:"snapshot,omitempty"`
}

type Revision struct {
	Revision  int       `json:"revision"`
	Snapshot  Snapshot  `json:"snapshot"`
	CreatedAt time.Time `json:"created_at"`
}

type Quote struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Notes     string    `json:"notes"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Current   Revision  `json:"current"`
}

type Page struct {
	Quotes     []Quote `json:"quotes"`
	NextCursor *string `json:"next_cursor"`
	Total      int     `json:"total"`
}

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return e.Message }

func fail(status int, format string, args ...any) *APIError {
	return &APIError{Status: status, Message: fmt.Sprintf(format, args...)}
}

var (
	tokenPattern       = regexp.MustCompile(`^[0-9a-f]{64}$`)
	uuidPattern        = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
)

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// decodeStrict requires exactly one JSON object and rejects unknown fields and duplicate keys.
func decodeStrict(data []byte, dst any) error {
	if !utf8.Valid(data) {
		return fail(400, "request body must be valid UTF-8")
	}
	scan := json.NewDecoder(bytes.NewReader(data))
	scan.UseNumber()
	if err := scanValue(scan, 0); err != nil {
		return fail(400, "invalid JSON body: %v", err)
	}
	if _, err := scan.Token(); !errors.Is(err, io.EOF) {
		return fail(400, "request body must contain a single JSON object")
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return fail(400, "request body must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fail(400, "invalid JSON body: %v", err)
	}
	return nil
}

func scanValue(d *json.Decoder, depth int) error {
	if depth > 16 {
		return errors.New("nesting is too deep")
	}
	t, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return err
			}
			key, _ := k.(string)
			if seen[key] {
				return fmt.Errorf("duplicate field %q", key)
			}
			seen[key] = true
			if err := scanValue(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := scanValue(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return errors.New("unexpected delimiter")
	}
	_, err = d.Token()
	return err
}

type fieldRules struct {
	required []string
	optional []string
	nullable []string
}

var rules = map[string]fieldRules{
	"create":   {required: []string{"name", "snapshot"}, optional: []string{"notes"}},
	"patch":    {required: []string{"version"}, optional: []string{"name", "notes", "snapshot"}},
	"snapshot": {required: []string{"inputs"}, optional: []string{"description"}, nullable: []string{"estimate"}},
	"inputs":   {required: []string{"itemValueUsd", "weightLb", "category", "customDutyPct", "customOptPct", "customVatPct", "destination", "preAlerted", "fxRate"}},
	"estimate": {required: []string{"courier_id", "courier_name", "total_ttd", "source"}},
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func checkFields(data []byte, kind string) error {
	var generic any
	if err := json.Unmarshal(data, &generic); err != nil {
		return fail(400, "invalid JSON body")
	}
	return validateObject(generic, kind)
}

func validateObject(value any, kind string) error {
	obj, ok := value.(map[string]any)
	if !ok {
		return fail(400, "%s must be a JSON object", kind)
	}
	r := rules[kind]
	for _, key := range r.required {
		if _, exists := obj[key]; !exists {
			return fail(400, "%s.%s is required", kind, key)
		}
	}
	for key, v := range obj {
		nullable := contains(r.nullable, key)
		if !nullable && !contains(r.required, key) && !contains(r.optional, key) {
			return fail(400, "unknown field %q in %s", key, kind)
		}
		if v == nil {
			if nullable {
				continue
			}
			return fail(400, "%s.%s must not be null", kind, key)
		}
		if _, nested := map[string]bool{"snapshot": true, "inputs": true, "estimate": true}[key]; nested {
			if err := validateObject(v, key); err != nil {
				return err
			}
		}
	}
	return nil
}

func validText(s string, min, max int, multiline bool) bool {
	n := utf8.RuneCountInString(s)
	if !utf8.ValidString(s) || n < min || n > max {
		return false
	}
	for _, r := range s {
		if multiline && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func within(v, min, max float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= min && v <= max
}

func (s *Snapshot) validate() error {
	if s == nil {
		return fail(400, "snapshot is required")
	}
	i := &s.Inputs
	switch {
	case !within(i.ItemValueUsd, 0, 100_000_000) || i.ItemValueUsd == 0:
		return fail(400, "itemValueUsd must be greater than 0 and at most 100000000")
	case !within(i.WeightLb, 0, 100_000) || i.WeightLb == 0:
		return fail(400, "weightLb must be greater than 0 and at most 100000")
	case strings.TrimSpace(i.Category) == "" || !validText(i.Category, 1, 200, false):
		return fail(400, "category must contain 1 to 200 characters")
	case !within(i.CustomDutyPct, 0, 1000) || !within(i.CustomOptPct, 0, 1000) || !within(i.CustomVatPct, 0, 1000):
		return fail(400, "custom tax percentages must be between 0 and 1000")
	case i.Destination != "trinidad" && i.Destination != "tobago":
		return fail(400, "destination must be trinidad or tobago")
	case !within(i.FxRate, 0.0001, 100_000):
		return fail(400, "fxRate must be between 0.0001 and 100000")
	case !validText(s.Description, 0, 500, false):
		return fail(400, "description must be at most 500 characters without control characters")
	}
	if e := s.Estimate; e != nil {
		if strings.TrimSpace(e.CourierID) == "" || !validText(e.CourierID, 1, 100, false) ||
			strings.TrimSpace(e.CourierName) == "" || !validText(e.CourierName, 1, 200, false) ||
			!within(e.TotalTTD, 0, 1e15) ||
			(e.Source != "gateway" && e.Source != "rate-engine" && e.Source != "browser") {
			return fail(400, "estimate is invalid")
		}
	}
	return nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !validText(name, 1, 100, false) {
		return "", fail(400, "name must contain 1 to 100 characters without control characters")
	}
	return name, nil
}

func validateNotes(notes string) error {
	if !validText(notes, 0, 1000, true) {
		return fail(400, "notes must be at most 1000 characters")
	}
	return nil
}
