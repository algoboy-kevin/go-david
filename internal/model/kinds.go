package model

// Requirement is one testable statement with its nested acceptance criteria.
type Requirement struct {
	ID            string      `json:"id" yaml:"id"`
	Title         string      `json:"title" yaml:"title"`
	Statement     string      `json:"statement" yaml:"statement"`
	Rationale     string      `json:"rationale" yaml:"rationale"`
	Priority      Priority    `json:"priority" yaml:"priority"`
	Phase         string      `json:"phase" yaml:"phase"`
	State         ReqState    `json:"state" yaml:"state"`
	StateReason   string      `json:"state_reason,omitempty" yaml:"state_reason,omitempty"`
	SupersededBy  string      `json:"superseded_by,omitempty" yaml:"superseded_by,omitempty"`
	Approval      string      `json:"approval,omitempty" yaml:"approval,omitempty"` // the review item that approved a gated state
	Features      []string    `json:"features" yaml:"features"`
	Needs         []string    `json:"needs" yaml:"needs"`
	Blocked       bool        `json:"blocked" yaml:"blocked"`
	BlockedReason string      `json:"blocked_reason,omitempty" yaml:"blocked_reason,omitempty"`
	Criteria      []Criterion `json:"criteria" yaml:"criteria"`
	Body          string      `json:"body" yaml:"body"`
}

// Criterion is one pass/fail check nested in its requirement.
type Criterion struct {
	ID            string         `json:"id" yaml:"id"`
	Text          string         `json:"text" yaml:"text"`
	State         CriterionState `json:"state" yaml:"state"`
	Evidence      string         `json:"evidence,omitempty" yaml:"evidence,omitempty"`
	EvidenceLevel EvidenceLevel  `json:"evidence_level" yaml:"evidence_level"`
}

// Feature is a deliverable unit and its boundary.
type Feature struct {
	ID            string       `json:"id" yaml:"id"`
	Title         string       `json:"title" yaml:"title"`
	Layer         string       `json:"layer" yaml:"layer"`
	State         FeatureState `json:"state" yaml:"state"`
	StateReason   string       `json:"state_reason,omitempty" yaml:"state_reason,omitempty"`
	Needs         []string     `json:"needs" yaml:"needs"`
	OptionalNeeds []string     `json:"optional_needs" yaml:"optional_needs"`
	Specs         []string     `json:"specs" yaml:"specs"`
	Requirements  []string     `json:"requirements" yaml:"requirements"`
	Paths         []string     `json:"paths" yaml:"paths"`
	Blocked       bool         `json:"blocked" yaml:"blocked"`
	BlockedReason string       `json:"blocked_reason,omitempty" yaml:"blocked_reason,omitempty"`
	Approval      string       `json:"approval,omitempty" yaml:"approval,omitempty"` // the review item that approved a gated state
	Body          string       `json:"body" yaml:"body"`
}

// Spec is the contract something is built against.
type Spec struct {
	ID            string    `json:"id" yaml:"id"`
	Title         string    `json:"title" yaml:"title"`
	Summary       string    `json:"summary" yaml:"summary"`
	State         SpecState `json:"state" yaml:"state"`
	SupersededBy  string    `json:"superseded_by,omitempty" yaml:"superseded_by,omitempty"`
	Approval      string    `json:"approval,omitempty" yaml:"approval,omitempty"` // the review item that approved a gated state
	Requirements  []string  `json:"requirements" yaml:"requirements"`
	Needs         []string  `json:"needs" yaml:"needs"`
	Paths         []string  `json:"paths" yaml:"paths"`
	Blocked       bool      `json:"blocked" yaml:"blocked"`
	BlockedReason string    `json:"blocked_reason,omitempty" yaml:"blocked_reason,omitempty"`
	Body          string    `json:"body" yaml:"body"`
}

// Option is one labelled choice on a review item.
type Option struct {
	Label   string `json:"label" yaml:"label"`
	Summary string `json:"summary" yaml:"summary"`
}

// ReviewItem records something a person may need to decide.
type ReviewItem struct {
	ID                   string      `json:"id" yaml:"id"`
	Title                string      `json:"title" yaml:"title"`
	Type                 ReviewType  `json:"type" yaml:"type"`
	Severity             Severity    `json:"severity" yaml:"severity"`
	State                ReviewState `json:"state" yaml:"state"`
	RequiresUserApproval bool        `json:"requires_user_approval" yaml:"requires_user_approval"`
	Options              []Option    `json:"options" yaml:"options"`
	Recommendation       string      `json:"recommendation" yaml:"recommendation"`
	Blocks               []string    `json:"blocks" yaml:"blocks"`
	Related              []string    `json:"related" yaml:"related"`
	Decision             string      `json:"decision,omitempty" yaml:"decision,omitempty"`
	Reason               string      `json:"reason,omitempty" yaml:"reason,omitempty"`
	Revisit              string      `json:"revisit,omitempty" yaml:"revisit,omitempty"`
	SupersededBy         string      `json:"superseded_by,omitempty" yaml:"superseded_by,omitempty"`
	Summary              string      `json:"summary" yaml:"summary"`
	Body                 string      `json:"body" yaml:"body"`
}

// Document is context, a design, a runbook, a report or release notes.
type Document struct {
	ID           string   `json:"id" yaml:"id"`
	Title        string   `json:"title" yaml:"title"`
	Kind         string   `json:"kind" yaml:"kind"` // "prd" for PRD.md
	Summary      string   `json:"summary" yaml:"summary"`
	State        DocState `json:"state" yaml:"state"`
	Links        []string `json:"links" yaml:"links"`
	SupersededBy string   `json:"superseded_by,omitempty" yaml:"superseded_by,omitempty"`
	Body         string   `json:"body" yaml:"body"`
}

// Config is the workspace configuration in .david/config.yaml.
type Config struct {
	SchemaVersion      int               `json:"schema_version" yaml:"schema_version"`
	Slug               string            `json:"slug" yaml:"slug"`
	Name               string            `json:"name" yaml:"name"`
	DocsRoot           string            `json:"docs_root" yaml:"docs_root"`
	ReleaseBranch      string            `json:"release_branch" yaml:"release_branch"`
	ActiveCardStatuses map[string]string `json:"active_card_statuses" yaml:"active_card_statuses"`
	ApprovalGates      []string          `json:"approval_gates" yaml:"approval_gates"`
	Phases             []string          `json:"phases" yaml:"phases"`
	// RequiredSections names, per kind ("R","F","S","REV","DOC"), the Markdown
	// headings an item body must contain; `new` warns and `check` reports them.
	RequiredSections map[string][]string `json:"required_sections,omitempty" yaml:"required_sections,omitempty"`
	AgentsMD         string              `json:"agents_md" yaml:"agents_md"`
}

// Priority is the MoSCoW priority of a requirement.
type Priority string

const (
	PriorityMust   Priority = "must"
	PriorityShould Priority = "should"
	PriorityCould  Priority = "could"
)

// ReqState is the state of a requirement (PRD section 7).
type ReqState string

const (
	ReqDraft      ReqState = "draft"
	ReqApproved   ReqState = "approved"
	ReqInProgress ReqState = "in_progress"
	ReqDone       ReqState = "done"
	ReqDropped    ReqState = "dropped"
)

// CriterionState is the state of a criterion (PRD section 7).
type CriterionState string

const (
	CritNotRun CriterionState = "not_run"
	CritPassed CriterionState = "passed"
	CritFailed CriterionState = "failed"
	CritWaived CriterionState = "waived"
)

// FeatureState is the state of a feature (PRD section 7).
type FeatureState string

const (
	FeatPlanned    FeatureState = "planned"
	FeatInProgress FeatureState = "in_progress"
	FeatShipped    FeatureState = "shipped"
	FeatCut        FeatureState = "cut"
)

// SpecState is the state of a spec (PRD section 7).
type SpecState string

const (
	SpecDraft       SpecState = "draft"
	SpecApproved    SpecState = "approved"
	SpecImplemented SpecState = "implemented"
	SpecVerified    SpecState = "verified"
	SpecSuperseded  SpecState = "superseded"
)

// ReviewType is the kind of question a review item records (PRD section 8).
type ReviewType string

const (
	RevQuestion    ReviewType = "question"
	RevAssumption  ReviewType = "assumption"
	RevDecision    ReviewType = "decision"
	RevScopeChange ReviewType = "scope_change"
	RevConflict    ReviewType = "conflict"
	RevRisk        ReviewType = "risk"
)

// Severity is the severity of a review item (PRD section 8).
type Severity string

const (
	SevHigh   Severity = "high"
	SevMedium Severity = "medium"
	SevLow    Severity = "low"
)

// ReviewState is the state of a review item (PRD section 8).
type ReviewState string

const (
	RevPending  ReviewState = "pending"
	RevApproved ReviewState = "approved"
	RevRejected ReviewState = "rejected"
	RevDeferred ReviewState = "deferred"
)

// DocState is the state of a document (PRD section 7).
type DocState string

const (
	DocCurrent    DocState = "current"
	DocSuperseded DocState = "superseded"
)

// EvidenceLevel records how strong a criterion's proof is (PRD section 7).
type EvidenceLevel string

const (
	EvNone        EvidenceLevel = "none"
	EvUnit        EvidenceLevel = "unit"
	EvIntegration EvidenceLevel = "integration"
	EvStaging     EvidenceLevel = "staging"
	EvProduction  EvidenceLevel = "production"
)

// Valid reports whether s is one of the requirement states.
func (s ReqState) Valid() bool {
	switch s {
	case ReqDraft, ReqApproved, ReqInProgress, ReqDone, ReqDropped:
		return true
	}
	return false
}

// Valid reports whether s is one of the criterion states.
func (s CriterionState) Valid() bool {
	switch s {
	case CritNotRun, CritPassed, CritFailed, CritWaived:
		return true
	}
	return false
}

// Valid reports whether s is one of the feature states.
func (s FeatureState) Valid() bool {
	switch s {
	case FeatPlanned, FeatInProgress, FeatShipped, FeatCut:
		return true
	}
	return false
}

// Valid reports whether s is one of the spec states.
func (s SpecState) Valid() bool {
	switch s {
	case SpecDraft, SpecApproved, SpecImplemented, SpecVerified, SpecSuperseded:
		return true
	}
	return false
}

// Valid reports whether s is one of the review types.
func (s ReviewType) Valid() bool {
	switch s {
	case RevQuestion, RevAssumption, RevDecision, RevScopeChange, RevConflict, RevRisk:
		return true
	}
	return false
}

// Valid reports whether s is one of the severities.
func (s Severity) Valid() bool {
	switch s {
	case SevHigh, SevMedium, SevLow:
		return true
	}
	return false
}

// Valid reports whether s is one of the review states.
func (s ReviewState) Valid() bool {
	switch s {
	case RevPending, RevApproved, RevRejected, RevDeferred:
		return true
	}
	return false
}

// Valid reports whether s is one of the document states.
func (s DocState) Valid() bool {
	switch s {
	case DocCurrent, DocSuperseded:
		return true
	}
	return false
}

// Valid reports whether s is one of the evidence levels.
func (s EvidenceLevel) Valid() bool {
	switch s {
	case EvNone, EvUnit, EvIntegration, EvStaging, EvProduction:
		return true
	}
	return false
}

// Valid reports whether s is one of the priorities.
func (s Priority) Valid() bool {
	switch s {
	case PriorityMust, PriorityShould, PriorityCould:
		return true
	}
	return false
}

// ReqStates returns every requirement state in PRD order.
func ReqStates() []ReqState {
	return []ReqState{ReqDraft, ReqApproved, ReqInProgress, ReqDone, ReqDropped}
}

// CriterionStates returns every criterion state in PRD order.
func CriterionStates() []CriterionState {
	return []CriterionState{CritNotRun, CritPassed, CritFailed, CritWaived}
}

// FeatureStates returns every feature state in PRD order.
func FeatureStates() []FeatureState {
	return []FeatureState{FeatPlanned, FeatInProgress, FeatShipped, FeatCut}
}

// SpecStates returns every spec state in PRD order.
func SpecStates() []SpecState {
	return []SpecState{SpecDraft, SpecApproved, SpecImplemented, SpecVerified, SpecSuperseded}
}

// ReviewTypes returns every review type in PRD order.
func ReviewTypes() []ReviewType {
	return []ReviewType{RevQuestion, RevAssumption, RevDecision, RevScopeChange, RevConflict, RevRisk}
}

// Severities returns every severity in PRD order.
func Severities() []Severity {
	return []Severity{SevHigh, SevMedium, SevLow}
}

// ReviewStates returns every review state in PRD order.
func ReviewStates() []ReviewState {
	return []ReviewState{RevPending, RevApproved, RevRejected, RevDeferred}
}

// DocStates returns every document state in PRD order.
func DocStates() []DocState {
	return []DocState{DocCurrent, DocSuperseded}
}

// EvidenceLevels returns every evidence level in PRD order.
func EvidenceLevels() []EvidenceLevel {
	return []EvidenceLevel{EvNone, EvUnit, EvIntegration, EvStaging, EvProduction}
}

// Priorities returns every priority in PRD order.
func Priorities() []Priority {
	return []Priority{PriorityMust, PriorityShould, PriorityCould}
}

// Problems is the collection every validator returns. Its stable order is
// path, then field, then message; Fix is never a comparison key.
type Problems []Problem

func (p Problems) Len() int { return len(p) }

func (p Problems) Swap(i, j int) { p[i], p[j] = p[j], p[i] }

func (p Problems) Less(i, j int) bool {
	if p[i].Path != p[j].Path {
		return p[i].Path < p[j].Path
	}
	if p[i].Field != p[j].Field {
		return p[i].Field < p[j].Field
	}
	return p[i].Message < p[j].Message
}

// Add appends one finding to the collection.
func (p *Problems) Add(path, field, message, fix string) {
	*p = append(*p, Problem{Path: path, Field: field, Message: message, Fix: fix})
}
