// Package cards implements the A9 cards contract: parse one generic cards JSON
// object, derive each card's implied state from the configured status mapping,
// and render read-only proposals. It is pure: no I/O, no package-level state.
package cards

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/algoboy-kevin/go-david/internal/model"
)

const (
	// DefaultActiveStatus is the A9 default when no mapping is configured.
	DefaultActiveStatus = "running"
	// ActiveLabel is the config value that marks a tracker status as active.
	// The workspace config maps card status to a status name; only that name
	// decides activity, so a tracker rename needs no code change.
	ActiveLabel = "active"
)

// Card is one tracker card after parsing. Refs are the item IDs named by its
// one product: header line, in that line's order, with duplicates removed.
type Card struct {
	ID     string
	Board  string
	Title  string
	Status string
	Body   string
	Refs   []string
	Cites  bool // has a product: header line with at least one ID
}

// Document is the parsed cards JSON object.
type Document struct {
	Schema int
	Cards  []Card
}

type rawTop struct {
	Schema *int            `json:"schema"`
	Cards  json.RawMessage `json:"cards"`
}

type rawCard struct {
	ID     *string `json:"id"`
	Board  *string `json:"board"`
	Title  *string `json:"title"`
	Status *string `json:"status"`
	Body   *string `json:"body"`
}

// Parse decodes one cards document. It accepts both the schema:1 object
// {"schema":1,"cards":[...]} and the bare array [{"id","status","body"}] that
// `hermes kanban list --json` emits; the two shapes produce the same Document.
// Unknown top-level keys are rejected (A9); extra keys on a card are ignored so
// an adapter can add tracker fields. The returned errors name the field, what
// is wrong and the fix.
func Parse(data []byte) (Document, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return Document{}, fmt.Errorf("cards JSON: empty input; pass a cards array or a schema 1 object")
	}
	if trimmed[0] == '[' {
		return parseArray(data)
	}
	return parseObject(data)
}

// parseArray decodes the bare array form. It carries no schema field; the
// version is the one shape both inputs mean, schema 1.
func parseArray(data []byte) (Document, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var raws []rawCard
	if err := dec.Decode(&raws); err != nil {
		return Document{}, fmt.Errorf("cards JSON: %w", err)
	}
	var extra json.RawMessage
	switch err := dec.Decode(&extra); {
	case err == nil:
		return Document{}, fmt.Errorf("cards JSON: more than one JSON value; pass exactly one array")
	case !errors.Is(err, io.EOF):
		return Document{}, fmt.Errorf("cards JSON: %w", err)
	}
	return buildDocument(1, raws)
}

// parseObject decodes the schema:1 object form.
func parseObject(data []byte) (Document, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var top rawTop
	if err := dec.Decode(&top); err != nil {
		return Document{}, fmt.Errorf("cards JSON: %w", err)
	}
	var extra json.RawMessage
	switch err := dec.Decode(&extra); {
	case err == nil:
		return Document{}, fmt.Errorf("cards JSON: more than one JSON object; pass exactly one")
	case !errors.Is(err, io.EOF):
		return Document{}, fmt.Errorf("cards JSON: %w", err)
	}

	if top.Schema == nil {
		return Document{}, fmt.Errorf("schema: missing field; add \"schema\": 1")
	}
	if *top.Schema != 1 {
		return Document{}, fmt.Errorf("schema: %d is unsupported; set schema to 1", *top.Schema)
	}
	if len(bytes.TrimSpace(top.Cards)) == 0 || bytes.Equal(bytes.TrimSpace(top.Cards), []byte("null")) {
		return Document{}, fmt.Errorf("cards: missing array; add a cards array (it may be empty)")
	}
	if trimmed := bytes.TrimSpace(top.Cards); trimmed[0] != '[' {
		return Document{}, fmt.Errorf("cards: must be an array of card objects")
	}
	var raws []rawCard
	if err := json.Unmarshal(top.Cards, &raws); err != nil {
		return Document{}, fmt.Errorf("cards: %w", err)
	}
	return buildDocument(*top.Schema, raws)
}

// buildDocument is the one card decoder: both input shapes end here so the
// per-card rules cannot drift between them.
func buildDocument(schema int, raws []rawCard) (Document, error) {
	doc := Document{Schema: schema, Cards: make([]Card, 0, len(raws))}
	for i, raw := range raws {
		if raw.ID == nil || strings.TrimSpace(*raw.ID) == "" {
			return Document{}, fmt.Errorf("cards[%d].id: missing or empty; give the card an id", i)
		}
		if raw.Status == nil || strings.TrimSpace(*raw.Status) == "" {
			return Document{}, fmt.Errorf("cards[%d].status: missing or empty; give the card a status", i)
		}
		if raw.Body == nil {
			return Document{}, fmt.Errorf("cards[%d].body: missing; add a body string (it may be empty)", i)
		}
		refs, cites, err := productRefs(*raw.Body)
		if err != nil {
			return Document{}, fmt.Errorf("cards[%d].body: %s (card %s); %s", i, err.Error(), *raw.ID, "keep one product: header line")
		}
		card := Card{
			ID: *raw.ID, Status: *raw.Status, Body: *raw.Body,
			Refs: refs, Cites: cites,
		}
		if raw.Board != nil {
			card.Board = *raw.Board
		}
		if raw.Title != nil {
			card.Title = *raw.Title
		}
		doc.Cards = append(doc.Cards, card)
	}
	return doc, nil
}

// productRefs reads the one product: header line the A9 contract allows. The
// line's first whitespace-separated token must be exactly "product:"; other
// tokens are ignored unless model.ParseID accepts them.
func productRefs(body string) (refs []string, cites bool, err error) {
	seen := make(map[string]bool)
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 || fields[0] != "product:" {
			continue
		}
		if cites {
			return nil, false, fmt.Errorf("a second product: header line is not allowed")
		}
		cites = true
		for _, token := range fields[1:] {
			id, perr := model.ParseID(token)
			if perr != nil {
				continue
			}
			ref := id.String()
			if !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	return refs, cites, nil
}

// IsActive applies the configurable card status mapping: a tracker status maps
// to the word `active` or `inactive`, which is the vocabulary `init` writes
// (in_progress and todo map to active). A status the map does not name is
// inactive; with no map at all, A9's default is that a "running" card is active.
func IsActive(status string, statuses map[string]string) bool {
	if len(statuses) == 0 {
		return status == DefaultActiveStatus
	}
	name, ok := statuses[status]
	if !ok {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(name), ActiveLabel)
}

// Result is why an item line appears in the report.
type Result string

const (
	ResultProposal    Result = "proposal"
	ResultNoMove      Result = "no_move"
	ResultStoredNewer Result = "stored_newer"
	ResultUnknown     Result = "unknown"
)

// ItemLine is one cited item's stored state, implied state and outcome.
type ItemLine struct {
	Ref        string `json:"ref"`
	Stored     string `json:"stored"`
	Implied    string `json:"implied"`
	CardID     string `json:"card"`
	CardStatus string `json:"card_status"`
	Result     Result `json:"result"`
}

// CardState is one card's activity and the states its citations imply.
type CardState struct {
	ID         string   `json:"id"`
	Status     string   `json:"status"`
	Active     bool     `json:"active"`
	Implied    []string `json:"implied"`
	Refs       []string `json:"refs"`
	Cites      bool     `json:"cites"`
	HasUnknown bool     `json:"has_unknown"`
}

// Proposal is one proposed state move. Nothing writes it.
type Proposal struct {
	Ref        string `json:"ref"`
	From       string `json:"from"`
	To         string `json:"to"`
	CardID     string `json:"card"`
	CardStatus string `json:"card_status"`
}

// Report is the whole read-only result, in input order throughout.
type Report struct {
	Cards        []CardState
	Lines        []ItemLine
	Proposals    []Proposal
	CitingCards  int
	StoredNewer  int
	UnknownCards int
}

// Analyze compares the parsed cards with the stored states supplied by the
// caller. It never iterates the stored map, so the output order is the cards'
// input order. active decides whether a card status is active.
func Analyze(doc Document, stored map[string]string, active func(string) bool) Report {
	report := Report{Cards: make([]CardState, 0, len(doc.Cards))}
	for _, card := range doc.Cards {
		lookup := active
		if lookup == nil {
			lookup = func(status string) bool { return IsActive(status, nil) }
		}
		isActive := lookup(card.Status)
		state := CardState{
			ID: card.ID, Status: card.Status, Active: isActive,
			Implied: []string{}, Refs: append([]string{}, card.Refs...), Cites: card.Cites,
		}
		if card.Cites {
			report.CitingCards++
		}
		seenImplied := make(map[string]bool)
		for _, ref := range card.Refs {
			storedState, ok := stored[ref]
			// impliedState never returns verified: that state is a check gate,
			// not a sync proposal (A9, PRD req 8), so no guard is needed here.
			implied := impliedState(ref, isActive)
			if implied != "" && !seenImplied[implied] {
				seenImplied[implied] = true
				state.Implied = append(state.Implied, implied)
			}
			line := ItemLine{Ref: ref, Stored: storedState, Implied: implied, CardID: card.ID, CardStatus: card.Status}
			switch {
			case !ok:
				line.Result = ResultUnknown
				state.HasUnknown = true
			case implied == "" || storedState == implied:
				line.Result = ResultNoMove
			case stateRank(ref, storedState) < 0 || stateRank(ref, implied) <= stateRank(ref, storedState):
				line.Result = ResultStoredNewer
				report.StoredNewer++
			default:
				line.Result = ResultProposal
				report.Proposals = append(report.Proposals, Proposal{
					Ref: ref, From: storedState, To: implied,
					CardID: card.ID, CardStatus: card.Status,
				})
			}
			report.Lines = append(report.Lines, line)
		}
		if state.HasUnknown {
			report.UnknownCards++
		}
		report.Cards = append(report.Cards, state)
	}
	return report
}

// impliedState is the A9 target for one kind: an active card implies the
// in-progress state, an inactive card implies the done-candidate state. Kinds
// without either state get no proposal. Spec's done candidate is implemented;
// verified is gated by check and is never returned here.
func impliedState(ref string, active bool) string {
	id, err := model.ParseID(ref)
	if err != nil {
		return ""
	}
	switch id.Kind {
	case model.KindRequirement:
		if active {
			return string(model.ReqInProgress)
		}
		return string(model.ReqDone)
	case model.KindFeature:
		if active {
			return string(model.FeatInProgress)
		}
		return string(model.FeatShipped)
	case model.KindSpec:
		if active {
			return ""
		}
		return string(model.SpecImplemented)
	default:
		return ""
	}
}

// stateRank orders an item's states by PRD section 7. A terminal or unknown
// state ranks -1 and is never moved by sync.
func stateRank(ref, state string) int {
	id, err := model.ParseID(ref)
	if err != nil {
		return -1
	}
	switch id.Kind {
	case model.KindRequirement:
		switch model.ReqState(state) {
		case model.ReqDraft:
			return 0
		case model.ReqApproved:
			return 1
		case model.ReqInProgress:
			return 2
		case model.ReqDone:
			return 3
		}
	case model.KindFeature:
		switch model.FeatureState(state) {
		case model.FeatPlanned:
			return 0
		case model.FeatInProgress:
			return 1
		case model.FeatShipped:
			return 2
		}
	case model.KindSpec:
		switch model.SpecState(state) {
		case model.SpecDraft:
			return 0
		case model.SpecApproved:
			return 1
		case model.SpecImplemented:
			return 2
		case model.SpecVerified:
			return 3
		}
	}
	return -1
}

// RenderText is the A9 compact form: one line per card, one per cited item,
// error findings, the reconcile block and the zero-writes footer.
func RenderText(report Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "cards: %d (%d cite an item)\n", len(report.Cards), report.CitingCards)
	for _, card := range report.Cards {
		activity := "inactive"
		if card.Active {
			activity = "active"
		}
		implies := strings.Join(card.Implied, ", ")
		if implies == "" {
			implies = "-"
		}
		if card.Cites {
			fmt.Fprintf(&b, "%s (%s)  %s  implies %s  cites %s\n", card.ID, card.Status, activity, implies, strings.Join(card.Refs, " "))
		} else {
			fmt.Fprintf(&b, "%s (%s)  %s  implies %s  cites no item\n", card.ID, card.Status, activity, implies)
		}
	}
	for _, line := range report.Lines {
		switch line.Result {
		case ResultProposal:
			fmt.Fprintf(&b, "%-3s  %s -> %s  %s (%s)\n", line.Ref, line.Stored, line.Implied, line.CardID, line.CardStatus)
		case ResultNoMove:
			if line.Implied == "" {
				fmt.Fprintf(&b, "%-3s  %s  %s (%s)  no implied state\n", line.Ref, line.Stored, line.CardID, line.CardStatus)
			} else {
				fmt.Fprintf(&b, "%-3s  %s = %s  %s (%s)\n", line.Ref, line.Stored, line.Implied, line.CardID, line.CardStatus)
			}
		case ResultStoredNewer:
			fmt.Fprintf(&b, "%-3s  %s <- %s  %s (%s)\n", line.Ref, line.Stored, line.Implied, line.CardID, line.CardStatus)
		case ResultUnknown:
			fmt.Fprintf(&b, "%-3s  unknown item  %s (%s)\n", line.Ref, line.CardID, line.CardStatus)
		}
	}
	for _, line := range report.Lines {
		if line.Result != ResultUnknown {
			continue
		}
		_, message, fix := Finding(line)
		fmt.Fprintf(&b, "error  unresolved_ref  %s  %s  fix: %s\n", line.CardID, message, fix)
	}
	fmt.Fprintf(&b, "reconcile: %d stored state newer than its card; %d cards cite unknown items\n", report.StoredNewer, report.UnknownCards)
	fmt.Fprintf(&b, "sync: %d proposals, 0 writes\n", len(report.Proposals))
	return b.String()
}

// Finding turns one unknown-item line into the A8 error fields.
func Finding(line ItemLine) (code, message, fix string) {
	return "unresolved_ref",
		fmt.Sprintf("card %s cites unknown item %s", line.CardID, line.Ref),
		fmt.Sprintf("add %s to the workspace or remove it from the card", line.Ref)
}

// Failure returns the first error finding, if any. A8 puts a finding envelope
// on stdout so a consumer can parse it.
func Failure(report Report) (code, message, fix string, ok bool) {
	for _, line := range report.Lines {
		if line.Result == ResultUnknown {
			code, message, fix = Finding(line)
			return code, message, fix, true
		}
	}
	return "", "", "", false
}

// GateUncitedFinding is the one wording for a candidate card that cites no
// product item. sync --gate and gate --mode dispatch both use it.
func GateUncitedFinding(cardID string) (code, message, fix string) {
	return "gate_card_uncited",
		fmt.Sprintf("candidate card %s cites no product item", cardID),
		"add a product: line with at least one F# or R# to the card"
}

// GateFailure returns the first candidate card with no product citation, for
// `sync --gate`. Unknown citations are already Failure's finding; a caller that
// wants both checks Failure first. Only active cards are candidates, the same
// IsActive rule Analyze applies.
func GateFailure(report Report) (code, message, fix string, ok bool) {
	for _, card := range report.Cards {
		if !card.Active || card.Cites {
			continue
		}
		code, message, fix = GateUncitedFinding(card.ID)
		return code, message, fix, true
	}
	return "", "", "", false
}

type jsonCard struct {
	ID      string   `json:"id"`
	Status  string   `json:"status"`
	Active  bool     `json:"active"`
	Implied []string `json:"implied"`
	Refs    []string `json:"refs"`
	Cites   bool     `json:"cites"`
}

type jsonReconcile struct {
	StoredStateNewer int `json:"stored_state_newer"`
	UnknownCards     int `json:"cards_cite_unknown_items"`
}

type jsonReport struct {
	Schema      int           `json:"schema"`
	Command     string        `json:"command"`
	OK          bool          `json:"ok"`
	Cards       int           `json:"cards"`
	CitingItems int           `json:"citing_items"`
	CardStates  []jsonCard    `json:"card_states"`
	Items       []ItemLine    `json:"items"`
	Proposals   []Proposal    `json:"proposals"`
	Reconcile   jsonReconcile `json:"reconcile"`
	Writes      int           `json:"writes"`
}

// RenderJSON is the versioned success envelope. Error findings use
// RenderFailure instead, so every result keeps the A8 shape.
func RenderJSON(report Report) ([]byte, error) {
	cards := make([]jsonCard, 0, len(report.Cards))
	for _, card := range report.Cards {
		cards = append(cards, jsonCard{
			ID: card.ID, Status: card.Status, Active: card.Active,
			Implied: append([]string{}, card.Implied...), Refs: append([]string{}, card.Refs...), Cites: card.Cites,
		})
	}
	return json.Marshal(jsonReport{
		Schema: 1, Command: "sync", OK: true,
		Cards: len(report.Cards), CitingItems: report.CitingCards,
		CardStates: cards,
		Items:      append([]ItemLine{}, report.Lines...),
		Proposals:  append([]Proposal{}, report.Proposals...),
		Reconcile: jsonReconcile{
			StoredStateNewer: report.StoredNewer, UnknownCards: report.UnknownCards,
		},
		Writes: 0,
	})
}

type jsonError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type jsonFailure struct {
	Schema  int        `json:"schema"`
	Command string     `json:"command"`
	OK      bool       `json:"ok"`
	Error   *jsonError `json:"error"`
}

// RenderFailure is the A8 finding envelope: schema, command, ok=false and one
// error with a stable code, a message and a fix.
func RenderFailure(code, message, fix string) ([]byte, error) {
	return json.Marshal(jsonFailure{
		Schema: 1, Command: "sync", OK: false,
		Error: &jsonError{Code: code, Message: message, Fix: fix},
	})
}
