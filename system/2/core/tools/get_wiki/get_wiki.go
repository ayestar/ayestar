package getwiki

import (
	"context"
	"errors"
	"mem/system/2/core/wiki"
	"time"
)

const Name = "get_wiki"
const Description = `Get whole wikis by stable ID, or omit ids to browse all pages. IDs are independent of titles and filenames.
Content is editable Markdown without storage frontmatter or generated Backlinks. Backlinks are returned separately and derived from outbound links. Sections identify the page's indexed content. Missing IDs are reported.`

type Input struct {
	IDs []string `json:"ids,omitempty" jsonschema:"Wiki IDs to retrieve. Omit to browse all wikis."`
}
type Output struct {
	CurrentTime time.Time   `json:"current_time"`
	Wikis       []wiki.Wiki `json:"wikis"`
	MissingIDs  []string    `json:"missing_ids,omitempty"`
}
type Tool struct{ Wikis wiki.Reader }

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if t.Wikis == nil {
		return Output{}, errors.New("wiki reader is required")
	}
	result, err := t.Wikis.Get(ctx, input.IDs)
	if err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), Wikis: result.Wikis, MissingIDs: result.MissingIDs}, nil
}
