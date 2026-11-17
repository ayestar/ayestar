package listpendingepisodes

import (
	"context"
	"errors"
	"time"

	"mem/system/2/core/episode/pending"
)

const Name = "list_pending_episodes"
const Description = `List all available pending episode references, oldest first by original recording time. Read their content with read_episodes. Active claims are excluded; expired claims become available again. This does not claim work. Choose related episodes from the evidence; the listing order does not impose FIFO processing or a batch size.`

type Input struct{}
type Output struct {
	CurrentTime time.Time           `json:"current_time"`
	References  []pending.Reference `json:"references"`
}
type Tool struct{ Pending pending.Store }

func (t Tool) Execute(ctx context.Context, _ Input) (Output, error) {
	if t.Pending == nil {
		return Output{}, errors.New("pending episode store is required")
	}
	refs, err := t.Pending.List(ctx)
	if err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), References: refs}, nil
}
