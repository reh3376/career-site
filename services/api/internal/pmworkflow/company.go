package pmworkflow

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// The company question (FSD FR-PMW-20). The owner decided on 2026-12-16
// that every respondent names the company they work for, so responses
// can be told apart and grouped by company, and that the text is
// governed so the grouping can be done by a program.
//
// Governed means two things. What may be typed is limited: a name of 2
// to 80 characters, in letters and numbers and a short list of marks,
// that starts with a letter or a number and is not a way of declining
// to answer. And each name is stored twice: as it was given, cleaned of
// stray spacing and typographic marks, and as a key worked out here by
// one fixed rule, so that "Northfield Builders Co., Inc." and
// "northfield builders" are one group without anyone reading them.
//
// The browser applies the same rule so a respondent sees a problem
// beside the field (apps/web .../pm_workflow/company.ts). This file is
// the authority, and testdata/company_vectors.json is run against both,
// so the two cannot come to disagree unnoticed.

// CompanyQuestion is the question as the form shows it. It is part of
// the instrument, so the stored definition of a form version records
// what was asked and within what limits.
type CompanyQuestion struct {
	Label     string
	Help      string
	MinLength int
	MaxLength int
}

// Limits on a company name, in characters after cleaning.
const (
	CompanyMinLength = 2
	CompanyMaxLength = 80
)

// CompanyProblem names what is wrong with a company name. Empty means
// nothing is.
type CompanyProblem string

// The problems, in the order they are looked for.
const (
	CompanyOK         CompanyProblem = ""
	CompanyRequired   CompanyProblem = "required"
	CompanyCharacters CompanyProblem = "characters"
	CompanyLength     CompanyProblem = "length"
	CompanyStart      CompanyProblem = "start"
	CompanyLetter     CompanyProblem = "letter"
	CompanyNonAnswer  CompanyProblem = "non_answer"
)

// CompanyMessages is what a respondent is told for each problem.
var CompanyMessages = map[CompanyProblem]string{
	CompanyRequired:   "Please enter the name of the company you work for.",
	CompanyCharacters: "The company name can use letters, numbers, spaces and & ' . , - / ( ) + only.",
	CompanyLength:     "The company name should be 2 to 80 characters.",
	CompanyStart:      "The company name should start with a letter or a number.",
	CompanyLetter:     "The company name should include at least one letter.",
	CompanyNonAnswer:  "Please enter the company you work for. If you work for yourself, enter your business name or Self-employed.",
}

// Marks a name may contain besides letters, digits and spaces.
const companyMarks = "&'.,-/()+"

// Typographic forms of an allowed mark, written the plain way, so a
// name pasted from a document is not refused for its apostrophe.
var companyPlain = map[rune]rune{
	'‘': '\'', '’': '\'', 'ʼ': '\'', '`': '\'', '´': '\'',
	'‐': '-', '‑': '-', '‒': '-', '–': '-', '—': '-', '−': '-',
}

// Latin letters that do not come apart into a plain letter and an
// accent, and what the key writes for them.
var companyFold = map[rune]string{
	'ß': "ss", 'æ': "ae", 'œ': "oe", 'ø': "o", 'ł': "l", 'đ': "d", 'ð': "d", 'þ': "th", 'ı': "i", 'ħ': "h", 'ŧ': "t",
}

// Words at the end of a name that say what kind of legal body it is and
// nothing about which company. The key drops them, so a name given with
// and without one is the same group. "Group", "Companies", "Builders"
// and the like stay: they are part of what a company is called.
var companyLegalForm = map[string]bool{
	"inc": true, "incorporated": true, "llc": true, "lc": true, "ltd": true, "limited": true,
	"corp": true, "corporation": true, "co": true, "company": true,
	"lp": true, "llp": true, "pllc": true, "plc": true, "pc": true,
}

// Keys that are a way of not answering. Short on purpose: it catches
// what a required box invites, and the console corrects the rest.
var companyNonAnswer = map[string]bool{
	"na": true, "n-a": true, "none": true, "no": true, "nope": true, "unknown": true,
	"private": true, "confidential": true, "anonymous": true, "prefer-not-to-say": true,
	"rather-not-say": true, "not-applicable": true, "company": true, "my-company": true,
	"employer": true, "my-employer": true, "tbd": true, "idk": true, "asdf": true,
}

// CleanCompany is a company name as it is stored: compatibility forms
// folded (full-width letters, non-breaking spaces), typographic
// apostrophes and dashes written plainly, runs of white space made one
// space, and the ends trimmed. It changes no letter and no case.
func CleanCompany(raw string) string {
	var b strings.Builder
	for _, r := range norm.NFKC.String(raw) {
		if p, ok := companyPlain[r]; ok {
			r = p
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// CompanyKey is the grouping key for a company name: lower case,
// accents removed, "&" and "+" read as "and", apostrophes and full stops
// closed up, every other mark a break between words, a leading "the"
// and trailing legal forms dropped, and the words joined by hyphens.
//
//	Northfield Builders Co., Inc.          northfield-builders
//	The Harlow-Reyes Contracting Company   harlow-reyes-contracting
//	J.E. Castellan Construction            je-castellan-construction
//	O'Malley & Sons                        omalley-and-sons
//
// It does not guess that two different names are one company:
// "Northfield" and "Northfield Builders" are two keys, and the owner
// joins them by correcting one in the console.
//
// The names in this file and its tests are invented.
func CompanyKey(name string) string {
	stages := companyKeyStages(name)
	return stages[len(stages)-1]
}

// companyKeyStages is the key as it is worked out: first every word of
// the name, then with each trailing legal form taken off in turn. The
// last stage is the key. The earlier ones are kept because a name is a
// way of not answering if any of them is: "My Company, Inc." comes down
// to "my", and it is "my-company" on the way that says what it was.
func companyKeyStages(name string) []string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(CleanCompany(name))) {
		switch {
		case unicode.Is(unicode.Mn, r), r == '\'', r == '.':
		case r == '&', r == '+':
			b.WriteString(" and ")
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			if f, ok := companyFold[r]; ok {
				b.WriteString(f)
			} else {
				b.WriteByte(' ')
			}
		}
	}
	words := strings.Fields(b.String())
	if len(words) > 1 && words[0] == "the" {
		words = words[1:]
	}
	stages := []string{strings.Join(words, "-")}
	for len(words) > 1 && (companyLegalForm[words[len(words)-1]] || words[len(words)-1] == "and") {
		words = words[:len(words)-1]
		stages = append(stages, strings.Join(words, "-"))
	}
	return stages
}

// IsCompanyKey reports whether s has the shape of a grouping key:
// lower-case letters and digits in words joined by single hyphens. It
// is what a filter by company is held to, so that a mistyped one is
// refused and not answered with an empty list that reads as "no such
// company".
func IsCompanyKey(s string) bool {
	if s == "" || len(s) > 200 {
		return false
	}
	prev := byte('-')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '-' && prev != '-':
		default:
			return false
		}
		prev = c
	}
	return prev != '-'
}

// CheckCompany cleans a name and reports the first thing wrong with it.
// With no problem, name is what to store and key what to group by.
func CheckCompany(raw string) (name, key string, problem CompanyProblem) {
	name = CleanCompany(raw)
	if name == "" {
		return "", "", CompanyRequired
	}
	letters := 0
	for _, r := range name {
		switch {
		case unicode.IsLetter(r) && unicode.Is(unicode.Latin, r):
			letters++
		case r >= '0' && r <= '9', r == ' ', strings.ContainsRune(companyMarks, r):
		default:
			return "", "", CompanyCharacters
		}
	}
	runes := []rune(name)
	if len(runes) < CompanyMinLength || len(runes) > CompanyMaxLength {
		return "", "", CompanyLength
	}
	if first := runes[0]; !unicode.IsLetter(first) && (first < '0' || first > '9') {
		return "", "", CompanyStart
	}
	if letters == 0 {
		return "", "", CompanyLetter
	}
	stages := companyKeyStages(name)
	key = stages[len(stages)-1]
	if key == "" {
		// Letters the key has no plain form for, and nothing else.
		return "", "", CompanyCharacters
	}
	for _, stage := range stages {
		if companyNonAnswer[stage] {
			return "", "", CompanyNonAnswer
		}
	}
	return name, key, CompanyOK
}
