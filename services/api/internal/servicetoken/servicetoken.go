// Package servicetoken is the scoped service token: its shape, its
// scope vocabulary, and how a secret is made and checked (ADR 0034).
//
// A service token is how a program with no browser reads the PM data
// API. It is `cst_<id>_<secret>`: the id is public, appears in logs and
// on the admin page, and is the database key; the secret is 32 bytes
// from crypto/rand and is never stored. Only its SHA-256 is. A plain
// hash is enough because the secret has full entropy, so there is
// nothing for a slow hash to protect.
//
// This package holds no state and knows nothing about the database or
// Connect, so the auth policy can read the vocabulary at boot without
// importing either.
package servicetoken

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"fmt"
	"slices"
	"strings"
)

// The scope vocabulary. Closed: a scope not listed here cannot be
// granted (the table's CHECK holds the same list) or required (the
// server refuses to start on a method that names one).
//
// A token holds curated, or aggregate, or both: one of the two is what
// every method requires (HoldsABase). The rest are additive on top of
// curated and are never held without it (Grantable).
const (
	// ScopeCurated reads accepted, real responses.
	ScopeCurated = "pmw.read.curated"
	// ScopeUsable also reads unreviewed and held real responses.
	ScopeUsable = "pmw.read.usable"
	// ScopeTest reads test runs, which no other scope holds.
	ScopeTest = "pmw.read.test"
	// ScopeCompany reads the columns that name a respondent's company
	// (its name and its key) on the rows another scope already reads
	// (ADR 0035). It adds columns, never rows: alone it reads nothing,
	// and it is always held with curated.
	ScopeCompany = "pmw.read.company"
	// ScopeAggregate reads summaries of accepted, real responses and
	// never a row: grouped queries only, with small groups left out
	// (ADR 0037). It is the one scope a token may hold without curated,
	// for a dashboard or a prompt that should not be able to read what
	// one person answered.
	ScopeAggregate = "pmw.read.aggregate"
)

// Scopes is the vocabulary, in the order the admin page offers it.
var Scopes = []string{ScopeCurated, ScopeUsable, ScopeTest, ScopeCompany, ScopeAggregate}

// Grantable says whether a set of scopes is one a token can be given,
// and why not when it is not. The table's CHECK holds the same rule.
//
// Every method needs curated or aggregate, so a token with neither
// could call nothing. Usable, test and company each widen what curated
// reads, rows or columns; beside aggregate alone they would widen
// nothing, and a token that looked as if it read test runs and did not
// is a mistake waiting for whoever reads the token list.
func Grantable(scopes []string) (ok bool, why string) {
	for _, s := range scopes {
		if !ValidScope(s) {
			return false, "unknown scope"
		}
	}
	rows := slices.Contains(scopes, ScopeCurated)
	if !rows && !slices.Contains(scopes, ScopeAggregate) {
		return false, "a token needs " + ScopeCurated + " or " + ScopeAggregate + ": no method can be called without one of them"
	}
	if !rows {
		for _, s := range []string{ScopeUsable, ScopeTest, ScopeCompany} {
			if slices.Contains(scopes, s) {
				return false, s + " adds to what " + ScopeCurated + " reads, so a token holds it with " + ScopeCurated
			}
		}
	}
	return true, ""
}

// ReadsRows reports whether a token holding these scopes can read a
// row. One that cannot holds aggregate alone and reads summaries only.
func ReadsRows(scopes []string) bool { return slices.Contains(scopes, ScopeCurated) }

// ValidScope reports whether s is in the vocabulary.
func ValidScope(s string) bool { return slices.Contains(Scopes, s) }

// Prefix starts every token, and is what a secret scanner looks for.
const Prefix = "cst_"

const (
	idLen     = 12
	secretLen = 52 // 32 bytes in unpadded base32
)

var enc = base32.StdEncoding.WithPadding(base32.NoPadding)

// New makes a token. plaintext is the whole thing, to be shown once;
// hash is what to store.
func New() (id, plaintext string, hash []byte, err error) {
	// 8 bytes give 13 base32 characters; the id is the first twelve.
	var idRaw [8]byte
	var secretRaw [32]byte
	if _, err = rand.Read(idRaw[:]); err != nil {
		return "", "", nil, fmt.Errorf("service token id: %w", err)
	}
	if _, err = rand.Read(secretRaw[:]); err != nil {
		return "", "", nil, fmt.Errorf("service token secret: %w", err)
	}
	id = strings.ToLower(enc.EncodeToString(idRaw[:]))[:idLen]
	secret := strings.ToLower(enc.EncodeToString(secretRaw[:]))
	return id, Prefix + id + "_" + secret, Hash(secret), nil
}

// Hash is what is stored for a secret and what a presented one is
// compared against.
func Hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// Equal compares a presented secret with a stored hash in constant
// time.
func Equal(secret string, stored []byte) bool {
	return subtle.ConstantTimeCompare(Hash(secret), stored) == 1
}

// ValidID reports whether s has the shape of a token id.
func ValidID(s string) bool { return len(s) == idLen && isBase32Lower(s) }

// Parse splits a token into its id and secret. ok is false for anything
// that does not have the exact shape, so a malformed token never
// reaches the database.
func Parse(token string) (id, secret string, ok bool) {
	rest, found := strings.CutPrefix(token, Prefix)
	if !found || len(rest) != idLen+1+secretLen || rest[idLen] != '_' {
		return "", "", false
	}
	id, secret = rest[:idLen], rest[idLen+1:]
	if !isBase32Lower(id) || !isBase32Lower(secret) {
		return "", "", false
	}
	return id, secret, true
}

// FromAuthorization reads a token out of an Authorization header value.
// The header is the only place a token is accepted: never a query
// string, a cookie or a body, so it never comes to rest in an access
// log or a browser's history.
func FromAuthorization(header string) (token string, ok bool) {
	scheme, value, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	return value, true
}

func isBase32Lower(s string) bool {
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '2' || c > '7') {
			return false
		}
	}
	return s != ""
}
