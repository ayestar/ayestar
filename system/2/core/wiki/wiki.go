package wiki

import (
	"context"
	"errors"
	"regexp"

	"mem/system/2/core/semantic"
)

var (
	ErrConflict = errors.New("wiki fingerprint conflict")
	validID     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,159}$`)
)

func ValidateID(id string) error {
	if !validID.MatchString(id) {
		return errors.New("wiki ID must contain only letters, digits, hyphens, or underscores and start with a letter or digit")
	}
	return nil
}

type Section struct {
	Citations   map[string]string `json:"-"`
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	Fingerprint string            `json:"-"`
	Text        string            `json:"-"`
}

type Link struct {
	WikiID          string `json:"wiki_id"`
	Label           string `json:"label"`
	SourceSectionID string `json:"source_section_id"`
	TargetSection   string `json:"target_section,omitempty"`
	Exists          bool   `json:"exists"`
}

type Backlink struct {
	WikiID     string   `json:"wiki_id"`
	Title      string   `json:"title"`
	SectionIDs []string `json:"section_ids"`
}

type Wiki struct {
	ID          string     `json:"id"`
	CreatedAt   string     `json:"created_at,omitempty"`
	UpdatedAt   string     `json:"updated_at,omitempty"`
	Title       string     `json:"title"`
	Content     string     `json:"content"`
	Fingerprint string     `json:"-"`
	Sections    []Section  `json:"sections"`
	EpisodeIDs  []string   `json:"episode_ids"`
	Links       []Link     `json:"links"`
	Backlinks   []Backlink `json:"backlinks"`
}

type GetResult struct {
	Wikis      []Wiki   `json:"wikis"`
	MissingIDs []string `json:"missing_ids,omitempty"`
}

// wrap an embedding into a wiki query
func PreparedSearch(q semantic.Query, limit, offset int) SearchQuery {
	return SearchQuery{Query: q.Text, Keywords: q.Keywords, Limit: limit, Offset: offset, vector: q.Vector}
}

type SearchQuery struct {
	vector   func() ([]float32, error)
	Query    string   `json:"query,omitempty" jsonschema:"Text to search by meaning. Supply keywords as well to run hybrid search."`
	Keywords []string `json:"keywords,omitempty" jsonschema:"Literal words or phrases to look for, such as names and identifiers. Each match can contribute to ranking."`
	Limit    int      `json:"limit,omitempty" jsonschema:"Maximum matching wikis to return. Zero or omitted returns all matches."`
	Offset   int      `json:"offset,omitempty" jsonschema:"Skip this many matching wikis. Defaults to zero."`
}

func (q SearchQuery) QueryVector(ctx context.Context, model semantic.Embedder) ([]float32, error) {
	if q.vector != nil {
		return q.vector()
	}
	return semantic.NewQuery(ctx, model, q.Query, q.Keywords).Vector()
}

type SectionMatch struct {
	Text               string            `json:"-"`
	Citations          map[string]string `json:"-"`
	ID                 string            `json:"id"`
	Label              string            `json:"label"`
	MatchedBy          []string          `json:"matched_by" jsonschema:"Search methods that qualified this section: semantic, keyword, or both."`
	SemanticSimilarity *float64          `json:"semantic_similarity,omitempty" jsonschema:"Cosine similarity to the query, when measured."`
	KeywordScore       *int              `json:"keyword_score,omitempty" jsonschema:"Weighted literal matches in the title, heading, and body, when measured."`
	MatchedKeywords    []string          `json:"matched_keywords" jsonschema:"Supplied keywords that contributed to the keyword score."`
}

type Match struct {
	Wiki     Wiki           `json:"wiki"`
	Sections []SectionMatch `json:"sections"`
}

type SearchResult struct {
	Method        string  `json:"method"`
	Matches       []Match `json:"matches"`
	TotalMatching int     `json:"total_matching"`
	HasMore       bool    `json:"has_more"`
	NextOffset    *int    `json:"next_offset,omitempty"`
}

type Change struct {
	ID                  string `json:"id" jsonschema:"Stable wiki ID. Existing IDs remain unchanged even when the title changes."`
	Content             string `json:"content" jsonschema:"Complete Markdown starting with # Title and a lead. Use unique ## section labels and cite episodes with [^label] and [^label]: episode:ID. Omit YAML frontmatter and the derived Backlinks section."`
	ExpectedFingerprint string `json:"-"`
}

type SaveResult struct {
	Wiki            Wiki     `json:"wiki"`
	Created         bool     `json:"created"`
	Changed         bool     `json:"changed"`
	ChangedSections []string `json:"changed_sections"`
	RemovedSections []string `json:"removed_sections"`
}

type Reader interface {
	Get(context.Context, []string) (GetResult, error)
}
type Searcher interface {
	Search(context.Context, SearchQuery) (SearchResult, error)
}
type Writer interface {
	Save(context.Context, Change) (SaveResult, error)
}
type ReadWriter interface {
	Reader
	Writer
}

type Store interface {
	ReadWriter
	Searcher
}
