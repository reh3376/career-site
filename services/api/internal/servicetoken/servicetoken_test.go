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
