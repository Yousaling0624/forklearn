package model

// NodeKind represents the four-level learning tree node types.
type NodeKind string

const (
	NodeKindRoot    NodeKind = "root"
	NodeKindChapter NodeKind = "chapter"
	NodeKindSection NodeKind = "section"
	NodeKindFork    NodeKind = "fork"
)

// LearnStatus tracks a learner's mastery state for a node.
type LearnStatus string

const (
	LearnStatusTodo     LearnStatus = "todo"
	LearnStatusLearning LearnStatus = "learning"
	LearnStatusMastered LearnStatus = "mastered"
)

// GenStatus tracks background AI lecture generation progress for a node.
type GenStatus string

const (
	GenStatusIdle       GenStatus = "idle"
	GenStatusQueued     GenStatus = "queued"
	GenStatusGenerating GenStatus = "generating"
	GenStatusDone       GenStatus = "done"
	GenStatusFailed     GenStatus = "failed"
)

// Course corresponds to a row in the courses table.
type Course struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Description   string `json:"description"`
	DirName       string `json:"dir_name"`
	OutlineStatus string `json:"outline_status"`
	IsBuiltinSeed bool   `json:"is_builtin_seed"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

// ImportJob tracks asynchronous multi-file import tasks.
type ImportJob struct {
	ID              string `json:"id"`
	CourseID        string `json:"course_id"`
	Status          string `json:"status"`
	PreferredEngine string `json:"preferred_engine"`
	TotalFiles      int    `json:"total_files"`
	DoneFiles       int    `json:"done_files"`
	CurrentFile     string `json:"current_file"`
	LogText         string `json:"log_text"`
	CreatedAt       int64  `json:"created_at"`
	UpdatedAt       int64  `json:"updated_at"`
}

// Node corresponds to a row in the nodes table.
type Node struct {
	ID              string      `json:"id"`
	CourseID        string      `json:"course_id"`
	ParentID        string      `json:"parent_id"`
	TrunkAncestorID string      `json:"trunk_ancestor_id"`
	Kind            NodeKind    `json:"kind"`
	OrderIndex      int         `json:"order_index"`
	Title           string      `json:"title"`
	Summary         string      `json:"summary"`
	ObjectivesJSON  string      `json:"objectives_json"`
	SourceFile      string      `json:"source_file"`
	SourceStartLine int         `json:"source_start_line"`
	SourceEndLine   int         `json:"source_end_line"`
	ContentMD       string      `json:"content_md"`
	IsFallbackNode  bool        `json:"is_fallback_node"`
	GenStatus       GenStatus   `json:"gen_status"`
	GenError        string      `json:"gen_error"`
	LearnStatus     LearnStatus `json:"learn_status"`
	OriginType      string      `json:"origin_type"`
	OriginRefID     string      `json:"origin_ref_id"`
	QuoteText       string      `json:"quote_text"`
	QuoteAnchorJSON string      `json:"quote_anchor_json"`
	PiSessionFile   string      `json:"pi_session_file"`
	PiEntryID       string      `json:"pi_entry_id"`
	CreatedAt       int64       `json:"created_at"`
	UpdatedAt       int64       `json:"updated_at"`
}

// Message corresponds to a row in the messages table.
type Message struct {
	ID                string `json:"id"`
	NodeID            string `json:"node_id"`
	Role              string `json:"role"`
	ContentMD         string `json:"content_md"`
	EngineUsed        string `json:"engine_used"`
	PiEntryID         string `json:"pi_entry_id"`
	IsOfflineFallback bool   `json:"is_offline_fallback"`
	CreatedAt         int64  `json:"created_at"`
}

// QuickAsk corresponds to a row in the quick_asks table.
type QuickAsk struct {
	ID         string `json:"id"`
	CourseID   string `json:"course_id"`
	NodeID     string `json:"node_id"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	QuoteText  string `json:"quote_text"`
	PrefixText string `json:"prefix_text"`
	SuffixText string `json:"suffix_text"`
	Occurrence int    `json:"occurrence"`
	Question   string `json:"question"`
	AnswerMD   string `json:"answer_md"`
	EngineUsed string `json:"engine_used"`
	CreatedAt  int64  `json:"created_at"`
}

// Exercise corresponds to a row in the exercises table.
type Exercise struct {
	ID               string `json:"id"`
	CourseID         string `json:"course_id"`
	NodeID           string `json:"node_id"`
	ParentExerciseID string `json:"parent_exercise_id"`
	Origin           string `json:"origin"`
	QType            string `json:"q_type"`
	Difficulty       string `json:"difficulty"`
	StemMD           string `json:"stem_md"`
	OptionsJSON      string `json:"options_json"`
	AnswerMD         string `json:"answer_md"`
	AnalysisMD       string `json:"analysis_md"`
	UserAnswer       string `json:"user_answer"`
	AIFeedbackMD     string `json:"ai_feedback_md"`
	Status           string `json:"status"`
	DedupHash        string `json:"dedup_hash"`
	CreatedAt        int64  `json:"created_at"`
	UpdatedAt        int64  `json:"updated_at"`
}

// AIProvider corresponds to a custom OpenAI-compatible model provider.
type AIProvider struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	BaseURL    string `json:"base_url"`
	APIKey     string `json:"api_key"`
	ModelsJSON string `json:"models_json"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
}

// SearchHit represents a single matched node from hybrid FTS5/LIKE search.
type SearchHit struct {
	CourseID string   `json:"course_id"`
	NodeID   string   `json:"node_id"`
	Kind     NodeKind `json:"kind"`
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Snippet  string   `json:"snippet"`
}
