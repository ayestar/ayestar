package savewiki

import (
	"context"
	"errors"
	"fmt"
	"mem/system/2/core/episode"
	"mem/system/2/core/wiki"
	"strings"
	"time"
)

const Name = "save_wiki"
const Description = `Create or revise one wiki using its stable id and complete Markdown content. Follow the Wiki authoring guide supplied in the server instructions.
A # title, a lead, and a final ## References section are required. Content sections are optional; add them only for distinct material beyond the lead. Cite supporting episodes inline and use the citation returned by read_episodes in each References definition. The backend expands unique ID prefixes to full IDs; missing or ambiguous references reject the save. The backend handles hashes, storage metadata, and backlinks.
The save is atomic for one page and leaves unchanged content alone. Saving does not claim episodes or mark them processed.`

type Input struct {
	ExpectedFingerprint string `json:"expected_fingerprint,omitempty" jsonschema:"Optional sha256:hex digest of the original Markdown for conditional edits. Omit for ordinary saves."`
	ID                  string `json:"id" jsonschema:"Existing wiki ID to revise, or a clear descriptive ID for a new page."`
	Content             string `json:"content" jsonschema:"Complete Markdown: # title, required lead, optional content sections, and required ## References with definitions for inline episode footnotes. Copy each episode's returned citation into its definition. Follow the supplied Wiki authoring guide. Omit storage frontmatter and backlinks."`
}
type Output struct {
	CurrentTime     time.Time `json:"current_time"`
	Wiki            wiki.Wiki `json:"wiki"`
	Created         bool      `json:"created"`
	Changed         bool      `json:"changed"`
	ChangedSections []string  `json:"changed_sections"`
	RemovedSections []string  `json:"removed_sections"`
}
type Tool struct {
	Wikis    wiki.ReadWriter
	Episodes episode.Reader
}

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if t.Wikis == nil || t.Episodes == nil {
		return Output{}, errors.New("wiki writer and episode reader are required")
	}
	page, err := wiki.ParseForSave(input.ID, input.Content)
	if err != nil {
		return Output{}, err
	}
	if len(page.EpisodeIDs) == 0 {
		return Output{}, errors.New("wiki must cite at least one supporting episode inline")
	}
	expected := input.ExpectedFingerprint
	if expected == "" {
		snapshot, err := t.Wikis.Get(ctx, []string{input.ID})
		if err != nil {
			return Output{}, err
		}
		if len(snapshot.Wikis) > 0 {
			expected = snapshot.Wikis[0].Fingerprint
		}
	}
	evidence, err := t.Episodes.Read(ctx, episode.Query{IDs: page.EpisodeIDs})
	if err != nil {
		return Output{}, fmt.Errorf("check episode references: %w", err)
	}
	resolved, missing, err := episode.ResolveIDs(page.EpisodeIDs, evidence.Episodes)
	if err != nil {
		return Output{}, err
	}
	if len(missing) > 0 {
		return Output{}, fmt.Errorf("episode references not found: %s. No wiki was saved. Search read_episodes by topic or conversation_id and copy the returned citation; do not reconstruct an ID", strings.Join(missing, ", "))
	}
	content := wiki.CanonicalEpisodeReferences(page.Content, resolved)
	result, err := t.Wikis.Save(ctx, wiki.Change{ID: input.ID, Content: content, ExpectedFingerprint: expected})
	if err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), Wiki: result.Wiki, Created: result.Created, Changed: result.Changed, ChangedSections: result.ChangedSections, RemovedSections: result.RemovedSections}, nil
}
