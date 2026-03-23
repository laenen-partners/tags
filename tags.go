// Package tags provides consistent tag handling across services.
//
// Tags are key:value strings stored as Postgres TEXT[] arrays.
// Keys starting with "_" are internal (never exposed to API consumers).
// All tags must contain a colon separator.
package tags

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

const (
	Separator      = ":"
	InternalPrefix = "_"
)

// Well-known prefixes used across services.
const (
	PrefixTenant         = "tenant"
	PrefixWorkspace      = "workspace"
	PrefixPrincipal      = "principal"
	PrefixEntity         = "entity"
	PrefixTeam           = "team"
	PrefixStatus         = "status"
	PrefixDisabledReason = "disabled-reason"
	PrefixVisibility     = "visibility"
)

// Well-known status values.
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
)

// Well-known visibility values.
const (
	VisibilityPublic       = "public"       // all workspace members
	VisibilityRestricted   = "restricted"   // team-gated
	VisibilityPrivate      = "private"      // owner/creator only
	VisibilityConfidential = "confidential" // admins only
)

// Set is an ordered collection of unique key:value tags.
// Internally backed by a map for O(1) lookups, serializes to []string for Postgres.
type Set struct {
	m map[string]string // key → value
}

// New creates a Set from raw "key:value" strings.
// Returns an error if any tag is invalid.
func New(raw ...string) (Set, error) {
	s := Set{m: make(map[string]string, len(raw))}
	for _, r := range raw {
		k, v, err := parse(r)
		if err != nil {
			return Set{}, err
		}
		s.m[k] = v
	}
	return s, nil
}

// MustNew is like New but panics on invalid tags. Use in tests and constants only.
func MustNew(raw ...string) Set {
	s, err := New(raw...)
	if err != nil {
		panic(err)
	}
	return s
}

// FromMap creates a Set from a key→value map.
func FromMap(m map[string]string) Set {
	cp := make(map[string]string, len(m))
	maps.Copy(cp, m)
	return Set{m: cp}
}

// FromStrings parses a Postgres TEXT[] result into a Set.
// Invalid tags are silently skipped to avoid read-path failures.
func FromStrings(raw []string) Set {
	s := Set{m: make(map[string]string, len(raw))}
	for _, r := range raw {
		k, v, err := parse(r)
		if err != nil {
			continue
		}
		s.m[k] = v
	}
	return s
}

// Strings returns sorted "key:value" strings ready for Postgres TEXT[].
func (s Set) Strings() []string {
	if len(s.m) == 0 {
		return nil
	}
	out := make([]string, 0, len(s.m))
	for k, v := range s.m {
		out = append(out, k+Separator+v)
	}
	slices.Sort(out)
	return out
}

// Map returns a copy of the underlying key→value map.
func (s Set) Map() map[string]string {
	cp := make(map[string]string, len(s.m))
	maps.Copy(cp, s.m)
	return cp
}

// Len returns the number of tags in the set.
func (s Set) Len() int {
	return len(s.m)
}

// --- Lookup ---

// Has reports whether the set contains the given key.
func (s Set) Has(key string) bool {
	_, ok := s.m[key]
	return ok
}

// Get returns the value for key and whether it was found.
func (s Set) Get(key string) (string, bool) {
	v, ok := s.m[key]
	return v, ok
}

// --- Classification ---

// IsInternal reports whether the key is internal (starts with "_").
func IsInternal(key string) bool {
	return strings.HasPrefix(key, InternalPrefix)
}

// Public returns a new Set with only public (non-internal) tags.
func (s Set) Public() Set {
	out := make(map[string]string, len(s.m))
	for k, v := range s.m {
		if !IsInternal(k) {
			out[k] = v
		}
	}
	return Set{m: out}
}

// Internal returns a new Set with only internal tags.
func (s Set) Internal() Set {
	out := make(map[string]string)
	for k, v := range s.m {
		if IsInternal(k) {
			out[k] = v
		}
	}
	return Set{m: out}
}

// --- Filtering ---

// WithPrefix returns a new Set containing only tags whose key starts with prefix.
func (s Set) WithPrefix(prefix string) Set {
	out := make(map[string]string)
	for k, v := range s.m {
		if strings.HasPrefix(k, prefix) {
			out[k] = v
		}
	}
	return Set{m: out}
}

// Values returns the values for all tags matching the exact key.
// Since keys are unique in a Set, this returns at most one value,
// but is provided for symmetry with slice-based filtering.
func (s Set) Value(key string) string {
	return s.m[key]
}

// HasAll reports whether s contains every tag in required (both key and value must match).
func (s Set) HasAll(required Set) bool {
	for k, v := range required.m {
		if got, ok := s.m[k]; !ok || got != v {
			return false
		}
	}
	return true
}

// HasKeys reports whether s contains all the given keys (values are not checked).
func (s Set) HasKeys(keys ...string) bool {
	for _, k := range keys {
		if _, ok := s.m[k]; !ok {
			return false
		}
	}
	return true
}

// --- Mutation (immutable — returns new Set) ---

// With returns a new Set with the key:value pair added or replaced.
// Returns an error if the key or value is invalid.
func (s Set) With(key, value string) (Set, error) {
	if err := validateKey(key); err != nil {
		return Set{}, err
	}
	if err := validateValue(value); err != nil {
		return Set{}, err
	}
	return s.with(key, value), nil
}

// with is the unchecked internal version of With, used when key and value
// are known-good constants.
func (s Set) with(key, value string) Set {
	cp := s.Map()
	cp[key] = value
	return Set{m: cp}
}

// Without returns a new Set with the given keys removed.
func (s Set) Without(keys ...string) Set {
	cp := s.Map()
	for _, k := range keys {
		delete(cp, k)
	}
	return Set{m: cp}
}

// Merge returns a new Set combining s and other. On key conflict, other wins.
func (s Set) Merge(other Set) Set {
	cp := s.Map()
	maps.Copy(cp, other.m)
	return Set{m: cp}
}

// --- Builders ---

// Build creates a validated "key:value" tag string.
// Returns an error if the key or value contains invalid characters.
func Build(key, value string) (string, error) {
	if err := validateKey(key); err != nil {
		return "", err
	}
	if err := validateValue(value); err != nil {
		return "", err
	}
	return key + Separator + value, nil
}

// build is the unchecked internal version of Build, used when key and value
// are known-good constants.
func build(key, value string) string {
	return key + Separator + value
}

func Tenant(id string) (string, error)    { return Build(PrefixTenant, id) }
func Workspace(id string) (string, error) { return Build(PrefixWorkspace, id) }
func Principal(id string) (string, error) { return Build(PrefixPrincipal, id) }
func Entity(id string) (string, error)    { return Build(PrefixEntity, id) }
func Team(id string) (string, error)      { return Build(PrefixTeam, id) }
func Status(s string) (string, error)     { return Build(PrefixStatus, s) }

// Active returns the tag string for an active status.
func Active() string { return build(PrefixStatus, StatusActive) }

// Disabled returns the tag strings for a disabled status with the given reason.
// Returns an error if the reason contains invalid characters.
func Disabled(reason string) (status, disabledReason string, err error) {
	if err := validateValue(reason); err != nil {
		return "", "", err
	}
	return build(PrefixStatus, StatusDisabled), build(PrefixDisabledReason, reason), nil
}

// --- Status helpers ---

// IsActive reports whether the set has status:active.
func (s Set) IsActive() bool {
	return s.m[PrefixStatus] == StatusActive
}

// IsDisabled reports whether the set has status:disabled.
func (s Set) IsDisabled() bool {
	return s.m[PrefixStatus] == StatusDisabled
}

// DisabledReason returns the disabled reason, or empty string if not set.
func (s Set) DisabledReason() string {
	return s.m[PrefixDisabledReason]
}

// Enable returns a new Set with status set to active and any disabled reason removed.
func (s Set) Enable() Set {
	return s.with(PrefixStatus, StatusActive).Without(PrefixDisabledReason)
}

// Disable returns a new Set with status set to disabled and the given reason.
// Returns an error if the reason contains invalid characters.
func (s Set) Disable(reason string) (Set, error) {
	if err := validateValue(reason); err != nil {
		return Set{}, err
	}
	return s.with(PrefixStatus, StatusDisabled).with(PrefixDisabledReason, reason), nil
}

// --- Visibility helpers ---

// Visibility builders return tag strings for use with New.
func Public() string       { return build(PrefixVisibility, VisibilityPublic) }
func Restricted() string   { return build(PrefixVisibility, VisibilityRestricted) }
func Private() string      { return build(PrefixVisibility, VisibilityPrivate) }
func Confidential() string { return build(PrefixVisibility, VisibilityConfidential) }

// Visibility returns the visibility value, or empty string if unset.
func (s Set) Visibility() string {
	return s.m[PrefixVisibility]
}

// IsPublic reports whether the set has visibility:public or no visibility tag (default).
func (s Set) IsPublic() bool {
	v, ok := s.m[PrefixVisibility]
	return !ok || v == VisibilityPublic
}

// IsRestricted reports whether the set has visibility:restricted.
func (s Set) IsRestricted() bool {
	return s.m[PrefixVisibility] == VisibilityRestricted
}

// IsPrivate reports whether the set has visibility:private.
func (s Set) IsPrivate() bool {
	return s.m[PrefixVisibility] == VisibilityPrivate
}

// IsConfidential reports whether the set has visibility:confidential.
func (s Set) IsConfidential() bool {
	return s.m[PrefixVisibility] == VisibilityConfidential
}

// --- Postgres helpers ---

// ContainsQuery returns a Postgres expression and argument for filtering rows
// whose tag column contains ALL of the given tags.
//
//	expr, arg := tags.ContainsQuery("tags", set)
//	// expr = "tags @> $1"
//	// arg  = []string{"owner:user-1", "tenant:acme"}
//
// Use with sqlc's sqlc.arg() or as a raw query fragment.
func ContainsQuery(column string, required Set) (expr string, arg []string) {
	return column + " @> $1", required.Strings()
}

// OverlapsQuery returns a Postgres expression and argument for filtering rows
// whose tag column contains ANY of the given tags.
//
//	expr, arg := tags.OverlapsQuery("tags", set)
//	// expr = "tags && $1"
//	// arg  = []string{"owner:user-1", "owner:user-2"}
func OverlapsQuery(column string, any Set) (expr string, arg []string) {
	return column + " && $1", any.Strings()
}

// --- Validation ---

// Validate checks that a raw "key:value" tag string is well-formed.
func Validate(raw string) error {
	_, _, err := parse(raw)
	return err
}

// ValidateAll checks all raw tag strings. Returns the first error encountered.
func ValidateAll(raw []string) error {
	for _, r := range raw {
		if err := Validate(r); err != nil {
			return err
		}
	}
	return nil
}

// parse splits a raw tag into key and value with validation.
func parse(raw string) (key, value string, err error) {
	if raw == "" {
		return "", "", fmt.Errorf("tags: empty tag")
	}

	idx := strings.Index(raw, Separator)
	if idx < 0 {
		return "", "", fmt.Errorf("tags: missing separator in %q", raw)
	}
	if idx == 0 {
		return "", "", fmt.Errorf("tags: empty key in %q", raw)
	}

	key = raw[:idx]
	value = raw[idx+1:]

	if value == "" {
		return "", "", fmt.Errorf("tags: empty value in %q", raw)
	}

	if err := validateKey(key); err != nil {
		return "", "", err
	}
	if err := validateValue(value); err != nil {
		return "", "", err
	}

	return key, value, nil
}

// validateKey checks that s contains only lowercase alphanumeric, hyphens, underscores, and dots.
func validateKey(s string) error {
	for _, r := range s {
		if r == '-' || r == '_' || r == '.' {
			continue
		}
		if unicode.IsLower(r) || unicode.IsDigit(r) {
			continue
		}
		return fmt.Errorf("tags: invalid character %q in key %q", r, s)
	}
	return nil
}

// validateValue checks that s contains only lowercase alphanumeric, hyphens, underscores, dots, and colons.
func validateValue(s string) error {
	for _, r := range s {
		if r == '-' || r == '_' || r == '.' || r == ':' {
			continue
		}
		if unicode.IsLower(r) || unicode.IsDigit(r) {
			continue
		}
		return fmt.Errorf("tags: invalid character %q in value %q", r, s)
	}
	return nil
}
