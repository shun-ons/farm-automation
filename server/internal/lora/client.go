package lora

import (
	"errors"
	"context"
)

type Client interface {
	Receive(ctx context.Context) ([]byte, error)
	Send(ctx context.Context, payload []byte) error
	Close() error
}
