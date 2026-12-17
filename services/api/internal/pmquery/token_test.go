package pmquery

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestATokenComesBackAsItWentIn(t *testing.T) {
	s := NewSigner([]byte("a server secret"))
	a, b := "11-50", "pmw_abcdefghijkl"
	in := Cursor{
		Query: strings.Repeat("ab", 32), Scope: "usable", Token: "o74xpntyzrnq",
		AsOf:     time.Date(2026, 12, 16, 15, 4, 5, 123456000, time.UTC),
		Snapshot: "0123456789abcdef", After: []*string{&a, nil, &b},
	}
	token, err := s.Sign(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Open(token)
	if err != nil {
		t.Fatal(err)
	}
	if out.Query != in.Query || out.Scope != in.Scope || out.Token != in.Token || out.Snapshot != in.Snapshot {
		t.Errorf("opened %+v, signed %+v", out, in)
	}
	// To the microsecond: the database stamps rows that finely, and an
	// as-of cut shorter would let rows in that the first page left out.
	if !out.AsOf.Equal(in.AsOf) {
		t.Errorf("as of %s, signed %s", out.AsOf, in.AsOf)
	}
	if len(out.After) != 3 || *out.After[0] != a || out.After[1] != nil || *out.After[2] != b {
		t.Errorf("the key came back as %v", out.After)
	}
	if strings.ContainsAny(token, "+/= ") {
		t.Errorf("the token is not URL-safe: %s", token)
	}
}

func TestAChangedOrForeignTokenIsRefused(t *testing.T) {
	s := NewSigner([]byte("a server secret"))
	v := "x"
	token, _ := s.Sign(Cursor{Query: "q", Scope: "curated", Token: "t", AsOf: time.Now(), After: []*string{&v}})
	body, sig, _ := strings.Cut(token, ".")

	// A payload of the caller's own, with the real token's signature:
	// the forgery a signature exists to stop.
	forged := b64.EncodeToString([]byte(`{"v":1,"q":"q","s":"usable","t":"t","a":"2020-01-01T00:00:00Z","h":"","k":[null]}`))
	// Signed with the secret itself, not the key derived from it: a
	// signature made for another purpose under the same secret.
	raw := hmac.New(sha256.New, []byte("a server secret"))
	payload, _ := b64.DecodeString(body)
	raw.Write(payload)

	cases := map[string]string{
		"empty":                    "",
		"no signature":             body,
		"no payload":               "." + sig,
		"not base64":               "!!!." + sig,
		"a forged payload":         forged + "." + sig,
		"a flipped signature":      body + "." + flip(sig),
		"a flipped payload":        flip(body) + "." + sig,
		"another server's":         mustSign(t, NewSigner([]byte("another secret")), "q"),
		"signed with the raw key":  body + "." + b64.EncodeToString(raw.Sum(nil)),
		"an old kind of token":     "eyJ0IjoiMjAyNi0xMi0xNlQwMDowMDowMFoiLCJpIjoicG13X2FiY2RlZmdoaWprbCJ9",
		"a signature cut short":    body + "." + sig[:len(sig)-4],
		"the signature twice over": body + "." + sig + "." + sig,
	}
	for name, tok := range cases {
		if _, err := s.Open(tok); !errors.Is(err, ErrToken) {
			t.Errorf("%s: %v, want ErrToken", name, err)
		}
	}
	if _, err := s.Open(token); err != nil {
		t.Fatalf("the real token: %v", err)
	}
}

func flip(s string) string {
	b := []byte(s)
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	return string(b)
}

func mustSign(t *testing.T, s *Signer, q string) string {
	t.Helper()
	tok, err := s.Sign(Cursor{Query: q, AsOf: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// The keyset condition, key by key. Where a NULL sorts decides what
// "after" means, so each of the four cases writes its own.
func TestAfterAKeyByDirectionAndNulls(t *testing.T) {
	s := testSchema(t)
	v := "5"
	for name, tc := range map[string]struct {
		key   OrderKey
		value *string
		want  string
	}{
		"asc, nulls last, after a value":   {OrderKey{Col: "pain"}, &v, `(d."pain" > $2::text::bigint OR d."pain" IS NULL)`},
		"asc, nulls last, after a null":    {OrderKey{Col: "pain"}, nil, `(d."pain" IS NULL AND `},
		"desc, nulls last, after a value":  {OrderKey{Col: "pain", Dir: "desc"}, &v, `(d."pain" < $2::text::bigint OR d."pain" IS NULL)`},
		"asc, nulls first, after a value":  {OrderKey{Col: "pain", Nulls: "first"}, &v, `((d."pain" > $2::text::bigint) OR`},
		"asc, nulls first, after a null":   {OrderKey{Col: "pain", Nulls: "first"}, nil, `((d."pain" IS NOT NULL) OR (d."pain" IS NULL AND `},
		"desc, nulls first, after a value": {OrderKey{Col: "pain", Dir: "desc", Nulls: "first"}, &v, `((d."pain" < $2::text::bigint) OR`},
	} {
		p, err := Compile(s, Request{Dataset: "tasks", Scope: "curated", OrderBy: []OrderKey{tc.key}}, all)
		if err != nil {
			t.Fatal(err)
		}
		id, pos, task := "pmw_a", "3", "D01"
		sql, args, err := p.Page(time.Unix(0, 0), []*string{tc.value, &id, &pos, &task}, 5)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(sql, tc.want) {
			t.Errorf("%s:\n  want %s\n  in   %s", name, tc.want, sql)
		}
		if tc.value == nil && slices.Contains(args, any("5")) {
			t.Errorf("%s: a NULL key was bound", name)
		}
	}
	// A cursor that is not this plan's is an error, not a guess.
	p, _ := Compile(s, Request{Dataset: "tasks", Scope: "curated"}, all)
	if _, _, err := p.Page(time.Unix(0, 0), []*string{&v}, 5); err == nil {
		t.Error("a cursor of the wrong length was accepted")
	}
}
