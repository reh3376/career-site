package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// A request field the data API does not know is refused, not ignored
// (docs/pm-data-api.md, section 3 and test V8).
//
// Connect's own JSON codec discards unknown fields, so a misspelt name
// was answered as if it had not been sent: "scop": "test" read the
// curated scope, and "respondentIDs" exported everyone in the scope
// instead of the two respondents asked for. Each is a wrong answer that
// looks like a right one, to a caller whose whole purpose is to read
// this data correctly. The reference said such a request was refused;
// until this test it was not.
func TestTheDataAPIRefusesARequestFieldItDoesNotKnow(t *testing.T) {
	w := newPmdWorld(t, generous)
	s := w.seed()
	_, token := w.token(allScopes...)

	for name, c := range map[string]struct {
		procedure string
		msg       map[string]any
		field     string
	}{
		"a field no procedure has":       {pmdList, map[string]any{"scope": "curated", "nope": 1}, "nope"},
		"a misspelt scope":               {pmdList, map[string]any{"scop": "test", "formVersion": w.form}, "scop"},
		"a misspelt id list":             {pmdExport, map[string]any{"dataset": "tasks", "respondentIDs": []string{s.accepted}}, "respondentIDs"},
		"a misspelt change mark":         {pmdList, map[string]any{"updated_sinse": "2026-01-01T00:00:00Z"}, "updated_sinse"},
		"another procedure's field":      {pmdManifest, map[string]any{"scope": "curated"}, "scope"},
		"a token in the body":            {pmdManifest, map[string]any{"token": "x"}, "token"},
		"on one respondent":              {pmdGet, map[string]any{"respondentId": s.accepted, "include": "contact"}, "include"},
		"on the instrument":              {pmdInstrument, map[string]any{"formVersion": w.form, "raw": true}, "raw"},
		"on removals":                    {pmdRemovals, map[string]any{"scope": "curated", "all": true}, "all"},
		"on the codebook":                {pmdCodebook, map[string]any{"dataset": "tasks", "columns": []string{"task_id"}}, "columns"},
		"a field that names a held-back": {pmdExport, map[string]any{"dataset": "respondents", "includeExcluded": true}, "includeExcluded"},
	} {
		r := w.call(c.procedure, c.msg, bearer(token)...)
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" {
			t.Errorf("%s: %d %s, want 400 invalid_argument", name, r.status, r.body)
			continue
		}
		if !strings.Contains(r.message, "unknown field") || !strings.Contains(r.message, c.field) {
			t.Errorf("%s: the refusal does not name the field %q: %s", name, c.field, r.message)
		}
		if strings.Contains(string(r.body), "careerv1") || strings.Contains(string(r.body), token) {
			t.Errorf("%s: the refusal says more than it should: %s", name, r.body)
		}
	}

	// The same requests, spelt as the procedures take them, are answered:
	// both the camelCase and the snake_case names the reference gives.
	for name, c := range map[string]struct {
		procedure string
		msg       map[string]any
	}{
		"camelCase":   {pmdList, map[string]any{"scope": "usable", "formVersion": w.form, "pageSize": 5, "updatedSince": "2026-01-01T00:00:00Z"}},
		"snake_case":  {pmdList, map[string]any{"scope": "usable", "form_version": w.form, "page_size": 5, "updated_since": "2026-01-01T00:00:00Z"}},
		"an id list":  {pmdExport, map[string]any{"dataset": "tasks", "format": "json", "respondentIds": []string{s.accepted}}},
		"an empty {}": {pmdManifest, map[string]any{}},
	} {
		if r := w.call(c.procedure, c.msg, bearer(token)...); r.status != http.StatusOK {
			t.Errorf("%s: %d %s, want 200", name, r.status, r.body)
		}
	}

	// What the misspelling used to do. A token that holds the test scope
	// asked for it under a wrong name and was given curated rows.
	r := w.call(pmdList, map[string]any{"scop": servicetoken.ScopeTest, "formVersion": w.form}, bearer(token)...)
	if r.status == http.StatusOK {
		t.Errorf("a misspelt scope was answered with rows from the default scope: %s", r.body)
	}
}

// The check is on the body alone, so it needs no token and tells a
// caller without one nothing it could not read in the reference. A
// refused body is not a failed sign-in: it does not use up the
// address's attempts.
func TestAnUnknownFieldIsRefusedBeforeTheTokenIsLookedAt(t *testing.T) {
	w := newPmdWorld(t, generous)
	_, token := w.token(servicetoken.ScopeCurated)

	for i := 0; i < 15; i++ {
		r := w.call(pmdManifest, map[string]any{"nope": i})
		if r.status != http.StatusBadRequest || r.code != "invalid_argument" {
			t.Fatalf("without a token, attempt %d: %d %s, want 400 invalid_argument", i, r.status, r.body)
		}
	}
	if r := w.call(pmdManifest, map[string]any{}, bearer(token)...); r.status != http.StatusOK {
		t.Fatalf("after fifteen refused bodies from this address a good token gets %d %s, want 200", r.status, r.body)
	}
	// And a well-formed body without a token is still the one answer.
	if r := w.call(pmdManifest, map[string]any{}); r.status != http.StatusUnauthorized || r.message != "invalid service token" {
		t.Fatalf("no token: %d %s", r.status, r.body)
	}
}

// Only the data API is strict. The site's pages are not: a browser tab
// left open across a deploy sends the fields of the build it loaded,
// and refusing those would break a page for a change the visitor never
// saw. Connect's default, which the other services keep, discards them.
func TestOtherServicesStillIgnoreUnknownFields(t *testing.T) {
	w := newPmdWorld(t, generous)
	r := w.call("/career.v1.AuthService/Logout", map[string]any{"nope": 1})
	if r.status != http.StatusOK {
		t.Fatalf("signing out with a field the server does not know: %d %s, want 200", r.status, r.body)
	}
}

// A request body over 1 MB is refused, and with the answer the reference
// gives for it. The cap is the server's for every route; this pins what
// a data API caller is told.
func TestARequestBodyOverOneMegabyteIsRefused(t *testing.T) {
	w := newPmdWorld(t, generous)
	_, token := w.token(servicetoken.ScopeCurated)

	big := []byte(`{"formVersion": "` + strings.Repeat("v", 1<<20) + `"}`)
	r := w.send(http.MethodPost, "/api"+pmdList, big, bearer(token)...)
	if r.status != http.StatusTooManyRequests || r.code != "resource_exhausted" {
		t.Fatalf("a body of %d bytes: %d %s, want 429 resource_exhausted", len(big), r.status, r.body)
	}
	// Just under the cap it is read, and refused for what it says.
	under := []byte(`{"formVersion": "` + strings.Repeat("v", 1<<19) + `"}`)
	r = w.send(http.MethodPost, "/api"+pmdList, under, bearer(token)...)
	if r.status != http.StatusBadRequest || r.code != "invalid_argument" {
		t.Fatalf("a body of %d bytes: %d %s, want 400 invalid_argument for the form version's length", len(under), r.status, r.body)
	}
}
