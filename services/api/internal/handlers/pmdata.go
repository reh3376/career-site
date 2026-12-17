package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/gen/career/v1/careerv1connect"
	"github.com/reh3376/career-site/services/api/internal/pmquery"
	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// The PM data API (FSD §5.18, docs/pm-data-api.md): read access to the
// PM workflow review's datasets for a program holding a service token.
//
// By the time a call reaches a method here, three things have already
// been decided and none of them by this file. The auth interceptor has
// authenticated the token; the service gate has checked the kill
// switch, the rate, and that the token holds the scope the method
// declares (every method declares pmw.read.curated). What is left is
// the one decision that depends on the request: which of the token's
// scopes the data asked for falls under.
//
// Everything is read through internal/users' PMWData* functions, which
// read the v_pmw_* views and pmw_instruments and nothing else. No path
// from here reaches a follow-up address, a curator's note, the review
// history, an excluded response or another table.

// Limits a caller is held to. The page sizes and the id cap are the
// contract's; the byte cap is the specification's "about 8 MB".
const (
	pmdDefaultPage      = 100
	pmdMaxPage          = 500
	pmdMaxRespondentIDs = 1000
	pmdMaxResponseBytes = 8 << 20
)

// PmData serves career.v1.PmDataService.
type PmData struct {
	careerv1connect.UnimplementedPmDataServiceHandler

	log   *slog.Logger
	users *users.Repo
	auth  *ServiceAuth
	// instrument is the one the survey serves today, for the manifest.
	instrument *pmworkflow.Instrument
	// maxBytes is the largest response served, pmdMaxResponseBytes
	// outside a test.
	maxBytes int
	// pages signs QueryPm's page tokens.
	pages *pmquery.Signer
	// snap keys the name QueryPm gives what a query read (snapshotHash).
	snap []byte
	now  func() time.Time
}

// NewPmData wires the handler. auth is where the budgets it reports in
// the manifest come from. pageSecret is a server secret that outlives a
// restart, from which the key that signs QueryPm's page tokens is
// derived: with a secret made at boot, a deploy would end every query
// that was part-way through its pages. The key that names a snapshot
// is derived from it too.
func NewPmData(log *slog.Logger, repo *users.Repo, auth *ServiceAuth, pageSecret []byte) *PmData {
	in := pmworkflow.Current
	return &PmData{
		log: log, users: repo, auth: auth, instrument: &in, maxBytes: pmdMaxResponseBytes,
		pages: pmquery.NewSigner(pageSecret), snap: snapshotKey(pageSecret), now: time.Now,
	}
}

var _ careerv1connect.PmDataServiceHandler = (*PmData)(nil)

// tokenScopeFor is the service-token scope each data scope needs.
var tokenScopeFor = map[string]string{
	pmworkflow.DataScopeCurated: servicetoken.ScopeCurated,
	pmworkflow.DataScopeUsable:  servicetoken.ScopeUsable,
	pmworkflow.DataScopeTest:    servicetoken.ScopeTest,
}

// caller is the token on the request. The interceptor guarantees one;
// a request without is refused in a bad token's own words.
func (h *PmData) caller(ctx context.Context) (*ServiceCaller, error) {
	c := ServiceCallerFromContext(ctx)
	if c == nil {
		return nil, errServiceToken()
	}
	return c, nil
}

// rowCaller is caller for a procedure that serves rows. The gate lets
// no token that reads summaries only this far, by the scope the
// contract gives each of these procedures. This is that rule held once
// more, here, so that a mistake in the contract or in the gate does not
// open a row to such a token.
func (h *PmData) rowCaller(ctx context.Context) (*ServiceCaller, error) {
	c, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	if !servicetoken.ReadsRows(c.Scopes) {
		return nil, connect.NewError(connect.CodePermissionDenied,
			fmt.Errorf("this token does not hold the scope %s", servicetoken.ScopeCurated))
	}
	return c, nil
}

// scopeFor resolves the scope a request asked for (empty means curated)
// and refuses one the token does not hold.
func (h *PmData) scopeFor(c *ServiceCaller, requested string) (string, error) {
	name, _, err := pmworkflow.DataScopeFilter(requested)
	if err != nil {
		return "", connect.NewError(connect.CodeInvalidArgument,
			errors.New("scope must be curated, usable or test"))
	}
	if need := tokenScopeFor[name]; !slices.Contains(c.Scopes, need) {
		return "", connect.NewError(connect.CodePermissionDenied,
			fmt.Errorf("this token does not hold the scope %s", need))
	}
	return name, nil
}

// queryScope resolves the scope a QueryPm request asked for, as
// scopeFor does, and says whether the token may only be answered in
// summaries (FR-PMD-21): one that holds pmw.read.aggregate and not
// pmw.read.curated. Such a token reads the curated scope and no other.
func (h *PmData) queryScope(c *ServiceCaller, requested string) (scope string, summaries bool, err error) {
	if servicetoken.ReadsRows(c.Scopes) {
		scope, err = h.scopeFor(c, requested)
		return scope, false, err
	}
	name, _, err := pmworkflow.DataScopeFilter(requested)
	if err != nil {
		return "", false, connect.NewError(connect.CodeInvalidArgument,
			errors.New("scope must be curated, usable or test"))
	}
	if name != pmworkflow.DataScopeCurated || !slices.Contains(c.Scopes, servicetoken.ScopeAggregate) {
		return "", false, connect.NewError(connect.CodePermissionDenied,
			fmt.Errorf("this token does not hold the scope %s", tokenScopeFor[name]))
	}
	return name, true, nil
}

// withheld is the columns a token may not read: every column of the
// codebook that needs a scope the token does not hold. Today that is
// the company's name and key, for a token without pmw.read.company
// (FR-PMD-17). It is worked out from the codebook, so what the codebook
// says a column needs and what the API serves cannot disagree.
//
// A token that reads summaries only reads no column as a row. For it
// this is the columns a grouped query of its may not name (rowsOnly).
func withheld(c *ServiceCaller) []string {
	summaries := !servicetoken.ReadsRows(c.Scopes)
	var out []string
	for _, name := range pmdDatasetOrder {
		for _, col := range pmdColumns[name] {
			keep := slices.Contains(c.Scopes, col.needs())
			if summaries {
				keep = !col.rowsOnly()
			}
			if !keep && !slices.Contains(out, col.name) {
				out = append(out, col.name)
			}
		}
	}
	return out
}

// readable is the data scopes a token holds, in the vocabulary's order.
// A token that reads summaries only reads them of the curated scope.
func readable(c *ServiceCaller) []string {
	var out []string
	for _, name := range pmworkflow.DataScopes {
		if slices.Contains(c.Scopes, tokenScopeFor[name]) {
			out = append(out, name)
		}
	}
	if len(out) == 0 && slices.Contains(c.Scopes, servicetoken.ScopeAggregate) {
		out = append(out, pmworkflow.DataScopeCurated)
	}
	return out
}

func (h *PmData) fail(what string, err error) error {
	if errors.Is(err, pmworkflow.ErrInvalid) {
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	h.log.Error("pm data: "+what+" failed", slog.String("error", err.Error()))
	return connect.NewError(connect.CodeInternal, errors.New(what+" failed"))
}

// tooLarge refuses a response past the size cap, telling the caller
// what to do about it.
func tooLarge() error {
	return connect.NewError(connect.CodeResourceExhausted, fmt.Errorf(
		"the response is over %d MB; ask for fewer rows with page_size, or name respondents with respondent_ids",
		pmdMaxResponseBytes>>20))
}

// GetPmDataManifest says what the token can read.
func (h *PmData) GetPmDataManifest(
	ctx context.Context,
	_ *connect.Request[v1.GetPmDataManifestRequest],
) (*connect.Response[v1.GetPmDataManifestResponse], error) {
	c, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	cfg := h.auth.Config()
	out := &v1.GetPmDataManifestResponse{
		Token: &v1.PmDataToken{
			Id: c.ID, Name: c.Name, Scopes: c.Scopes,
			ExpiresAt: timestamppb.New(c.ExpiresAt.UTC()),
		},
		CurrentFormVersion:    h.instrument.FormVersion,
		CurrentConsentVersion: h.instrument.ConsentVersion,
		Limits: &v1.PmDataLimits{
			DefaultPageSize:   pmdDefaultPage,
			MaxPageSize:       pmdMaxPage,
			RequestsPerMinute: int32(cfg.PerMinute),
			ExportsPerMinute:  int32(cfg.ExportsPerMinute),
			MaxRespondentIds:  pmdMaxRespondentIDs,
			MaxResponseBytes:  pmdMaxResponseBytes,

			MaxSelectColumns:  pmquery.MaxSelect,
			MaxConditions:     pmquery.MaxConditions,
			MaxConditionDepth: pmquery.MaxDepth,
			MaxInValues:       pmquery.MaxInValues,
			MaxOrderKeys:      pmquery.MaxOrderKeys,
			MaxQueryMillis:    int32(pmdQueryTimeout.Milliseconds()),
			PageTokenSeconds:  int32(pmquery.PageTokenLife.Seconds()),

			MinGroupSize:     int32(cfg.MinGroupSize),
			MaxGroupKeys:     pmquery.MaxGroupKeys,
			MaxMeasures:      pmquery.MaxMeasures,
			MaxLimitPerGroup: pmquery.MaxLimitPerGroup,
			MaxBinEdges:      pmquery.MaxBinEdges,
			MaxPartitionKeys: pmquery.MaxPartitionKeys,
		},
		CodebookVersion: pmdCodebookVersion,
		SummariesOnly:   !servicetoken.ReadsRows(c.Scopes),
	}
	for _, name := range pmdDatasetOrder {
		cols, err := h.users.PMWDataColumns(ctx, name)
		if err != nil {
			return nil, h.fail("manifest", err)
		}
		// The columns this token's rows carry: the view's, less what it
		// may not read.
		held := withheld(c)
		cols = slices.DeleteFunc(cols, func(col string) bool { return slices.Contains(held, col) })
		out.Datasets = append(out.Datasets, &v1.PmDataDataset{Name: name, Columns: cols})
	}
	scopes := readable(c)
	for _, scope := range scopes {
		counts, err := h.users.PMWDataCounts(ctx, scope)
		if err != nil {
			return nil, h.fail("manifest", err)
		}
		for _, status := range []string{"accepted", "hold", "unreviewed"} {
			n, ok := counts[status]
			// A count is an answer too. A token that reads summaries only
			// is told none that is under the minimum group size, as no
			// query of its would be.
			if !ok || (out.SummariesOnly && n < cfg.MinGroupSize) {
				continue
			}
			out.Counts = append(out.Counts, &v1.PmDataCount{Scope: scope, Status: status, Respondents: int32(n)})
		}
	}
	forms, consents, maxUpdated, err := h.users.PMWDataVersions(ctx, scopes)
	if err != nil {
		return nil, h.fail("manifest", err)
	}
	if out.SummariesOnly {
		if forms, consents, maxUpdated, err = h.versionsOfEnough(ctx, cfg.MinGroupSize, maxUpdated); err != nil {
			return nil, h.fail("manifest", err)
		}
	}
	out.FormVersions, out.ConsentVersions = forms, consents
	if maxUpdated != nil {
		out.MaxUpdatedAt = timestamppb.New(maxUpdated.UTC())
	}
	return connect.NewResponse(out), nil
}

// versionsOfEnough is what a token that reads summaries only is told of
// the versions among the accepted responses: the form versions at
// least k of them answered, those versions' consent versions, and when
// a response last changed if there are k responses at all. That a few
// respondents answered a version, and when one of a few last changed,
// are answers about them, and such a token is given none (FR-PMD-21).
func (h *PmData) versionsOfEnough(ctx context.Context, k int, changed *time.Time) (forms, consents []string, maxUpdated *time.Time, err error) {
	counts, err := h.users.PMWVersionCounts(ctx, pmworkflow.DataScopeCurated)
	if err != nil {
		return nil, nil, nil, err
	}
	versions, err := h.codebookVersions(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	total := 0
	for _, c := range counts {
		total += c.Respondents
	}
	for _, v := range versions {
		if counts[v.form].Respondents < k {
			continue
		}
		forms = append(forms, v.form)
		if !slices.Contains(consents, v.consent) {
			consents = append(consents, v.consent)
		}
	}
	slices.Sort(forms)
	slices.Sort(consents)
	if total >= k {
		maxUpdated = changed
	}
	return forms, consents, maxUpdated, nil
}

// pmdDatasetOrder is the datasets as the manifest lists them.
var pmdDatasetOrder = []string{"respondents", "tasks", "tools", "time_split", "open_answers", "answers"}

// ListPmRespondents returns one page of respondents at a scope.
func (h *PmData) ListPmRespondents(
	ctx context.Context,
	req *connect.Request[v1.ListPmRespondentsRequest],
) (*connect.Response[v1.ListPmRespondentsResponse], error) {
	c, err := h.rowCaller(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	scope, err := h.scopeFor(c, m.GetScope())
	if err != nil {
		return nil, err
	}
	limit, after, err := pageArgs(m.GetPageSize(), m.GetPageToken())
	if err != nil {
		return nil, err
	}
	if len(m.GetFormVersion()) > 64 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("form_version is too long"))
	}
	var since *time.Time
	if m.GetUpdatedSince() != nil {
		t := m.GetUpdatedSince().AsTime()
		since = &t
	}
	rows, next, err := h.users.PMWDataPage(ctx, scope, since, m.GetFormVersion(), after, limit, withheld(c))
	if err != nil {
		return nil, h.fail("list", err)
	}
	out := &v1.ListPmRespondentsResponse{RowCount: int32(len(rows)), NextPageToken: encodeCursor(next)}
	if out.Rows, err = structs(rows); err != nil {
		return nil, h.fail("list", err)
	}
	if proto.Size(out) > h.maxBytes {
		return nil, tooLarge()
	}
	return connect.NewResponse(out), nil
}

// GetPmRespondent returns one respondent, every dataset nested.
func (h *PmData) GetPmRespondent(
	ctx context.Context,
	req *connect.Request[v1.GetPmRespondentRequest],
) (*connect.Response[v1.GetPmRespondentResponse], error) {
	c, err := h.rowCaller(ctx)
	if err != nil {
		return nil, err
	}
	id := strings.ToLower(strings.TrimSpace(req.Msg.GetRespondentId()))
	// One answer for every id the token cannot read, well formed or
	// not: not found. An id that is excluded, withdrawn, outside the
	// token's scopes or simply mistyped is told apart by nothing.
	notFound := connect.NewError(connect.CodeNotFound, errors.New("no such respondent"))
	if !pmworkflow.ValidPublicID(id) {
		return nil, notFound
	}
	doc, err := h.users.PMWDataRespondent(ctx, readable(c), id, withheld(c))
	if errors.Is(err, users.ErrNotFound) {
		return nil, notFound
	}
	if err != nil {
		return nil, h.fail("get", err)
	}
	s, err := structpb.NewStruct(plain(doc))
	if err != nil {
		return nil, h.fail("get", err)
	}
	return connect.NewResponse(&v1.GetPmRespondentResponse{Respondent: s}), nil
}

// ExportPmDataset returns a dataset as a file.
func (h *PmData) ExportPmDataset(
	ctx context.Context,
	req *connect.Request[v1.ExportPmDatasetRequest],
) (*connect.Response[v1.ExportPmDatasetResponse], error) {
	c, err := h.rowCaller(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	scope, err := h.scopeFor(c, m.GetScope())
	if err != nil {
		return nil, err
	}
	if m.GetDataset() != "all" {
		if _, ok := pmworkflow.Datasets[m.GetDataset()]; !ok {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New(
				"dataset must be respondents, tasks, tools, time_split, open_answers, answers or all"))
		}
	}
	format := m.GetFormat()
	if format != "" && format != "csv" && format != "json" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("format must be csv or json"))
	}
	ids, err := respondentIDs(m.GetRespondentIds())
	if err != nil {
		return nil, err
	}
	ds, err := h.users.PMWDataExport(ctx, m.GetDataset(), scope, format, ids, withheld(c))
	if err != nil {
		return nil, h.fail("export", err)
	}
	if len(ds.Content) > h.maxBytes {
		return nil, tooLarge()
	}
	return connect.NewResponse(&v1.ExportPmDatasetResponse{
		ContentType: ds.ContentType,
		Filename:    ds.Filename,
		Data:        []byte(ds.Content),
		RowCount:    int32(ds.Rows),
	}), nil
}

// respondentIDs checks a request's ids: at most the cap, each one the
// shape of an id. An id of the right shape that the scope does not
// hold simply matches nothing, as in GetPmRespondent.
func respondentIDs(in []string) ([]string, error) {
	if len(in) > pmdMaxRespondentIDs {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("at most %d respondent_ids in one request", pmdMaxRespondentIDs))
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		id := strings.ToLower(strings.TrimSpace(raw))
		if !pmworkflow.ValidPublicID(id) {
			return nil, connect.NewError(connect.CodeInvalidArgument,
				errors.New("a respondent id is pmw_ and twelve letters and digits"))
		}
		out = append(out, id)
	}
	return out, nil
}

// GetPmInstrument returns a stored instrument.
func (h *PmData) GetPmInstrument(
	ctx context.Context,
	req *connect.Request[v1.GetPmInstrumentRequest],
) (*connect.Response[v1.GetPmInstrumentResponse], error) {
	if _, err := h.rowCaller(ctx); err != nil {
		return nil, err
	}
	version := strings.TrimSpace(req.Msg.GetFormVersion())
	if len(version) > 64 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("form_version is too long"))
	}
	in, err := h.users.PMWInstrument(ctx, version)
	if errors.Is(err, users.ErrNotFound) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New(
			"no instrument is stored under that form version; one is stored with the first response it collects"))
	}
	if err != nil {
		return nil, h.fail("instrument", err)
	}
	def := &structpb.Struct{}
	if err := def.UnmarshalJSON(in.Definition); err != nil {
		return nil, h.fail("instrument", err)
	}
	return connect.NewResponse(&v1.GetPmInstrumentResponse{
		FormVersion:    in.FormVersion,
		ConsentVersion: in.ConsentVersion,
		Definition:     def,
		FirstServedAt:  timestamppb.New(in.FirstServedAt.UTC()),
	}), nil
}

// ListPmRemovals returns one page of the ids that have left a scope.
func (h *PmData) ListPmRemovals(
	ctx context.Context,
	req *connect.Request[v1.ListPmRemovalsRequest],
) (*connect.Response[v1.ListPmRemovalsResponse], error) {
	c, err := h.rowCaller(ctx)
	if err != nil {
		return nil, err
	}
	m := req.Msg
	scope, err := h.scopeFor(c, m.GetScope())
	if err != nil {
		return nil, err
	}
	limit, after, err := pageArgs(m.GetPageSize(), m.GetPageToken())
	if err != nil {
		return nil, err
	}
	var since *time.Time
	if m.GetSince() != nil {
		t := m.GetSince().AsTime()
		since = &t
	}
	rows, next, err := h.users.PMWRemovals(ctx, scope, since, after, limit)
	if err != nil {
		return nil, h.fail("removals", err)
	}
	out := &v1.ListPmRemovalsResponse{RowCount: int32(len(rows)), NextPageToken: encodeCursor(next)}
	if out.Rows, err = structs(rows); err != nil {
		return nil, h.fail("removals", err)
	}
	return connect.NewResponse(out), nil
}

// pageArgs reads a page size and a page token off a request.
func pageArgs(size int32, token string) (int, *users.PMWCursor, error) {
	if size < 0 || size > pmdMaxPage {
		return 0, nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("page_size is 1 to %d", pmdMaxPage))
	}
	limit := int(size)
	if limit == 0 {
		limit = pmdDefaultPage
	}
	after, err := decodeCursor(token)
	if err != nil {
		return 0, nil, connect.NewError(connect.CodeInvalidArgument,
			errors.New("page_token is not one this API issued"))
	}
	return limit, after, nil
}

// A page token is a cursor in base64: opaque to the caller, and holding
// nothing but the place it marks, so it grants nothing. The scope is
// checked on every call from the request, never from the token.
type pageCursor struct {
	T string `json:"t"`
	I string `json:"i"`
}

func encodeCursor(c *users.PMWCursor) string {
	if c == nil {
		return ""
	}
	b, _ := json.Marshal(pageCursor{T: c.At.UTC().Format(time.RFC3339Nano), I: c.ID})
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(token string) (*users.PMWCursor, error) {
	if token == "" {
		return nil, nil
	}
	if len(token) > 256 {
		return nil, errors.New("page token too long")
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return nil, err
	}
	var pc pageCursor
	if err := json.Unmarshal(b, &pc); err != nil {
		return nil, err
	}
	at, err := time.Parse(time.RFC3339Nano, pc.T)
	if err != nil {
		return nil, err
	}
	if !pmworkflow.ValidPublicID(pc.I) {
		return nil, errors.New("page token id")
	}
	return &users.PMWCursor{At: at, ID: pc.I}, nil
}

// structs turns row objects into protobuf Structs.
func structs(rows []map[string]any) ([]*structpb.Struct, error) {
	out := make([]*structpb.Struct, 0, len(rows))
	for _, row := range rows {
		s, err := structpb.NewStruct(plain(row))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// plain makes a row object safe for structpb, which takes JSON's types
// and little else. The views hand back those already, apart from the
// odd numeric or byte value a driver decodes its own way; anything
// unrecognised becomes its text, which is how the CSV carries it.
func plain(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = plainValue(v)
	}
	return out
}

func plainValue(v any) any {
	switch t := v.(type) {
	case nil, bool, string, float64, float32,
		int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return t
	case time.Time:
		return t.UTC().Format(time.RFC3339)
	case []byte:
		return string(t)
	case map[string]any:
		return plain(t)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = plainValue(e)
		}
		return out
	case []map[string]any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = plain(e)
		}
		return out
	default:
		return fmt.Sprint(t)
	}
}
