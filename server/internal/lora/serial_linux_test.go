package lora_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/shun-ons/farm-automation/server/internal/lora"
	"golang.org/x/sys/unix"
)

func openPTY(t *testing.T) (*os.File, string) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	master := os.NewFile(uintptr(fd), "ptmx")
	t.Cleanup(func() { master.Close() })
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	return master, fmt.Sprintf("/dev/pts/%d", number)
}

func serialPair(t *testing.T) (lora.Client, *os.File) {
	t.Helper()
	master, path := openPTY(t)
	client, err := lora.OpenSerialClient(lora.SerialConfig{
		DevicePath: path, BaudRate: 9600, ReadTimeout: 10 * time.Millisecond,
		PartialTimeout: 50 * time.Millisecond, WriteTimeout: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	if err := master.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return client, master
}

func TestSerialReceiveFraming(t *testing.T) {
	for _, tt := range []struct {
		name, wire string
		want       []string
	}{
		{"empty and multiple lines", "\n\r\n{}\r\n{\"n\":2}\n", []string{"{}", `{"n":2}`}},
		{"LF maximum", strings.Repeat("x", 199) + "\n", []string{strings.Repeat("x", 199)}},
		{"CRLF maximum", strings.Repeat("x", 198) + "\r\n", []string{strings.Repeat("x", 198)}},
		{"oversize LF recovers", strings.Repeat("x", 200) + "\n{}\n", []string{"{}"}},
		{"oversize CRLF recovers", strings.Repeat("x", 199) + "\r\n{}\n", []string{"{}"}},
		{"large input stays bounded", strings.Repeat("x", 4096) + "\n{}\n", []string{"{}"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client, master := serialPair(t)
			if _, err := master.Write([]byte(tt.wire)); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			for _, want := range tt.want {
				got, err := client.Receive(ctx)
				if err != nil || string(got) != want {
					t.Fatalf("Receive = %q, %v; want %q", got, err, want)
				}
			}
		})
	}
}

func TestSerialReceiveSplitAndTimeout(t *testing.T) {
	for _, timeout := range []bool{false, true} {
		t.Run(fmt.Sprint(timeout), func(t *testing.T) {
			client, master := serialPair(t)
			writer := make(chan error, 1)
			go func() {
				_, err := master.Write([]byte("{\"n\":"))
				if err == nil {
					pause := 25 * time.Millisecond // More than the read timeout.
					if timeout {
						pause = 150 * time.Millisecond
					}
					time.Sleep(pause)
					_, err = master.Write([]byte("1}\n{\"n\":2}\n"))
				}
				writer <- err
			}()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			got, err := client.Receive(ctx)
			want := `{"n":1}`
			if timeout {
				want = `{"n":2}`
			}
			if err != nil || string(got) != want {
				t.Fatalf("Receive = %q, %v; want %q", got, err, want)
			}
			if err := <-writer; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSerialSend(t *testing.T) {
	client, master := serialPair(t)
	for _, payload := range []string{"", "a\nb", "a\rb", strings.Repeat("x", 200), strings.Repeat("あ", 67)} {
		if err := client.Send(context.Background(), []byte(payload)); err == nil {
			t.Fatalf("accepted invalid payload %q", payload)
		}
	}
	reader := bufio.NewReader(master)
	for _, payload := range []string{`{"type":"ack"}`, strings.Repeat("x", 199), strings.Repeat("あ", 66)} {
		if err := client.Send(context.Background(), []byte(payload)); err != nil {
			t.Fatal(err)
		}
		line, err := reader.ReadString('\n')
		if err != nil || line != payload+"\n" {
			t.Fatalf("wire = %q, %v", line, err)
		}
	}
}

func TestSerialCancellationAndClose(t *testing.T) {
	client, _ := serialPair(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Receive(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive canceled: %v", err)
	}
	if err := client.Send(ctx, []byte("{}")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Send canceled: %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if _, err := client.Receive(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Receive deadline: %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := client.Receive(context.Background()); err == nil {
		t.Fatal("Receive after Close succeeded")
	}
}

func TestSerialDisconnect(t *testing.T) {
	client, master := serialPair(t)
	if err := master.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := client.Receive(ctx); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("disconnect must return an I/O error: %v", err)
	}
}

func TestSerialCloseUnblocksReceive(t *testing.T) {
	client, _ := serialPair(t)
	done := make(chan error, 1)
	go func() {
		_, err := client.Receive(context.Background())
		done <- err
	}()
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Receive succeeded after Close")
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not unblock Receive")
	}
}

func TestSerialCloseRejectsBufferedPackets(t *testing.T) {
	client, master := serialPair(t)
	if _, err := master.Write([]byte("{}\n{}\n")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := client.Receive(ctx); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Receive(ctx); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("Receive after Close = %v; want os.ErrClosed", err)
	}
}

func TestSerialCancelWhileReceiving(t *testing.T) {
	client, _ := serialPair(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(25*time.Millisecond, cancel)
	defer timer.Stop()
	if _, err := client.Receive(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Receive = %v; want context.Canceled", err)
	}
}

func TestSerialDiscardPersistsAcrossTimeouts(t *testing.T) {
	client, master := serialPair(t)
	if _, err := master.Write([]byte(strings.Repeat("x", 200))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := client.Receive(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Receive = %v; want deadline exceeded", err)
	}
	// Even after an idle interval, the fragment before LF belongs to the bad line.
	if _, err := master.Write([]byte("{}\n{\"n\":2}\n")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	payload, err := client.Receive(ctx)
	if err != nil || string(payload) != `{"n":2}` {
		t.Fatalf("recovered Receive = %q, %v", payload, err)
	}
}

func TestSerialBlockedWrite(t *testing.T) {
	for _, mode := range []string{"timeout", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			client, _ := serialPair(t) // Leave the master unread until its queue fills.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancel" {
				timer := time.AfterFunc(30*time.Millisecond, cancel)
				defer timer.Stop()
			}
			for i := 0; i < 10000; i++ {
				err := client.Send(ctx, []byte(strings.Repeat("x", 199)))
				if err == nil {
					continue
				}
				want := os.ErrDeadlineExceeded
				if mode == "cancel" {
					want = context.Canceled
				}
				if !errors.Is(err, want) {
					t.Fatalf("blocked write = %v; want %v", err, want)
				}
				if _, err := client.Receive(context.Background()); err == nil {
					t.Fatal("failed connection remains open")
				}
				return
			}
			t.Fatal("PTY queue did not fill")
		})
	}
}

func TestOpenSerialRejectsInvalidConfig(t *testing.T) {
	for _, modify := range []func(*lora.SerialConfig){
		func(c *lora.SerialConfig) { c.DevicePath = " " },
		func(c *lora.SerialConfig) { c.BaudRate = 12345 },
		func(c *lora.SerialConfig) { c.ReadTimeout = 0 },
		func(c *lora.SerialConfig) { c.PartialTimeout = -1 },
		func(c *lora.SerialConfig) { c.WriteTimeout = 0 },
	} {
		cfg := lora.SerialConfig{DevicePath: "/dev/null", BaudRate: 9600,
			ReadTimeout: time.Second, PartialTimeout: time.Second, WriteTimeout: time.Second}
		modify(&cfg)
		if _, err := lora.OpenSerialClient(cfg); err == nil {
			t.Fatalf("accepted invalid config %+v", cfg)
		}
	}
	for _, path := range []string{"/dev/null", "/does-not-exist"} {
		if _, err := lora.OpenSerialClient(lora.SerialConfig{DevicePath: path, BaudRate: 9600,
			ReadTimeout: time.Second, PartialTimeout: time.Second, WriteTimeout: time.Second}); err == nil {
			t.Fatalf("opened non-serial path %s", path)
		}
	}
}
