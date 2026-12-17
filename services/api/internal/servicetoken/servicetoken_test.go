package servicetoken

import (
	"regexp"
	"strings"
	"testing"
)

// The shape the secret scanner and the table's CHECK both rely on.
var shape = regexp.MustCompile(`^cst_[a-z2-7]{12}_[a-z2-7]{52}$`)

func TestANewTokenHasTheDocumentedShapeAndParsesBack(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		id, plain, hash, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if !shape.MatchString(plain) {
			t.Fatalf("token %q does not match %s", plain, shape)
		}
		gotID, secret, ok := Parse(plain)
		if !ok || gotID != id || !ValidID(id) {
			t.Fatalf("Parse(%q) = %q, ok=%v; want id %q", plain, gotID, ok, id)
		}
		if len(hash) != 32 || !Equal(secret, hash) {
			t.Fatal("the stored hash does not match the secret it was made from")
		}
		if seen[plain] {
			t.Fatal("two tokens came out the same")
		}
		seen[plain] = true
	}
}

func TestOnlyTheRightSecretMatches(t *testing.T) {
	_, plainA, hashA, _ := New()
	_, plainB, _, _ := New()
	_, secretA, _ := Parse(plainA)
	_, secretB, _ := Parse(plainB)
	if !Equal(secretA, hashA) {
		t.Fatal("a token's own secret was refused")
	}
	if Equal(secretB, hashA) {
		t.Fatal("another token's secret was accepted")
	}
	if Equal("", hashA) || Equal(secretA, nil) {
		t.Fatal("an empty secret or an empty hash matched")
	}
}

func TestParseRefusesAnythingButTheExactShape(t *testing.T) {
	_, good, _, _ := New()
	for name, tok := range map[string]string{
		"empty":            "",
		"prefix only":      "cst_",
		"no secret":        good[:len("cst_")+12],
		"short secret":     good[:len(good)-1],
		"long secret":      good + "a",
		"upper case":       strings.ToUpper(good),
		"wrong prefix":     "xst_" + good[4:],
		"bad id character": "cst_" + "1" + good[5:],
		"no separator":     strings.Replace(good, "_", "", 2),
		"spaces":           " " + good,
	} {
		if _, _, ok := Parse(tok); ok {
			t.Errorf("%s: %q parsed", name, tok)
		}
	}
}

func TestATokenIsReadOnlyFromABearerHeader(t *testing.T) {
	for header, want := range map[string]string{
		"Bearer abc":   "abc",
		"bearer abc":   "abc",
		"BEARER  abc ": "abc",
	} {
		if got, ok := FromAuthorization(header); !ok || got != want {
			t.Errorf("FromAuthorization(%q) = %q, %v; want %q", header, got, ok, want)
		}
	}
	for _, header := range []string{"", "abc", "Basic abc", "Bearer", "Bearer ", "Token abc"} {
		if got, ok := FromAuthorization(header); ok {
			t.Errorf("FromAuthorization(%q) = %q, accepted", header, got)
		}
	}
}

func TestTheVocabularyIsClosed(t *testing.T) {
	for _, s := range Scopes {
		if !ValidScope(s) {
			t.Errorf("%s is listed and not valid", s)
		}
	}
	for _, s := range []string{"", "pmw.read", "pmw.read.everything", "pmw.write.curated", "PMW.READ.CURATED", "*"} {
		if ValidScope(s) {
			t.Errorf("%q is accepted as a scope", s)
		}
	}
}

// What a token can be made with (ADR 0037): something that reads. The
// scope that reads rows, or the summaries scope on its own; the scopes
// that add to rows only beside the one that reads them.
func TestOnlyScopesThatReadSomethingAreGrantable(t *testing.T) {
	for name, c := range map[string]struct {
		scopes []string
		why    string
		rows   bool
	}{
		"rows":                       {[]string{ScopeCurated}, "", true},
		"rows and all that adds":     {[]string{ScopeCurated, ScopeUsable, ScopeTest, ScopeCompany}, "", true},
		"every scope":                {Scopes, "", true},
		"summaries alone":            {[]string{ScopeAggregate}, "", false},
		"summaries beside rows":      {[]string{ScopeAggregate, ScopeCurated}, "", true},
		"nothing":                    {nil, "a token needs " + ScopeCurated + " or " + ScopeAggregate, false},
		"usable alone":               {[]string{ScopeUsable}, "a token needs", false},
		"company alone":              {[]string{ScopeCompany}, "a token needs", false},
		"usable, test and company":   {[]string{ScopeUsable, ScopeTest, ScopeCompany}, "a token needs", false},
		"summaries and usable":       {[]string{ScopeAggregate, ScopeUsable}, ScopeUsable + " adds to what " + ScopeCurated + " reads", false},
		"summaries and test runs":    {[]string{ScopeAggregate, ScopeTest}, ScopeTest + " adds to what", false},
		"summaries and company":      {[]string{ScopeAggregate, ScopeCompany}, ScopeCompany + " adds to what", false},
		"a scope there is not":       {[]string{ScopeCurated, "pmw.write"}, "unknown scope", true},
		"a wildcard":                 {[]string{"*"}, "unknown scope", false},
		"an empty scope beside rows": {[]string{ScopeCurated, ""}, "unknown scope", true},
	} {
		ok, why := Grantable(c.scopes)
		if ok != (c.why == "") || !strings.Contains(why, c.why) || (ok && why != "") {
			t.Errorf("%s: grantable %t, %q; want %q", name, ok, why, c.why)
		}
		if got := ReadsRows(c.scopes); got != c.rows {
			t.Errorf("%s: reads rows %t, want %t", name, got, c.rows)
		}
	}
	// The summaries scope is in the vocabulary, and is not one of the
	// scopes that read rows.
	if !ValidScope(ScopeAggregate) || ScopeAggregate != "pmw.read.aggregate" || len(Scopes) != 5 {
		t.Errorf("the vocabulary is %v", Scopes)
	}
}
