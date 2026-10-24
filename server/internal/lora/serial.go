package lora

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const MaxFrameSize = 200 // Includes the line terminator.

type SerialConfig struct {
	DevicePath     string
	BaudRate       int
	ReadTimeout    time.Duration
	PartialTimeout time.Duration
	WriteTimeout   time.Duration
}

// serialClient supports one receiver and one sender at a time.
type serialClient struct {
	file       *os.File
	cfg        SerialConfig
	buffer     [256]byte
	pending    []byte
	receivedAt time.Time
	readErr    error
	line       []byte
	lastByte   time.Time
	discarding bool
	closeOnce  sync.Once
	closeErr   error
	closed     atomic.Bool
}

func (c *serialClient) Receive(ctx context.Context) ([]byte, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if c.closed.Load() {
			return nil, os.ErrClosed
		}
		for len(c.pending) > 0 {
			b := c.pending[0]
			c.pending = c.pending[1:]
			if c.discarding {
				if b == '\n' {
					c.discarding = false
				}
				continue
			}
			if b == '\n' {
				line := bytes.TrimSuffix(c.line, []byte{'\r'})
				payload := bytes.Clone(line)
				c.line = c.line[:0]
				if len(payload) > 0 {
					return payload, nil
				}
				continue
			}
			c.line = append(c.line, b)
			c.lastByte = c.receivedAt
			if len(c.line) >= MaxFrameSize {
				c.discard("frame exceeds 200 bytes including terminator")
			}
		}
		if c.readErr != nil {
			err := c.readErr
			c.readErr = nil
			return nil, fmt.Errorf("read serial: %w", err)
		}
		deadline := time.Now().Add(c.cfg.ReadTimeout)
		if len(c.line) > 0 {
			partialDeadline := c.lastByte.Add(c.cfg.PartialTimeout)
			if !time.Now().Before(partialDeadline) {
				c.discard("incomplete frame timed out")
			} else if partialDeadline.Before(deadline) {
				deadline = partialDeadline
			}
		}
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		if err := c.file.SetReadDeadline(deadline); err != nil {
			return nil, fmt.Errorf("set serial read deadline: %w", err)
		}
		n, err := c.file.Read(c.buffer[:])
		c.receivedAt = time.Now()
		c.pending = c.buffer[:n]
		if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
			c.readErr = err
		}
	}
}

func (c *serialClient) discard(reason string) {
	slog.Warn("discarding serial frame", "component", "lora", "reason", reason)
	c.line = c.line[:0]
	c.discarding = true
}

func (c *serialClient) Send(ctx context.Context, payload []byte) error {
	if len(payload) == 0 || len(payload)+1 > MaxFrameSize || bytes.ContainsAny(payload, "\r\n") {
		return errors.New("serial payload must contain 1 to 199 bytes without CR or LF")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline := time.Now().Add(c.cfg.WriteTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := c.file.SetWriteDeadline(deadline); err != nil {
		return fmt.Errorf("set serial write deadline: %w", err)
	}
	canceled := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = c.file.SetWriteDeadline(time.Now())
		close(canceled)
	})
	defer func() {
		if !stop() {
			<-canceled
		}
	}()
	frame := append(bytes.Clone(payload), '\n')
	n, err := c.file.Write(frame)
	if err != nil {
		// A partial frame must not be followed by another frame on this connection.
		closeErr := c.Close()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return errors.Join(fmt.Errorf("write serial (%d/%d bytes): %w", n, len(frame), err), closeErr)
	}
	return nil
}

func (c *serialClient) Close() error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		c.closeErr = c.file.Close()
	})
	return c.closeErr
}
