package virtualization

import (
	"context"
	"github.com/MosetiReagan/runstead/pkg/api"
	"github.com/MosetiReagan/runstead/pkg/protocol"
)

type Backend interface {
	Start(context.Context, api.Machine) (*protocol.Client, error)
	Stop(context.Context, string) error
	Destroy(context.Context, string) error
	Recover(context.Context, string) (bool, error)
	Guest(string) *protocol.Client
}
