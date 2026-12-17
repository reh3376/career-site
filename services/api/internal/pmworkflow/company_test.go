package pmworkflow

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

type companyVectors struct {
	Messages map[CompanyProblem]string `json:"messages"`
	Cases    []struct {
		In      string         `json:"in"`
		Name    string         `json:"name"`
		Key     string         `json:"key"`
		Problem CompanyProblem `json:"problem"`
	} `json:"cases"`
}

func loadCompanyVectors(t *testing.T) companyVectors {
	t.Helper()
	b, err := os.ReadFile("testdata/company_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v companyVectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) < 60 {
		t.Fatalf("only %d cases read; the file is the shared contract with the browser", len(v.Cases))
	}
	return v
}

// The shared cases: what is stored, what it groups under, and what is
// refused and why. The browser's rule runs the same file.
func TestCompanyRuleAgainstTheSharedCases(t *testing.T) {
	v := loadCompanyVectors(t)
	for _, c := range v.Cases {
		name, key, problem := CheckCompany(c.In)
		if name != c.Name || key != c.Key || problem != c.Problem {
			t.Errorf("CheckCompany(%q) = (%q, %q, %q), want (%q, %q, %q)",
				c.In, name, key, problem, c.Name, c.Key, c.Problem)
		}
	}
}

// A respondent is told the same thing by the browser and the server.
func TestCompanyMessagesAreTheSharedOnes(t *testing.T) {
	v := loadCompanyVectors(t)
	if len(v.Messages) != len(CompanyMessages) {
		t.Errorf("%d messages in the shared file, %d here", len(v.Messages), len(CompanyMessages))
	}
	for p, want := range v.Messages {
		if got := CompanyMessages[p]; got != want {
			t.Errorf("message for %q = %q, want %q", p, got, want)
		}
	}
	for _, p := range []CompanyProblem{CompanyRequired, CompanyCharacters, CompanyLength, CompanyStart, CompanyLetter, CompanyNonAnswer} {
		if CompanyMessages[p] == "" {
			t.Errorf("problem %q has no message", p)
		}
	}
}

// What the database's CHECK and every consumer of the dataset rely on:
// a key is lower-case words of letters and digits joined by hyphens.
var companyKeyShape = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func TestAnAcceptedCompanyAlwaysHasAWellFormedKey(t *testing.T) {
	v := loadCompanyVectors(t)
	extra := []string{"Æther Works", "Łódź Budowa", "Þór Byggir", "İnşaat Yapı", "A.B.C.", "A & B & C", "Co Co Co",
		"The The", "Inc Inc", "and and and", "x+y", "Q (R) S", "1st Choice Builders", "a/b/c", "Señor's Tile, S.A."}
	for _, c := range v.Cases {
		extra = append(extra, c.In)
	}
	for _, in := range extra {
		name, key, problem := CheckCompany(in)
		if problem != CompanyOK {
			if name != "" || key != "" {
				t.Errorf("CheckCompany(%q) refused it (%s) and still returned (%q, %q)", in, problem, name, key)
			}
			continue
		}
		if !companyKeyShape.MatchString(key) {
			t.Errorf("CheckCompany(%q) key = %q, not lower-case words joined by hyphens", in, key)
		}
		if name != strings.TrimSpace(name) || strings.Contains(name, "  ") {
			t.Errorf("CheckCompany(%q) name = %q, with stray spacing", in, name)
		}
		// A spreadsheet runs a cell that starts with one of these.
		if strings.ContainsRune("=+-@\t\r", rune(name[0])) {
			t.Errorf("CheckCompany(%q) name = %q starts with a character a spreadsheet would run", in, name)
		}
		// Cleaning and keying settle: storing what was stored changes nothing.
		if again, key2, p2 := CheckCompany(name); again != name || key2 != key || p2 != CompanyOK {
			t.Errorf("CheckCompany is not stable on %q: second pass (%q, %q, %q)", name, again, key2, p2)
		}
	}
}

// The point of the key: one company written several ways is one group,
// and different companies are not.
func TestCompanyKeyGroupsSpellingsAndKeepsCompaniesApart(t *testing.T) {
	same := [][]string{
		{"Northfield Builders", "northfield builders", "NORTHFIELD BUILDERS, INC.", "The Northfield Builders Co.",
			"Northfield  Builders LLC", "Northfield Builders, L.L.C.", "Northfield Builders Corporation", "Northfield-Builders"},
		{"O'Malley & Sons", "OMalley and Sons", "O’Malley + Sons, Ltd."},
		{"Peña Construcción", "Pena Construccion", "PEÑA CONSTRUCCIÓN, INC"},
		{"J.E. Castellan", "JE Castellan", "J.E. Castellan Co."},
	}
	for _, group := range same {
		want := CompanyKey(group[0])
		for _, name := range group[1:] {
			if got := CompanyKey(name); got != want {
				t.Errorf("CompanyKey(%q) = %q, want %q as for %q", name, got, want, group[0])
			}
		}
	}
	// Spaced initials are two words, closed-up ones are one: the rule
	// does not guess, and the console is where such a pair is joined.
	if a, b := CompanyKey("J. E. Castellan"), CompanyKey("J.E. Castellan"); a == b {
		t.Errorf("spaced and closed initials gave one key %q; the rule is documented as not guessing", a)
	}
	apart := []string{"Northfield Builders", "Northfield Building", "Northfield", "Northfield Builders Group",
		"Southfield Builders", "Northfield Builders Supply", "Builders Northfield"}
	seen := map[string]string{}
	for _, name := range apart {
		k := CompanyKey(name)
		if other, dup := seen[k]; dup {
			t.Errorf("%q and %q share the key %q", name, other, k)
		}
		seen[k] = name
	}
}

func TestIsCompanyKey(t *testing.T) {
	for _, k := range []string{"a", "northfield-builders", "3d-concrete", "harlow-and-reyes-construction", "self-employed"} {
		if !IsCompanyKey(k) {
			t.Errorf("IsCompanyKey(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"", "-", "a-", "-a", "a--b", "Northfield", "north field", "north_field", "a.b", "é", "a;drop"} {
		if IsCompanyKey(k) {
			t.Errorf("IsCompanyKey(%q) = true, want false", k)
		}
	}
	// Every key the rule makes is one.
	for _, name := range []string{"Northfield Builders", "Harlow & Reyes Construction LLC", "O'Malley Mechanical", "3D Concrete"} {
		if k := CompanyKey(name); !IsCompanyKey(k) {
			t.Errorf("CompanyKey(%q) = %q, which IsCompanyKey refuses", name, k)
		}
	}
}
