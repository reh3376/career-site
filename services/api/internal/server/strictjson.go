package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// strictJSONCodec is Connect's JSON codec with one difference: a request
// field the procedure does not have is an error, not something to
// discard.
//
// Connect discards unknown fields so that a client and a server need not
// be built from the same schema, which is right for the site's pages: a
// tab left open across a deploy still works. It is wrong for the PM data
// API (FSD §5.18), whose callers are programs reading data they must
// get right. Discarded, a misspelt "scope" reads the default scope and a
// misspelt "respondentIds" exports everyone, and both come back 200,
// shaped exactly like the answer that was wanted. So that one service
// takes this codec, and a request it cannot take whole is refused with
// invalid_argument naming the field.
//
// Connect decodes a unary request before any interceptor runs, so this
// refusal comes before the token is looked at. It says only what the
// published reference says, which fields a procedure has, and it is not
// counted as a failed sign-in.
type strictJSONCodec struct{ name string }

// The two names Connect registers its own JSON codec under. A codec
// registered under a name replaces the one already there.
const (
	codecJSON        = "json"
	codecJSONCharset = "json; charset=utf-8"
)

// strictJSON is the handler options that make a service refuse unknown
// request fields.
func strictJSON() []connect.HandlerOption {
	return []connect.HandlerOption{
		connect.WithCodec(strictJSONCodec{codecJSON}),
		connect.WithCodec(strictJSONCodec{codecJSONCharset}),
	}
}

func (c strictJSONCodec) Name() string { return c.name }

func (c strictJSONCodec) IsBinary() bool { return false }

func (c strictJSONCodec) Marshal(message any) ([]byte, error) {
	m, ok := message.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("%T is not a protobuf message", message)
	}
	return protojson.MarshalOptions{}.Marshal(m)
}

func (c strictJSONCodec) MarshalAppend(dst []byte, message any) ([]byte, error) {
	m, ok := message.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("%T is not a protobuf message", message)
	}
	return protojson.MarshalOptions{}.MarshalAppend(dst, m)
}

// MarshalStable is Marshal with protojson's deliberately unstable
// spacing removed, as Connect's own does.
func (c strictJSONCodec) MarshalStable(message any) ([]byte, error) {
	raw, err := c.Marshal(message)
	if err != nil {
		return nil, err
	}
	compact := bytes.NewBuffer(raw[:0])
	if err := json.Compact(compact, raw); err != nil {
		return nil, err
	}
	return compact.Bytes(), nil
}

func (c strictJSONCodec) Unmarshal(data []byte, message any) error {
	m, ok := message.(proto.Message)
	if !ok {
		return fmt.Errorf("%T is not a protobuf message", message)
	}
	if len(data) == 0 {
		return errors.New("zero-length payload is not a valid JSON object")
	}
	// The zero value: DiscardUnknown false. protojson's error says where
	// and which field, and names no Go type.
	return protojson.UnmarshalOptions{}.Unmarshal(data, m)
}
