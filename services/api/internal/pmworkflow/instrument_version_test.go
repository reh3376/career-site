package pmworkflow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

// The instrument row is written once per form version and never updated
// (PMWInsert: ON CONFLICT DO NOTHING), and every response is stamped
// with the versions it answered. A change to anything a respondent sees,
// made under a version already served, would therefore be recorded
// against the old text: the wrong consent on file for every later
// respondent, with nothing to say so.
//
// So each version is pinned to what it served. Change Current and these
// fail until the version is bumped and the new fingerprint added. Old
// entries stay; they are the record of what each version was.

// FormVersion and ConsentVersion -> fingerprint of the whole instrument.
var servedInstruments = map[string]string{
	"pmw-2026-12-15.2 pmw-consent-2026-12-15.2": "e44453288bd40e06",
	"pmw-2026-12-15.3 pmw-consent-2026-12-15.3": "c4fea8a1d45bd64c",
	// The required company question and the consent text that goes with
	// it (2026-12-16).
	"pmw-2026-12-16.4 pmw-consent-2026-12-16.4": "f566313881f7c3f9",
}

// ConsentVersion -> fingerprint of the consent text alone, so a new
// FormVersion cannot carry changed consent text under an old
// ConsentVersion.
var servedConsent = map[string]string{
	"pmw-consent-2026-12-15.2": "2aaceadbd77c69ec",
	"pmw-consent-2026-12-15.3": "51f65c85bff421b5",
	"pmw-consent-2026-12-16.4": "cece79a1e1fad17f",
}

func fingerprint(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func TestEveryInstrumentChangeBumpsItsVersion(t *testing.T) {
	key := Current.FormVersion + " " + Current.ConsentVersion
	got := fingerprint(t, Current)
	switch want, ok := servedInstruments[key]; {
	case !ok:
		t.Errorf("versions %q have no fingerprint: add %q: %q to servedInstruments", key, key, got)
	case want != got:
		t.Errorf("the instrument changed under %q, which may already have been served: bump FormVersion "+
			"(and ConsentVersion if the consent text changed), then add the new versions with fingerprint %q", key, got)
	}

	consent := fingerprint(t, Current.ConsentText())
	switch want, ok := servedConsent[Current.ConsentVersion]; {
	case !ok:
		t.Errorf("consent version %q has no fingerprint: add %q: %q to servedConsent", Current.ConsentVersion, Current.ConsentVersion, consent)
	case want != consent:
		t.Errorf("the consent text changed under %q: bump ConsentVersion, then add it with fingerprint %q", Current.ConsentVersion, consent)
	}
}
