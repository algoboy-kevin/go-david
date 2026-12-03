package cards

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mustParse(t *testing.T, data string) Document {
	t.Helper()
	doc, err := Parse([]byte(data))
	if err != nil {
		t.Fatalf("Parse(%s) = %v", data, err)
	}
	return doc
}

// TestParseIsStrict covers the A9 object shape: schema, one product header and
// the parser's ignore/refuse rules.
func TestParseIsStrict(t *testing.T) {
	tests := []struct {
		name      string
		data      string
		wantRefs  []string
		wantCites bool
		wantErr   string
	}{
		{
			name:      "one card with product header",
			data:      `{"schema":1,"cards":[{"id":"c1","board":"b","title":"T","status":"running","body":"text\nproduct: F8 R21 R14.1 junk\n"}]}`,
			wantRefs:  []string{"F8", "R21", "R14.1"},
			wantCites: true,
		},
		{
			name: "card without product line",
			data: `{"schema":1,"cards":[{"id":"c1","status":"running","body":"no link"}]}`,
		},
		{
			name: "empty cards array",
			data: `{"schema":1,"cards":[]}`,
		},
		{
			name:    "second product line",
			data:    `{"schema":1,"cards":[{"id":"c1","status":"running","body":"product: F8\nproduct: R14"}]}`,
			wantErr: "second product:",
		},
		{
			name:    "unknown top-level key",
			data:    `{"schema":1,"cards":[],"junk":1}`,
			wantErr: "junk",
		},
		{
			name:    "unsupported schema",
			data:    `{"schema":2,"cards":[]}`,
			wantErr: "schema: 2 is unsupported",
		},
		{
			name:    "missing cards",
			data:    `{"schema":1}`,
			wantErr: "cards: missing array",
		},
		{
			name:    "cards not an array",
			data:    `{"schema":1,"cards":{}}`,
			wantErr: "must be an array",
		},
		{
			name:    "two JSON objects",
			data:    `{"schema":1,"cards":[]} {"schema":1,"cards":[]}`,
			wantErr: "more than one JSON object",
		},
		{
			name:    "missing id",
			data:    `{"schema":1,"cards":[{"status":"running","body":""}]}`,
			wantErr: "cards[0].id",
		},
		{
			name:    "missing status",
			data:    `{"schema":1,"cards":[{"id":"c1","body":""}]}`,
			wantErr: "cards[0].status",
		},
		{
			name:    "missing body",
			data:    `{"schema":1,"cards":[{"id":"c1","status":"running"}]}`,
			wantErr: "cards[0].body",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse([]byte(tt.data))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Parse error = %v, want one containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse = %v", err)
			}
			if len(doc.Cards) == 0 && tt.wantCites {
				t.Fatal("no cards parsed, want one citing card")
			}
			if len(doc.Cards) > 0 {
				if doc.Cards[0].Cites != tt.wantCites {
					t.Errorf("Cites = %v, want %v", doc.Cards[0].Cites, tt.wantCites)
				}
				if !reflect.DeepEqual(doc.Cards[0].Refs, tt.wantRefs) && tt.wantRefs != nil {
					t.Errorf("Refs = %v, want %v", doc.Cards[0].Refs, tt.wantRefs)
				}
			}
		})
	}
}

// multiDoc is the A9-style synthetic case: four cards, three citing items,
// active and inactive cards, a spec already at verified and one card with no
// product line.
const multiDoc = `{"schema":1,"cards":[
 {"id":"c1","board":"board-a","title":"Reconnect","status":"running","body":"work\nproduct: F8 R14\n"},
 {"id":"c2","board":"board-a","title":"Contract","status":"todo","body":"product: S4\n"},
 {"id":"c3","board":"board-b","title":"Wrap up","status":"done","body":"product: R20 F9 S7\n"},
 {"id":"c4","board":"board-b","title":"No link","status":"running","body":"nothing to cite\n"}
]}`

var multiStored = map[string]string{
	"R14": "approved", "F8": "planned", "S4": "approved",
	"R20": "in_progress", "F9": "in_progress", "S7": "verified",
}

var multiStatuses = map[string]string{
	"running": "active", "todo": "active", "done": "inactive",
}

func multiReport(t *testing.T) Report {
	t.Helper()
	doc := mustParse(t, multiDoc)
	return Analyze(doc, multiStored, func(s string) bool { return IsActive(s, multiStatuses) })
}

// TestAnalyzeMultipleCards pins the card counts, per-card implied states,
// proposal order, the stored-newer count and the zero-writes invariant.
func TestAnalyzeMultipleCards(t *testing.T) {
	report := multiReport(t)
	if len(report.Cards) != 4 || report.CitingCards != 3 {
		t.Fatalf("cards = %d, citing = %d; want 4 and 3", len(report.Cards), report.CitingCards)
	}
	wantActive := []bool{true, true, false, true}
	wantCites := []bool{true, true, true, false}
	wantImplied := [][]string{{"in_progress"}, {}, {"done", "shipped", "implemented"}, {}}
	for i, card := range report.Cards {
		if card.Active != wantActive[i] || card.Cites != wantCites[i] {
			t.Errorf("card %d = active %v cites %v, want %v %v", i, card.Active, card.Cites, wantActive[i], wantCites[i])
		}
		if !reflect.DeepEqual(card.Implied, wantImplied[i]) {
			t.Errorf("card %d implied = %v, want %v", i, card.Implied, wantImplied[i])
		}
	}
	want := []Proposal{
		{Ref: "F8", From: "planned", To: "in_progress", CardID: "c1", CardStatus: "running"},
		{Ref: "R14", From: "approved", To: "in_progress", CardID: "c1", CardStatus: "running"},
		{Ref: "R20", From: "in_progress", To: "done", CardID: "c3", CardStatus: "done"},
		{Ref: "F9", From: "in_progress", To: "shipped", CardID: "c3", CardStatus: "done"},
	}
	if !reflect.DeepEqual(report.Proposals, want) {
		t.Errorf("proposals = %#v, want %#v", report.Proposals, want)
	}
	wantKinds := []Result{
		ResultProposal, ResultProposal, ResultNoMove,
		ResultProposal, ResultProposal, ResultStoredNewer,
	}
	var kinds []Result
	for _, line := range report.Lines {
		kinds = append(kinds, line.Result)
	}
	if !reflect.DeepEqual(kinds, wantKinds) {
		t.Errorf("line kinds = %v, want %v", kinds, wantKinds)
	}
	if report.StoredNewer != 1 || report.UnknownCards != 0 {
		t.Errorf("reconcile = %d newer, %d unknown cards; want 1 and 0", report.StoredNewer, report.UnknownCards)
	}
}

// TestAnalyzeUnknownItem pins the second card case: an unknown citation is a
// finding, counted once per card, while its known sibling still proposes.
func TestAnalyzeUnknownItem(t *testing.T) {
	doc := mustParse(t, `{"schema":1,"cards":[{"id":"c1","status":"running","body":"product: R99 R14"}]}`)
	report := Analyze(doc, map[string]string{"R14": "draft"}, nil)
	if report.UnknownCards != 1 {
		t.Errorf("UnknownCards = %d, want 1", report.UnknownCards)
	}
	if len(report.Proposals) != 1 || report.Proposals[0].Ref != "R14" {
		t.Errorf("proposals = %#v, want one R14 proposal", report.Proposals)
	}
	if report.Lines[0].Result != ResultUnknown || report.Lines[1].Result != ResultProposal {
		t.Errorf("line results = %v, want unknown then proposal", []Result{report.Lines[0].Result, report.Lines[1].Result})
	}
	code, message, fix, ok := Failure(report)
	if !ok || code != "unresolved_ref" || !strings.Contains(message, "R99") || fix == "" {
		t.Errorf("Failure = (%q,%q,%q,%v), want an unresolved_ref with a fix", code, message, fix, ok)
	}
}

// TestStatusMappingIsConfigurable is the discrimination point for a sync that
// ignores active_card_statuses: the same card must imply opposite states when
// its configured value changes.
func TestStatusMappingIsConfigurable(t *testing.T) {
	doc := mustParse(t, `{"schema":1,"cards":[{"id":"c2","status":"todo","body":"product: R7 S4"}]}`)
	stored := map[string]string{"R7": "in_progress", "S4": "draft"}
	tests := []struct {
		name       string
		statuses   map[string]string
		wantActive bool
		wantTo     []string
	}{
		// The VALUE is the vocabulary word: a status mapped to active is active,
		// one mapped to inactive (or not named at all) is not.
		{name: "mapped active", statuses: map[string]string{"todo": "active"}, wantActive: true, wantTo: nil},
		{name: "the word is case-insensitive", statuses: map[string]string{"todo": "ACTIVE"}, wantActive: true, wantTo: nil},
		{name: "mapped inactive", statuses: map[string]string{"todo": "inactive"}, wantActive: false, wantTo: []string{"done", "implemented"}},
		{name: "unlisted status is inactive", statuses: map[string]string{"in_progress": "active"}, wantActive: false, wantTo: []string{"done", "implemented"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := Analyze(doc, stored, func(s string) bool { return IsActive(s, tt.statuses) })
			if report.Cards[0].Active != tt.wantActive {
				t.Errorf("Active = %v, want %v", report.Cards[0].Active, tt.wantActive)
			}
			var to []string
			for _, p := range report.Proposals {
				to = append(to, p.To)
			}
			if !reflect.DeepEqual(to, tt.wantTo) && !(len(to) == 0 && len(tt.wantTo) == 0) {
				t.Errorf("proposal targets = %v, want %v", to, tt.wantTo)
			}
		})
	}
}

// TestDefaultActiveStatus pins the A9 default when no mapping is configured.
func TestDefaultActiveStatus(t *testing.T) {
	if !IsActive(DefaultActiveStatus, nil) || IsActive("todo", nil) {
		t.Fatalf("default mapping: running=%v todo=%v, want true and false", IsActive("running", nil), IsActive("todo", nil))
	}
}

// TestSyncNeverProposesVerified is the discrimination point for making sync
// propose a check-gated state: a verified spec is stored-newer, never a target.
func TestSyncNeverProposesVerified(t *testing.T) {
	doc := mustParse(t, `{"schema":1,"cards":[{"id":"c5","status":"done","body":"product: S7 S4"}]}`)
	report := Analyze(doc, map[string]string{"S7": "verified", "S4": "draft"}, func(s string) bool { return false })
	for _, p := range report.Proposals {
		if p.To == "verified" {
			t.Fatalf("sync proposed verified: %#v", p)
		}
	}
	if report.StoredNewer != 1 {
		t.Errorf("StoredNewer = %d, want 1 for S7 verified", report.StoredNewer)
	}
	if len(report.Proposals) != 1 || report.Proposals[0].Ref != "S4" || report.Proposals[0].To != "implemented" {
		t.Errorf("proposals = %#v, want only S4 -> implemented", report.Proposals)
	}
}

// Golden fixtures live under testdata/golden/sync. The renderer, not a test
// expectation written here, is the source of the pinned text and JSON bytes.
func TestSyncGoldens(t *testing.T) {
	goldenDir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", "sync"))
	if err != nil {
		t.Fatal(err)
	}
	unknownDoc := mustParse(t, `{"schema":1,"cards":[{"id":"c1","status":"running","body":"product: R99 R14"}]}`)
	unknownReport := Analyze(unknownDoc, map[string]string{"R14": "draft"}, nil)
	code, message, fix, _ := Failure(unknownReport)
	unknownJSON, err := RenderFailure(code, message, fix)
	if err != nil {
		t.Fatal(err)
	}
	activeDoc := mustParse(t, `{"schema":1,"cards":[{"id":"c2","status":"todo","body":"product: R7 S4"}]}`)
	activeStatuses := map[string]string{"todo": "active"}
	inactiveStatuses := map[string]string{"in_progress": "active"} // todo is not listed here
	stored := map[string]string{"R7": "in_progress", "S4": "draft"}
	activeReport := Analyze(activeDoc, stored, func(s string) bool { return IsActive(s, activeStatuses) })
	inactiveReport := Analyze(activeDoc, stored, func(s string) bool { return IsActive(s, inactiveStatuses) })
	inactiveJSON, err := RenderJSON(inactiveReport)
	if err != nil {
		t.Fatal(err)
	}
	multiJSON, err := RenderJSON(multiReport(t))
	if err != nil {
		t.Fatal(err)
	}
	emptyDoc := mustParse(t, `{"schema":1,"cards":[]}`)
	emptyReport := Analyze(emptyDoc, map[string]string{}, nil)
	emptyJSON, err := RenderJSON(emptyReport)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		got  string
	}{
		{name: "multi.txt", got: RenderText(multiReport(t))},
		{name: "multi.json", got: string(multiJSON) + "\n"},
		{name: "unknown.txt", got: RenderText(unknownReport)},
		{name: "unknown.json", got: string(unknownJSON) + "\n"},
		{name: "empty.txt", got: RenderText(emptyReport)},
		{name: "empty.json", got: string(emptyJSON) + "\n"},
		{name: "mapping-active.txt", got: RenderText(activeReport)},
		{name: "mapping-inactive.txt", got: RenderText(inactiveReport)},
		{name: "mapping-inactive.json", got: string(inactiveJSON) + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join(goldenDir, tt.name))
			if err != nil {
				t.Fatalf("read golden %s: %v", tt.name, err)
			}
			if tt.got != string(want) {
				t.Errorf("golden %s:\n got %q\nwant %q", tt.name, tt.got, string(want))
			}
		})
	}
}

// TestJSONEnvelopeShape pins the A8 surface for both a success and a finding.
func TestJSONEnvelopeShape(t *testing.T) {
	b, err := RenderJSON(multiReport(t))
	if err != nil {
		t.Fatal(err)
	}
	var success struct {
		Schema    int    `json:"schema"`
		Command   string `json:"command"`
		OK        bool   `json:"ok"`
		Cards     int    `json:"cards"`
		Citing    int    `json:"citing_items"`
		Writes    int    `json:"writes"`
		Reconcile struct {
			StoredStateNewer int `json:"stored_state_newer"`
			UnknownCards     int `json:"cards_cite_unknown_items"`
		} `json:"reconcile"`
	}
	if err := json.Unmarshal(b, &success); err != nil {
		t.Fatal(err)
	}
	if success.Schema != 1 || success.Command != "sync" || !success.OK || success.Cards != 4 || success.Citing != 3 || success.Writes != 0 {
		t.Errorf("success envelope = %+v", success)
	}
	if success.Reconcile.StoredStateNewer != 1 || success.Reconcile.UnknownCards != 0 {
		t.Errorf("reconcile = %+v", success.Reconcile)
	}
	fb, err := RenderFailure("unresolved_ref", "card c1 cites unknown item R99", "add it")
	if err != nil {
		t.Fatal(err)
	}
	var failure struct {
		Schema  int    `json:"schema"`
		Command string `json:"command"`
		OK      bool   `json:"ok"`
		Error   *struct {
			Code, Message, Fix string
		} `json:"error"`
	}
	if err := json.Unmarshal(fb, &failure); err != nil {
		t.Fatal(err)
	}
	if failure.Schema != 1 || failure.Command != "sync" || failure.OK || failure.Error == nil || failure.Error.Code != "unresolved_ref" || failure.Error.Fix == "" {
		t.Errorf("failure envelope = %+v", failure)
	}
}

// TestParseBareArrayMatchesObject is R35.1's decoder half: the array
// `hermes kanban list --json` emits and the schema:1 object decode to the same
// document, so sync cannot reconcile them differently.
func TestParseBareArrayMatchesObject(t *testing.T) {
	array := `[
	 {"id":"c1","board":"b","title":"T","status":"todo","body":"work\nproduct: F8 R14.1 junk\n"},
	 {"id":"c2","status":"done","body":"nothing to cite\n"},
	 {"id":"c3","status":"running","body":"product: S4","extra":"ignored"}
	]`
	object := `{"schema":1,"cards":` + array + `}`
	got := mustParse(t, array)
	want := mustParse(t, object)
	if got.Schema != 1 {
		t.Errorf("array schema = %d, want 1", got.Schema)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("array document = %#v, want object document %#v", got, want)
	}
	if doc := mustParse(t, `[]`); doc.Schema != 1 || len(doc.Cards) != 0 {
		t.Errorf("empty array = %#v, want schema 1 with no cards", doc)
	}
}

// TestParseArrayIsStrict pins that the array path keeps the per-card rules.
func TestParseArrayIsStrict(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr string
	}{
		{name: "empty input", data: "  \n", wantErr: "empty input"},
		{name: "missing id", data: `[{"status":"running","body":""}]`, wantErr: "cards[0].id"},
		{name: "missing body", data: `[{"id":"c1","status":"running"}]`, wantErr: "cards[0].body"},
		{name: "second product line", data: `[{"id":"c1","status":"running","body":"product: R1\nproduct: R2"}]`, wantErr: "second product:"},
		{name: "trailing value", data: `[] []`, wantErr: "more than one JSON value"},
		{name: "not an array of cards", data: `[1]`, wantErr: "cards JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Parse([]byte(tt.data)); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Parse(%q) = %v, want one containing %q", tt.data, err, tt.wantErr)
			}
		})
	}
}

// TestGateFailureOnlyCountsActiveUncited is R35.3: --gate uses the same active
// status mapping Analyze does, so an inactive uncited card is not a finding.
func TestGateFailureOnlyCountsActiveUncited(t *testing.T) {
	doc := mustParse(t, `[{"id":"c1","status":"todo","body":"no link"},{"id":"c2","status":"done","body":"no link"}]`)
	active := map[string]string{"todo": "active"}
	report := Analyze(doc, map[string]string{}, func(s string) bool { return IsActive(s, active) })
	code, message, fix, ok := GateFailure(report)
	if !ok || code != "gate_card_uncited" || !strings.Contains(message, "c1") || fix == "" {
		t.Fatalf("GateFailure = (%q,%q,%q,%v), want c1 uncited", code, message, fix, ok)
	}
	cited := Analyze(mustParse(t, `[{"id":"c1","status":"todo","body":"product: R14"}]`),
		map[string]string{"R14": "draft"}, func(s string) bool { return IsActive(s, active) })
	if _, _, _, ok := GateFailure(cited); ok {
		t.Fatal("GateFailure reported a cited candidate")
	}
}
