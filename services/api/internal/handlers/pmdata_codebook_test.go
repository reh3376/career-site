package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/reh3376/career-site/services/api/internal/pmworkflow"
	"github.com/reh3376/career-site/services/api/internal/users"
)

// The whitelist is the views: every column a view gives is described,
// in the view's order, and nothing is described that a view does not
// give. A column added to a view without a description here fails this,
// so it is never served undescribed.
func TestTheCodebookListsEveryColumnOfEveryView(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is unset in CI: the database-backed tests would skip silently")
		}
		t.Skip("TEST_DATABASE_URL not set; skipping the database-backed path")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	repo := users.New(pool)

	if len(pmdColumns) != len(pmworkflow.Datasets) || len(pmdDatasetOrder) != len(pmworkflow.Datasets) {
		t.Fatalf("%d datasets described, %d in the manifest's order, %d served", len(pmdColumns), len(pmdDatasetOrder), len(pmworkflow.Datasets))
	}
	for _, name := range pmdDatasetOrder {
		view, err := repo.PMWDataColumns(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		var described []string
		for _, c := range pmdColumns[name] {
			described = append(described, c.name)
		}
		if !slices.Equal(view, described) {
			t.Errorf("%s: the view gives\n  %v\nthe codebook describes\n  %v", name, view, described)
		}
		if pmdDatasetText[name] == "" {
			t.Errorf("%s has no description of its rows", name)
		}
	}
}

// The codebook version names the columns and their rules. Change a
// column, its type or what a query may do with it, and this fails until
// pmdCodebookVersion is bumped and the new fingerprint is pinned beside
// it. Descriptions and allowed values are not in it: they can be
// corrected, and the values follow the form version asked about.
func TestTheCodebookVersionNamesItsColumns(t *testing.T) {
	pinned := map[string]string{
		// pmw-codebook-1 was the six datasets before the company columns.
		"pmw-codebook-2": "267fca8b2922ded2",
	}
	want, ok := pinned[pmdCodebookVersion]
	if !ok {
		t.Fatalf("pmdCodebookVersion %q has no pinned fingerprint", pmdCodebookVersion)
	}
	if got := codebookFingerprint(); got != want {
		t.Errorf("the codebook's columns changed (fingerprint %s, pinned %s): bump pmdCodebookVersion and pin %s beside it",
			got, want, got)
	}
}

func codebookFingerprint() string {
	h := sha256.New()
	for _, name := range pmdDatasetOrder {
		for _, c := range pmdColumns[name] {
			fmt.Fprintf(h, "%s.%s|%s|%t|%t|%t|%t|%t|%t|%s|%s|%s\n", name, c.name, c.typ, c.nullable, c.freeText, c.ordered,
				c.groupable(), c.values != nil, c.identifying, c.needs(), strings.Join(c.operators(), ","), strings.Join(c.measures(), ","))
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Nothing the API holds back has a column: no follow-up address, no
// curator's note or name, no address or browser.
func TestTheCodebookDescribesNothingPrivate(t *testing.T) {
	bannedNames := []string{"review_note", "reviewed_by"}
	bannedParts := []string{"email", "contact", "followup", "reviewer", "curator", "ip", "agent", "session", "address"}
	for name, cols := range pmdColumns {
		for _, c := range cols {
			parts := strings.Split(c.name, "_")
			if slices.Contains(bannedNames, c.name) || slices.ContainsFunc(parts, func(p string) bool { return slices.Contains(bannedParts, p) }) {
				t.Errorf("%s.%s looks like something the API holds back", name, c.name)
			}
		}
	}
}

// Every column says what it is and follows the rules a query engine
// will rely on.
func TestEveryColumnHasItsRules(t *testing.T) {
	vocab := &pmdVocab{formVersions: []string{"v1"}, consentVersions: []string{"c1"}, items: pmworkflow.Current.Codebook()}
	types := []string{colString, colInt, colNumber, colBool, colTime, colEnum}
	for name, cols := range pmdColumns {
		seen := map[string]bool{}
		for _, c := range cols {
			where := name + "." + c.name
			if seen[c.name] {
				t.Errorf("%s twice", where)
			}
			seen[c.name] = true
			if !slices.Contains(types, c.typ) {
				t.Errorf("%s: type %q", where, c.typ)
			}
			if !strings.HasSuffix(c.desc, ".") || len(c.desc) < 12 {
				t.Errorf("%s: description %q", where, c.desc)
			}
			if c.freeText && (c.typ != colString || c.groupable()) {
				t.Errorf("%s: free text must be a string and never a group key", where)
			}
			if c.typ == colEnum && (c.values == nil || len(c.values(vocab)) == 0) {
				t.Errorf("%s: an enum with no values", where)
			}
			if c.ordered && c.values == nil {
				t.Errorf("%s: ordered with no values to order", where)
			}
			pc, err := c.proto(vocab)
			if err != nil {
				t.Errorf("%s: %v", where, err)
				continue
			}
			if !pc.Sortable || !pc.Filterable || len(pc.Operators) < 6 || len(pc.Measures) == 0 {
				t.Errorf("%s: %+v", where, pc)
			}
			// What can name a firm needs the company scope, and nothing
			// else does: every other column is read with curated.
			wantScope := "pmw.read.curated"
			if c.name == "company_name" || c.name == "company_key" {
				wantScope = "pmw.read.company"
			}
			if pc.Scope != wantScope || pc.Identifying != (wantScope == "pmw.read.company") {
				t.Errorf("%s: scope %s, identifying %t", where, pc.Scope, pc.Identifying)
			}
			if c.typ == colString && !slices.Contains(pc.Operators, "contains") {
				t.Errorf("%s: text without contains", where)
			}
			if (c.typ == colBool || (c.typ == colEnum && !c.ordered)) && slices.Contains(pc.Operators, "lt") {
				t.Errorf("%s: a range on something with no order", where)
			}
		}
		if cols[0].name != "user_id" || cols[0].groupable() {
			t.Errorf("%s: user_id first, and never a group key", name)
		}
		// Every dataset ends with the company: the group every token
		// reads, then the two that say which firm.
		n := len(cols)
		if cols[n-3].name != "company_group" || cols[n-2].name != "company_name" || cols[n-1].name != "company_key" {
			t.Errorf("%s does not end with the three company columns", name)
		}
		if !cols[n-3].groupable() || cols[n-2].groupable() || !cols[n-1].groupable() {
			t.Errorf("%s: the group and the key are group keys, the typed name is not", name)
		}
	}
	// The ranges the form offers are ordered as the form offers them.
	for _, c := range pmdColumns["respondents"] {
		if c.name == "firm_size" && !slices.Equal(anyOf(pmworkflow.Current.FirmSizes), c.values(vocab)) {
			t.Errorf("firm_size values %v, the form offers %v", c.values(vocab), pmworkflow.Current.FirmSizes)
		}
	}
}

// What the survey page is given is what the codebook reads back out of
// the stored copy: the definition the submit path stores is this same
// message, so a version's codebook is the form its respondents saw.
func TestTheStoredFormReadsBackAsTheServedCodebook(t *testing.T) {
	in := pmworkflow.Current
	def, err := protojson.Marshal((&PmWorkflow{instrument: &in}).formProto())
	if err != nil {
		t.Fatal(err)
	}
	got, err := pmworkflow.CodebookFromDefinition(def)
	if err != nil {
		t.Fatal(err)
	}
	want := in.Codebook()
	if len(got) != len(want) {
		t.Fatalf("%d items read back, %d served", len(got), len(want))
	}
	for i := range want {
		if fmt.Sprintf("%+v", got[i]) != fmt.Sprintf("%+v", want[i]) {
			t.Errorf("item %d: read back %+v, served %+v", i, got[i], want[i])
		}
	}
}

// An item followed through the versions: added in the first that asks
// it, then same, reworded or moved, and removed once in the version
// that drops it. A stand-in with no form in it changes nothing.
func TestCodebookItemsFollowAnItemThroughVersions(t *testing.T) {
	task := func(id, section, text string) pmworkflow.CodebookItem {
		return pmworkflow.CodebookItem{ID: id, Kind: pmworkflow.KindTask, SectionID: section, Text: text, HoursUnit: "hours per week"}
	}
	versions := []pmdVersion{
		{form: "v1", items: []pmworkflow.CodebookItem{task("D01", "daily", "Inbox"), task("D02", "daily", "Calls"), task("D03", "daily", "Walk")}},
		{form: "stand-in"},
		{form: "v2", items: []pmworkflow.CodebookItem{task("D01", "daily", "Inbox"), task("D02", "daily", "Phone calls"), task("D03", "weekly", "Walk")}},
		{form: "v3", items: []pmworkflow.CodebookItem{task("D04", "daily", "Lunch"), task("D01", "daily", "Inbox"), task("D03", "weekly", "Walk")}},
		{form: "v4", items: []pmworkflow.CodebookItem{task("D04", "daily", "Lunch"), task("D01", "daily", "Inbox"), task("D03", "weekly", "Walk")}},
	}
	items := codebookItems(versions)
	got := map[string]string{}
	var order []string
	for _, it := range items {
		order = append(order, it.CanonicalId)
		var steps []string
		for _, v := range it.Versions {
			steps = append(steps, v.FormVersion+":"+v.Change)
		}
		got[it.CanonicalId] = strings.Join(steps, " ")
	}
	want := map[string]string{
		"task.D01": "v1:added v2:same v3:same v4:same",
		"task.D02": "v1:added v2:reworded v3:removed",
		"task.D03": "v1:added v2:moved v3:same v4:same",
		"task.D04": "v3:added v4:same",
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: %s, want %s", id, got[id], w)
		}
	}
	if strings.Join(order, " ") != "task.D04 task.D01 task.D03 task.D02" {
		t.Errorf("order %v: the newest version's order, then what it no longer asks", order)
	}
	for _, it := range items {
		last := it.Versions[len(it.Versions)-1]
		if last.Change == pmworkflow.ChangeRemoved && (last.Text != "" || last.ItemId == "") {
			t.Errorf("%s removed entry %+v", it.CanonicalId, last)
		}
	}
}

// The minimum group size is five unless set, and never below three: a
// group of one or two is a person, whatever the setting says.
func TestTheMinimumGroupSizeIsNeverBelowThree(t *testing.T) {
	for set, want := range map[int]int{0: 5, -1: 5, 1: 3, 2: 3, 3: 3, 7: 7} {
		if got := NewServiceAuth(nil, nil, ServiceAuthConfig{MinGroupSize: set}).Config().MinGroupSize; got != want {
			t.Errorf("PMD_MIN_GROUP_SIZE=%d gives %d, want %d", set, got, want)
		}
	}
}

// A token is withheld exactly the columns whose scope it lacks: the
// company's name and key without pmw.read.company, nothing with it.
func TestATokenIsWithheldWhatItsScopesDoNotCover(t *testing.T) {
	without := withheld(&ServiceCaller{Scopes: []string{"pmw.read.curated", "pmw.read.usable", "pmw.read.test"}})
	if !slices.Equal(without, []string{"company_name", "company_key"}) {
		t.Errorf("without the company scope a token is withheld %v", without)
	}
	if with := withheld(&ServiceCaller{Scopes: []string{"pmw.read.curated", "pmw.read.company"}}); len(with) != 0 {
		t.Errorf("with the company scope a token is still withheld %v", with)
	}
	// The scope adds columns and never rows: it is not a data scope.
	if got := readable(&ServiceCaller{Scopes: []string{"pmw.read.curated", "pmw.read.company"}}); !slices.Equal(got, []string{"curated"}) {
		t.Errorf("the company scope opened the data scopes %v", got)
	}
}
