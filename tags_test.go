package tags

import (
	"testing"
)

func TestBuild(t *testing.T) {
	tests := []struct {
		key, value, want string
	}{
		{"owner", "user-1", "owner:user-1"},
		{"tenant", "acme", "tenant:acme"},
		{"_user", "svc-1", "_user:svc-1"},
	}
	for _, tt := range tests {
		got, err := Build(tt.key, tt.value)
		if err != nil {
			t.Fatalf("Build(%q, %q) error: %v", tt.key, tt.value, err)
		}
		if got != tt.want {
			t.Errorf("Build(%q, %q) = %q, want %q", tt.key, tt.value, got, tt.want)
		}
	}
}

func TestBuild_Error(t *testing.T) {
	tests := []struct {
		name, key, value string
	}{
		{"uppercase key", "Owner", "user-1"},
		{"space in key", "my key", "value"},
		{"uppercase value", "key", "Value"},
		{"space in value", "key", "my value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Build(tt.key, tt.value)
			if err == nil {
				t.Errorf("Build(%q, %q) should have returned an error", tt.key, tt.value)
			}
		})
	}
}

func TestShorthandBuilders(t *testing.T) {
	tests := []struct {
		fn   func(string) (string, error)
		arg  string
		want string
	}{
		{Tenant, "acme", "tenant:acme"},
		{Workspace, "ws-1", "workspace:ws-1"},
		{Principal, "user-1", "principal:user-1"},
		{Entity, "file-abc", "entity:file-abc"},
		{Team, "platform", "team:platform"},
		{Status, "running", "status:running"},
	}
	for _, tt := range tests {
		got, err := tt.fn(tt.arg)
		if err != nil {
			t.Fatalf("builder(%q) error: %v", tt.arg, err)
		}
		if got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestShorthandBuilders_Error(t *testing.T) {
	fns := []func(string) (string, error){
		Tenant, Workspace, Principal, Entity, Team, Status,
	}
	for _, fn := range fns {
		if _, err := fn("INVALID"); err == nil {
			t.Error("shorthand builder should reject invalid values")
		}
	}
}

func TestNew(t *testing.T) {
	s, err := New("owner:user-1", "tenant:acme")
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if s.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", s.Len())
	}
	if v, ok := s.Get("owner"); !ok || v != "user-1" {
		t.Errorf("Get(owner) = %q, %v; want user-1, true", v, ok)
	}
}

func TestNew_Error(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"no separator", "running"},
		{"empty key", ":value"},
		{"empty value", "key:"},
		{"uppercase", "Owner:user-1"},
		{"spaces", "owner:user 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(tt.raw)
			if err == nil {
				t.Errorf("New(%q) should have returned an error", tt.raw)
			}
		})
	}
}

func TestMustNew_Panics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("MustNew with invalid tag should panic")
		}
	}()
	MustNew("invalid")
}

func TestFromMap(t *testing.T) {
	s := FromMap(map[string]string{"owner": "user-1", "tenant": "acme"})
	if s.Len() != 2 {
		t.Fatalf("Len() = %d, want 2", s.Len())
	}
	if !s.Has("owner") {
		t.Error("should have owner key")
	}
}

func TestFromStrings(t *testing.T) {
	s := FromStrings([]string{"owner:user-1", "invalid", "tenant:acme"})
	if s.Len() != 2 {
		t.Errorf("Len() = %d, want 2 (invalid skipped)", s.Len())
	}
}

func TestStrings(t *testing.T) {
	s := MustNew("tenant:acme", "owner:user-1")
	got := s.Strings()
	want := []string{"owner:user-1", "tenant:acme"}
	if len(got) != len(want) {
		t.Fatalf("Strings() length = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Strings()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestStrings_Empty(t *testing.T) {
	var s Set
	if got := s.Strings(); got != nil {
		t.Errorf("empty Set.Strings() = %v, want nil", got)
	}
}

func TestMap(t *testing.T) {
	s := MustNew("owner:user-1")
	m := s.Map()
	m["owner"] = "mutated"
	if v, _ := s.Get("owner"); v != "user-1" {
		t.Error("Map() should return a copy, original was mutated")
	}
}

func TestHas(t *testing.T) {
	s := MustNew("owner:user-1")
	if !s.Has("owner") {
		t.Error("Has(owner) should be true")
	}
	if s.Has("tenant") {
		t.Error("Has(tenant) should be false")
	}
}

func TestValue(t *testing.T) {
	s := MustNew("owner:user-1")
	if got := s.Value("owner"); got != "user-1" {
		t.Errorf("Value(owner) = %q, want user-1", got)
	}
	if got := s.Value("missing"); got != "" {
		t.Errorf("Value(missing) = %q, want empty", got)
	}
}

func TestIsInternal(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{"_user", true},
		{"_service", true},
		{"owner", false},
		{"tenant", false},
	}
	for _, tt := range tests {
		if got := IsInternal(tt.key); got != tt.want {
			t.Errorf("IsInternal(%q) = %v, want %v", tt.key, got, tt.want)
		}
	}
}

func TestPublic(t *testing.T) {
	s := MustNew("owner:user-1", "_user:svc-1", "tenant:acme")
	pub := s.Public()
	if pub.Len() != 2 {
		t.Errorf("Public() Len = %d, want 2", pub.Len())
	}
	if pub.Has("_user") {
		t.Error("Public() should not contain internal tags")
	}
}

func TestInternal(t *testing.T) {
	s := MustNew("owner:user-1", "_user:svc-1", "_service:api")
	internal := s.Internal()
	if internal.Len() != 2 {
		t.Errorf("Internal() Len = %d, want 2", internal.Len())
	}
	if internal.Has("owner") {
		t.Error("Internal() should not contain public tags")
	}
}

func TestWithPrefix(t *testing.T) {
	s := MustNew("owner:user-1", "owner.secondary:user-2", "tenant:acme")
	filtered := s.WithPrefix("owner")
	if filtered.Len() != 2 {
		t.Errorf("WithPrefix(owner) Len = %d, want 2", filtered.Len())
	}
	if filtered.Has("tenant") {
		t.Error("WithPrefix should not include non-matching keys")
	}
}

func TestHasAll(t *testing.T) {
	s := MustNew("owner:user-1", "tenant:acme", "team:platform")
	required := MustNew("owner:user-1", "tenant:acme")
	if !s.HasAll(required) {
		t.Error("HasAll should return true when all required tags present")
	}

	wrong := MustNew("owner:user-2")
	if s.HasAll(wrong) {
		t.Error("HasAll should return false when value doesn't match")
	}

	missing := MustNew("owner:user-1", "env:prod")
	if s.HasAll(missing) {
		t.Error("HasAll should return false when key is missing")
	}
}

func TestHasKeys(t *testing.T) {
	s := MustNew("owner:user-1", "tenant:acme")
	if !s.HasKeys("owner", "tenant") {
		t.Error("HasKeys should return true")
	}
	if s.HasKeys("owner", "missing") {
		t.Error("HasKeys should return false for missing key")
	}
}

func TestWith(t *testing.T) {
	s := MustNew("owner:user-1")
	s2, err := s.With("tenant", "acme")
	if err != nil {
		t.Fatalf("With() error: %v", err)
	}
	if s2.Len() != 2 {
		t.Errorf("With() Len = %d, want 2", s2.Len())
	}
	if s.Len() != 1 {
		t.Error("With() should not mutate original")
	}
}

func TestWith_Override(t *testing.T) {
	s := MustNew("owner:user-1")
	s2, err := s.With("owner", "user-2")
	if err != nil {
		t.Fatalf("With() error: %v", err)
	}
	if v := s2.Value("owner"); v != "user-2" {
		t.Errorf("With() override: got %q, want user-2", v)
	}
	if v := s.Value("owner"); v != "user-1" {
		t.Error("With() should not mutate original")
	}
}

func TestWith_Error(t *testing.T) {
	s := MustNew("owner:user-1")
	if _, err := s.With("INVALID", "value"); err == nil {
		t.Error("With() should reject invalid key")
	}
	if _, err := s.With("key", "INVALID"); err == nil {
		t.Error("With() should reject invalid value")
	}
}

func TestWithout(t *testing.T) {
	s := MustNew("owner:user-1", "tenant:acme", "team:platform")
	s2 := s.Without("tenant", "team")
	if s2.Len() != 1 {
		t.Errorf("Without() Len = %d, want 1", s2.Len())
	}
	if s.Len() != 3 {
		t.Error("Without() should not mutate original")
	}
}

func TestMerge(t *testing.T) {
	s1 := MustNew("owner:user-1", "tenant:acme")
	s2 := MustNew("owner:user-2", "team:platform")
	merged := s1.Merge(s2)
	if merged.Len() != 3 {
		t.Errorf("Merge() Len = %d, want 3", merged.Len())
	}
	if v := merged.Value("owner"); v != "user-2" {
		t.Errorf("Merge() should prefer other: got %q, want user-2", v)
	}
	if s1.Value("owner") != "user-1" {
		t.Error("Merge() should not mutate original")
	}
}

func TestContainsQuery(t *testing.T) {
	s := MustNew("owner:user-1", "tenant:acme")
	expr, arg := ContainsQuery("tags", s)
	if expr != "tags @> $1" {
		t.Errorf("expr = %q, want %q", expr, "tags @> $1")
	}
	if len(arg) != 2 {
		t.Errorf("arg length = %d, want 2", len(arg))
	}
}

func TestOverlapsQuery(t *testing.T) {
	s := MustNew("owner:user-1", "owner:user-2")
	expr, arg := OverlapsQuery("tags", s)
	if expr != "tags && $1" {
		t.Errorf("expr = %q, want %q", expr, "tags && $1")
	}
	if len(arg) != 1 {
		// owner key is unique, so second overwrites first
		t.Errorf("arg length = %d, want 1 (keys are unique)", len(arg))
	}
}

func TestValidate(t *testing.T) {
	valid := []string{
		"principal:user-1",
		"_user:svc-1",
		"entity:urn:file:abc",
		"team:a.b.c",
		"principal:service:api-gateway",
	}
	for _, v := range valid {
		if err := Validate(v); err != nil {
			t.Errorf("Validate(%q) unexpected error: %v", v, err)
		}
	}

	invalid := []string{
		"",
		"bare",
		":no-key",
		"no-value:",
		"UPPER:case",
		"key:has space",
		"key:has\ttab",
	}
	for _, v := range invalid {
		if err := Validate(v); err == nil {
			t.Errorf("Validate(%q) should return error", v)
		}
	}
}

func TestValidateAll(t *testing.T) {
	if err := ValidateAll([]string{"owner:user-1", "tenant:acme"}); err != nil {
		t.Errorf("ValidateAll valid: %v", err)
	}
	if err := ValidateAll([]string{"owner:user-1", "invalid"}); err == nil {
		t.Error("ValidateAll should return error for invalid tag")
	}
}

func TestZeroValue(t *testing.T) {
	var s Set
	if s.Len() != 0 {
		t.Error("zero Set should have Len 0")
	}
	if s.Has("anything") {
		t.Error("zero Set.Has should return false")
	}
	if _, ok := s.Get("anything"); ok {
		t.Error("zero Set.Get should return false")
	}
	if s.Value("anything") != "" {
		t.Error("zero Set.Value should return empty string")
	}
}

func TestRoundTrip(t *testing.T) {
	original := MustNew("principal:user-1", "tenant:acme", "_user:svc-1")
	roundTripped := FromStrings(original.Strings())
	if !roundTripped.HasAll(original) || !original.HasAll(roundTripped) {
		t.Error("round-trip through Strings/FromStrings should preserve all tags")
	}
}

func TestActive(t *testing.T) {
	got := Active()
	if got != "status:active" {
		t.Errorf("Active() = %q, want status:active", got)
	}
}

func TestDisabled(t *testing.T) {
	status, reason, err := Disabled("terms-of-service")
	if err != nil {
		t.Fatalf("Disabled() error: %v", err)
	}
	if status != "status:disabled" {
		t.Errorf("Disabled() status = %q, want status:disabled", status)
	}
	if reason != "disabled-reason:terms-of-service" {
		t.Errorf("Disabled() reason = %q, want disabled-reason:terms-of-service", reason)
	}
}

func TestDisabled_Error(t *testing.T) {
	if _, _, err := Disabled("INVALID"); err == nil {
		t.Error("Disabled() should reject invalid reason")
	}
	if _, _, err := Disabled("has space"); err == nil {
		t.Error("Disabled() should reject reason with spaces")
	}
}

func TestIsActive(t *testing.T) {
	s := MustNew("tenant:acme", "status:active")
	if !s.IsActive() {
		t.Error("IsActive() should be true")
	}
	if s.IsDisabled() {
		t.Error("IsDisabled() should be false for active set")
	}
}

func TestIsDisabled(t *testing.T) {
	s := MustNew("tenant:acme", "status:disabled", "disabled-reason:fraud")
	if !s.IsDisabled() {
		t.Error("IsDisabled() should be true")
	}
	if s.IsActive() {
		t.Error("IsActive() should be false for disabled set")
	}
	if r := s.DisabledReason(); r != "fraud" {
		t.Errorf("DisabledReason() = %q, want fraud", r)
	}
}

func TestDisabledReason_Empty(t *testing.T) {
	s := MustNew("tenant:acme", "status:active")
	if r := s.DisabledReason(); r != "" {
		t.Errorf("DisabledReason() = %q, want empty for active set", r)
	}
}

func TestEnable(t *testing.T) {
	s := MustNew("tenant:acme", "status:disabled", "disabled-reason:fraud")
	enabled := s.Enable()
	if !enabled.IsActive() {
		t.Error("Enable() should set status to active")
	}
	if enabled.Has(PrefixDisabledReason) {
		t.Error("Enable() should remove disabled-reason")
	}
	if enabled.Value("tenant") != "acme" {
		t.Error("Enable() should preserve other tags")
	}
	// Original unchanged
	if !s.IsDisabled() {
		t.Error("Enable() should not mutate original")
	}
}

func TestDisable(t *testing.T) {
	s := MustNew("tenant:acme", "status:active")
	disabled, err := s.Disable("terms-of-service")
	if err != nil {
		t.Fatalf("Disable() error: %v", err)
	}
	if !disabled.IsDisabled() {
		t.Error("Disable() should set status to disabled")
	}
	if r := disabled.DisabledReason(); r != "terms-of-service" {
		t.Errorf("Disable() reason = %q, want terms-of-service", r)
	}
	if disabled.Value("tenant") != "acme" {
		t.Error("Disable() should preserve other tags")
	}
	// Original unchanged
	if !s.IsActive() {
		t.Error("Disable() should not mutate original")
	}
}

func TestDisable_Error(t *testing.T) {
	s := MustNew("tenant:acme", "status:active")
	if _, err := s.Disable("INVALID"); err == nil {
		t.Error("Disable() should reject invalid reason")
	}
	if _, err := s.Disable("has space"); err == nil {
		t.Error("Disable() should reject reason with spaces")
	}
}

func TestDisable_OverrideReason(t *testing.T) {
	s := MustNew("status:disabled", "disabled-reason:fraud")
	updated, err := s.Disable("terms-of-service")
	if err != nil {
		t.Fatalf("Disable() error: %v", err)
	}
	if r := updated.DisabledReason(); r != "terms-of-service" {
		t.Errorf("Disable() should override reason: got %q, want terms-of-service", r)
	}
}

func TestNoStatus(t *testing.T) {
	var s Set
	if s.IsActive() {
		t.Error("zero Set should not be active")
	}
	if s.IsDisabled() {
		t.Error("zero Set should not be disabled")
	}
	if r := s.DisabledReason(); r != "" {
		t.Errorf("zero Set DisabledReason() = %q, want empty", r)
	}
}

func TestVisibilityBuilders(t *testing.T) {
	tests := []struct {
		fn   func() string
		want string
	}{
		{Public, "visibility:public"},
		{Restricted, "visibility:restricted"},
		{Private, "visibility:private"},
		{Confidential, "visibility:confidential"},
	}
	for _, tt := range tests {
		if got := tt.fn(); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestVisibility(t *testing.T) {
	s := MustNew("tenant:acme", "visibility:restricted")
	if v := s.Visibility(); v != "restricted" {
		t.Errorf("Visibility() = %q, want restricted", v)
	}
}

func TestVisibility_Unset(t *testing.T) {
	s := MustNew("tenant:acme")
	if v := s.Visibility(); v != "" {
		t.Errorf("Visibility() = %q, want empty for unset", v)
	}
}

func TestIsPublic(t *testing.T) {
	// Explicit public
	s := MustNew("tenant:acme", "visibility:public")
	if !s.IsPublic() {
		t.Error("IsPublic() should be true for visibility:public")
	}

	// Unset defaults to public
	s2 := MustNew("tenant:acme")
	if !s2.IsPublic() {
		t.Error("IsPublic() should be true when visibility is unset")
	}

	// Not public
	s3 := MustNew("tenant:acme", "visibility:restricted")
	if s3.IsPublic() {
		t.Error("IsPublic() should be false for visibility:restricted")
	}
}

func TestIsRestricted(t *testing.T) {
	s := MustNew("tenant:acme", "visibility:restricted")
	if !s.IsRestricted() {
		t.Error("IsRestricted() should be true")
	}
	if s.IsPublic() {
		t.Error("IsPublic() should be false for restricted")
	}
}

func TestIsPrivate(t *testing.T) {
	s := MustNew("tenant:acme", "visibility:private")
	if !s.IsPrivate() {
		t.Error("IsPrivate() should be true")
	}
	if s.IsPublic() {
		t.Error("IsPublic() should be false for private")
	}
}

func TestIsConfidential(t *testing.T) {
	s := MustNew("tenant:acme", "visibility:confidential")
	if !s.IsConfidential() {
		t.Error("IsConfidential() should be true")
	}
	if s.IsPublic() {
		t.Error("IsPublic() should be false for confidential")
	}
}

func TestVisibility_ZeroValue(t *testing.T) {
	var s Set
	if !s.IsPublic() {
		t.Error("zero Set should be public (default)")
	}
	if s.IsRestricted() {
		t.Error("zero Set should not be restricted")
	}
	if s.IsPrivate() {
		t.Error("zero Set should not be private")
	}
	if s.IsConfidential() {
		t.Error("zero Set should not be confidential")
	}
	if v := s.Visibility(); v != "" {
		t.Errorf("zero Set Visibility() = %q, want empty", v)
	}
}

func TestColonInValue(t *testing.T) {
	s, err := New("entity:urn:file:abc", "principal:service:api-gateway")
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if v := s.Value("entity"); v != "urn:file:abc" {
		t.Errorf("Value(entity) = %q, want urn:file:abc", v)
	}
	if v := s.Value("principal"); v != "service:api-gateway" {
		t.Errorf("Value(principal) = %q, want service:api-gateway", v)
	}

	// Round-trip
	roundTripped := FromStrings(s.Strings())
	if !roundTripped.HasAll(s) || !s.HasAll(roundTripped) {
		t.Error("round-trip should preserve colons in values")
	}
}
