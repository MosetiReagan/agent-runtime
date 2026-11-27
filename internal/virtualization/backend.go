package virtualization

import (
	"context"
	"example.org/agent-runtime/pkg/api"
	"example.org/agent-runtime/pkg/protocol"
)

type Backend interface {
	Start(context.Context, api.Machine) (*protocol.Client, error)
	Stop(context.Context, string) error
	Destroy(context.Context, string) error
	Recover(context.Context, string) (bool, error)
	Guest(string) *protocol.Client
}
