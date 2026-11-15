package getconversationcontext

import (
	"context"
	"errors"
	"time"

	"mem/system/2/core/conversation"
)

const Name = "get_conversation_context"
const Description = `Read the original conversation behind an episode. Supply its conversation_id and use captured_after as around_id.
With around_id, return that item plus the requested before/after counts in transcript order; counts refer to stored items, including tool calls and results. Both default to zero.
Omit around_id to read the entire conversation. has_more_before and has_more_after show whether the window can be expanded. Activity describes the full stored conversation, even for a small window.
The capture point locates context; it does not identify the episode's sole supporting statement. Latest activity does not establish that a topic is finished. This tool never modifies the transcript.`

type Input = conversation.Query

type Output struct {
	CurrentTime time.Time            `json:"current_time"`
	Context     conversation.Context `json:"context"`
}

type Tool struct{ Conversations conversation.Reader }

func (t Tool) Execute(ctx context.Context, input Input) (Output, error) {
	if err := ctx.Err(); err != nil {
		return Output{}, err
	}
	if err := input.Validate(); err != nil {
		return Output{}, err
	}
	if t.Conversations == nil {
		return Output{}, errors.New("conversation reader is required")
	}
	result, err := t.Conversations.ReadContext(ctx, input)
	if err != nil {
		return Output{}, err
	}
	return Output{CurrentTime: time.Now().UTC(), Context: result}, nil
}
