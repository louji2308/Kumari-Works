package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zone rules for the runtime image, which may not ship zoneinfo

	"github.com/shopspring/decimal"
)

// Input profiles are the administrator's Source Configuration and Field Mapping stage. They translate a
// provider's column names, units, value labels and timestamps into the canonical kw.csv.v1 register.
// Canonical validation still runs afterwards, unchanged and strict. A profile never invents a value:
// a missing mapped column stays empty, so the register reports it as missing information.

const mappingSQL = `select jsonb_strip_nulls(jsonb_build_object('id',id,'code',mapping_key,'profileVersion',profile_version,'version',version,'state',state,'spec',spec,'authorId',author,'reviewerId',reviewer,'createdAt',created_at)) from import_mappings `

// mappingSpec is strict: unknown keys are refused when a profile is saved.
type mappingSpec struct {
	Columns map[string]string            `json:"columns,omitempty"` // canonical field -> provider column header
	Ignore  []string                     `json:"ignore,omitempty"`  // provider headers deliberately not imported
	Scale   map[string]string            `json:"scale,omitempty"`   // amount field -> "percent" or "rupees"
	Values  map[string]map[string]string `json:"values,omitempty"`  // field -> provider label -> canonical label
	AsOf    *asOfSpec                    `json:"asOf,omitempty"`    // timestamp layout of the provider
}

type asOfSpec struct {
	Format   string `json:"format"`             // rfc3339, unix, or one of asOfLayouts
	Timezone string `json:"timezone,omitempty"` // IANA zone for local formats, e.g. Asia/Kolkata
}

// importProfile is the reviewed profile a batch was read with. A nil profile is the standard kw.csv.v1 mapping.
type importProfile struct {
	ID   string
	Spec *mappingSpec
}

var asOfLayouts = map[string]string{
	"dd/mm/yyyy hh:mm":    "02/01/2006 15:04",
	"dd-mm-yyyy hh:mm":    "02-01-2006 15:04",
	"yyyy-mm-dd hh:mm":    "2006-01-02 15:04",
	"dd/mm/yyyy hh:mm:ss": "02/01/2006 15:04:05",
	"yyyy-mm-dd hh:mm:ss": "2006-01-02 15:04:05",
}

// Only these canonical fields can be scaled, and each has one unit.
var scaleUnits = map[string]string{"progressBps": "percent", "triggerBps": "percent", "estimatePaise": "rupees", "ratePaise": "rupees"}

// Labels that a profile may translate. Quantities, codes and names are never translated.
var valueFields = map[string]bool{"basis": true, "qc": true, "checked": true, "scopeApproved": true, "registerComplete": true, "unit": true, "scheme": true, "block": true}

const maxProfileBytes = 64 << 10

// headerKey matches the canonical alias rule: case, spaces and underscores are not significant.
func headerKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(name), "_", ""), " ", ""))
}

func parseMappingSpec(raw []byte) (*mappingSpec, error) {
	if len(raw) > maxProfileBytes {
		return nil, errors.New("Input profile is too large")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var s mappingSpec
	if err := dec.Decode(&s); err != nil {
		return nil, errors.New("Use the input profile fields: columns, ignore, scale, values, asOf")
	}
	if dec.More() {
		return nil, errors.New("Unexpected data after the input profile")
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

func validHeader(name string) bool {
	return name != "" && len(name) <= 100 && !strings.ContainsAny(name, "\x00\r\n")
}

func (s *mappingSpec) validate() error {
	used := map[string]string{}
	claim := func(header, field string) error {
		key := headerKey(header)
		if prior, ok := used[key]; ok {
			return fmt.Errorf("Provider column %q is used for both %s and %s", header, prior, field)
		}
		used[key] = field
		return nil
	}
	for field, header := range s.Columns {
		if !has(canonicalFields(), field) {
			return fmt.Errorf("Unknown register field %q", field)
		}
		if !validHeader(header) {
			return fmt.Errorf("Column name for %s must be 1 to 100 characters", field)
		}
		if err := claim(header, field); err != nil {
			return err
		}
	}
	for _, header := range s.Ignore {
		if !validHeader(header) {
			return errors.New("Ignored column names must be 1 to 100 characters")
		}
		if err := claim(header, "ignore"); err != nil {
			return err
		}
	}
	for field, kind := range s.Scale {
		want, ok := scaleUnits[field]
		if !ok || kind != want {
			return fmt.Errorf("Scale %s as %s only, for the register fields progressBps, triggerBps, estimatePaise and ratePaise", field, want)
		}
	}
	for field, labels := range s.Values {
		if !valueFields[field] {
			return fmt.Errorf("Labels cannot be translated for %s", field)
		}
		for from, to := range labels {
			if strings.TrimSpace(from) == "" || len(from) > 100 || len(to) > 250 {
				return errors.New("Label translations must be 1 to 100 characters for the provider label and at most 250 for the register value")
			}
		}
	}
	if s.AsOf != nil {
		if s.AsOf.Format == "" {
			s.AsOf.Format = "rfc3339"
		}
		switch {
		case s.AsOf.Format == "rfc3339" || s.AsOf.Format == "unix":
		case asOfLayouts[s.AsOf.Format] != "":
			if _, err := time.LoadLocation(s.AsOf.Timezone); err != nil || s.AsOf.Timezone == "" {
				return errors.New("Use a valid IANA timezone, for example Asia/Kolkata, with this timestamp format")
			}
		default:
			return errors.New("Unsupported timestamp format")
		}
	}
	return nil
}

func canonicalFields() []string { return strings.Split(cols, ",") }

// convertAmount applies an explicit provider unit. Rupee symbols and grouping are removed only when the
// profile says the column is rupees, and at most two decimals are accepted, as in the standard mapping.
func convertAmount(value, unit string) string {
	v := strings.TrimSpace(value)
	if unit == "percent" {
		v = strings.TrimSpace(strings.TrimSuffix(v, "%"))
	} else {
		v = strings.NewReplacer("₹", "", "Rs.", "", "RS.", "", "Rs", "", "INR", "", ",", "", " ", "").Replace(v)
	}
	amount, err := decimal.NewFromString(v)
	input(err == nil && !amount.IsNegative(), "Use a non-negative number for "+unit+" values")
	scaled := amount.Mul(decimal.NewFromInt(100))
	input(scaled.Equal(scaled.Truncate(0)), "Use at most two decimal places for percentages or rupees")
	return scaled.String()
}

// convertAsOf rewrites a provider timestamp as RFC 3339 with an offset. The canonical rules then apply.
func (a *asOfSpec) convertAsOf(value string) string {
	switch a.Format {
	case "rfc3339":
		return value
	case "unix":
		seconds, err := strconv.ParseInt(value, 10, 64)
		input(err == nil, "Invalid asOf")
		return time.Unix(seconds, 0).UTC().Format(time.RFC3339)
	}
	zone, err := time.LoadLocation(a.Timezone)
	input(err == nil, "Invalid asOf timezone")
	at, err := time.ParseInLocation(asOfLayouts[a.Format], value, zone)
	input(err == nil, "Invalid asOf")
	return at.Format(time.RFC3339)
}

// apply maps one provider record onto canonical field names. A nil profile is the identity mapping.
func (s *mappingSpec) apply(row fields) fields {
	if s == nil {
		return row
	}
	index := map[string]string{}
	for key := range row {
		index[headerKey(key)] = key
	}
	out := fields{}
	taken := map[string]bool{}
	for field, header := range s.Columns {
		value := ""
		if key, ok := index[headerKey(header)]; ok {
			value = row[key]
			taken[key] = true
		}
		out[field] = value
	}
	ignored := map[string]bool{}
	for _, header := range s.Ignore {
		ignored[headerKey(header)] = true
	}
	for key, value := range row {
		// Unmapped headers keep the canonical rules, so a name clash with a mapped field is still refused.
		if !taken[key] && !ignored[headerKey(key)] {
			out[key] = value
		}
	}
	for field, unit := range s.Scale {
		if out[field] != "" {
			out[field] = convertAmount(out[field], unit)
		}
	}
	for field, labels := range s.Values {
		if value := strings.TrimSpace(out[field]); value != "" {
			for from, to := range labels {
				if strings.EqualFold(strings.TrimSpace(from), value) {
					out[field] = to
					break
				}
			}
		}
	}
	if s.AsOf != nil && out["asOf"] != "" && out["asOf"] != "TEST_NOW" {
		out["asOf"] = s.AsOf.convertAsOf(out["asOf"])
	}
	return out
}

// publishedProfile resolves a published profile for a new upload.
func (q *req) publishedProfile(id string) *importProfile {
	m := q.one("select jsonb_build_object('state',state,'spec',spec) from import_mappings where id=$1", id)
	require(get(m, "state") == "published", "Use a published input profile")
	return q.profileOf(id, m["spec"])
}

// profileOf reconstructs the stored profile. Stored profiles were validated when they were saved.
func (q *req) profileOf(id string, stored any) *importProfile {
	spec, err := parseMappingSpec(bytesOf(stored))
	check(err)
	return &importProfile{ID: id, Spec: spec}
}

// batchProfile returns the profile recorded on a staged batch, including profiles that were later retired.
func (q *req) batchProfile(id string) *importProfile {
	if id == "" {
		return nil
	}
	m := q.one("select jsonb_build_object('spec',spec) from import_mappings where id=$1", id)
	return q.profileOf(id, m["spec"])
}

// mapping returns the profile's spec, or nil for the standard kw.csv.v1 columns.
func (p *importProfile) mapping() *mappingSpec {
	if p == nil {
		return nil
	}
	return p.Spec
}

func (q *req) profileID(p *importProfile) string {
	if p == nil {
		return ""
	}
	return p.ID
}

func (q *req) mappingCommand() any {
	switch q.path {
	case "/mappings":
		key := get(q.body, "code")
		input(key != "", "Give the profile a code")
		raw, err := json.Marshal(q.body["spec"])
		check(err)
		spec, err := parseMappingSpec(raw)
		if err != nil {
			input(false, err.Error())
		}
		stored, err := json.Marshal(spec)
		check(err)
		id := q.str(`insert into import_mappings(mapping_key,profile_version,state,spec,author)
			values($1,(select coalesce(max(profile_version),0)+1 from import_mappings where mapping_key=$1),'draft',$2,$3) returning id::text`, key, stored, q.user)
		return q.one(mappingSQL+"where id=$1", id)
	case "/mappings/{mappingId}/review":
		m := q.one(mappingSQL+"where id=$1", q.id)
		q.lock(m)
		require(m["state"] == "draft", "Only drafts can be reviewed")
		require(get(m, "authorId") != q.user, "Independent reviewer required")
		state := map[string]string{"publish": "published", "reject": "rejected"}[get(q.body, "decision")]
		input(state != "", "Use publish or reject")
		if state == "published" {
			// Earlier published versions stay pinned on the batches that used them.
			q.exec("update import_mappings set state='retired',version=version+1 where mapping_key=$1 and state='published'", get(m, "code"))
		}
		q.exec("update import_mappings set state=$2,reviewer=$3,version=version+1 where id=$1", q.id, state, q.user)
		q.audit("", "", q.id, "ProfileReview", M{"decision": get(q.body, "decision")})
		return q.one(mappingSQL+"where id=$1", q.id)
	}
	panic("unknown mapping operation")
}
