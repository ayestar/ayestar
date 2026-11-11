package ping

import "context"

const PingName = "ping"
const PingDescription = "Check that the server is running. Returns pong."

type PingInput struct{}

type PingOutput struct {
	Message string `json:"message"`
}

type Ping struct{}

func (Ping) Execute(ctx context.Context, _ PingInput) (PingOutput, error) {
	if err := ctx.Err(); err != nil {
		return PingOutput{}, err
	}
	return PingOutput{Message: "pong"}, nil
}
