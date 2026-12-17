package pmquery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Cursor is what a page token says: which question it continues, for
// whom, as of when, and the sort key of the last row served.
type Cursor struct {
	// Query is the question's Plan.Hash.
	Query string
	// Scope is the data scope the question was asked at.
	Scope string
	// Token is the id of the service token it was issued to.
	Token string
	// AsOf is the moment the first page fixed.
	AsOf time.Time
	// Snapshot is the first page's snapshot hash, so a later page can
	// tell whether what the question reads has changed since.
	Snapshot string
	// After is the last row's sort key, each value as text, nil for a
	// NULL.
	After []*string
}

// ErrToken is a page token this server did not issue, or one that was
// changed after it did.
var ErrToken = errors.New("pmquery: not a page token this server issued")

// Signer signs page tokens and opens them again.
//
// A token is signed, not encrypted: it holds nothing its holder was not
// already served or could not ask for, since a column can only be
// sorted on by a token allowed to read it. The signature is what
// matters. Without it a caller could write a cursor of their own and
// with it an as-of moment, or continue another token's query.
type Signer struct {
	key []byte
}

// tokenLabel separates this key from every other use of the secret it
// is derived from.
const tokenLabel = "career-site pm data page token v1"

// NewSigner derives a signing key from a server secret. The secret is
// shared with other signed links, so the key is an HMAC of a label
// under it and not the secret itself: a signature made for one purpose
// is never valid for another.
func NewSigner(secret []byte) *Signer {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(tokenLabel))
	return &Signer{key: mac.Sum(nil)}
}

// wire is a Cursor as a token carries it.
type wire struct {
	V int       `json:"v"`
	Q string    `json:"q"`
	S string    `json:"s"`
	T string    `json:"t"`
	A string    `json:"a"`
	H string    `json:"h"`
	K []*string `json:"k"`
}

const tokenVersion = 1

var b64 = base64.RawURLEncoding

func (s *Signer) sum(payload []byte) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(payload)
	return mac.Sum(nil)
}

// Sign makes the token for a cursor.
func (s *Signer) Sign(c Cursor) (string, error) {
	payload, err := json.Marshal(wire{
		V: tokenVersion, Q: c.Query, S: c.Scope, T: c.Token,
		A: c.AsOf.UTC().Format(time.RFC3339Nano), H: c.Snapshot, K: c.After,
	})
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(payload) + "." + b64.EncodeToString(s.sum(payload)), nil
}

// Open checks a token's signature and reads it. Every failure is
// ErrToken: a caller is not told which part of a forgery was wrong.
func (s *Signer) Open(token string) (*Cursor, error) {
	body, sig, ok := strings.Cut(token, ".")
	if !ok {
		return nil, ErrToken
	}
	payload, err := b64.DecodeString(body)
	if err != nil {
		return nil, ErrToken
	}
	got, err := b64.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.sum(payload)) {
		return nil, ErrToken
	}
	var w wire
	if err := json.Unmarshal(payload, &w); err != nil || w.V != tokenVersion {
		return nil, ErrToken
	}
	asOf, err := time.Parse(time.RFC3339Nano, w.A)
	if err != nil {
		return nil, ErrToken
	}
	return &Cursor{Query: w.Q, Scope: w.S, Token: w.T, AsOf: asOf, Snapshot: w.H, After: w.K}, nil
}
