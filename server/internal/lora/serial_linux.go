package lora

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

var baudRates = map[int]uint32{
	1200: unix.B1200, 2400: unix.B2400, 4800: unix.B4800,
	9600: unix.B9600, 19200: unix.B19200, 38400: unix.B38400,
	57600: unix.B57600, 115200: unix.B115200,
}

func (cfg SerialConfig) Validate() error {
	if strings.TrimSpace(cfg.DevicePath) == "" {
		return errors.New("serial device path is required")
	}
	if _, ok := baudRates[cfg.BaudRate]; !ok {
		return fmt.Errorf("unsupported baud rate: %d", cfg.BaudRate)
	}
	if cfg.ReadTimeout <= 0 || cfg.PartialTimeout <= 0 || cfg.WriteTimeout <= 0 {
		return errors.New("serial timeouts must be positive")
	}
	return nil
}

// OpenSerialClient opens a Linux UART in raw 8N1 mode without flow control.
// Confirm 8N1 against the EV2 settings before using real hardware.
func OpenSerialClient(cfg SerialConfig) (Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	fd, err := unix.Open(cfg.DevicePath, unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open serial: %w", err)
	}
	if err := configureSerial(fd, baudRates[cfg.BaudRate]); err != nil {
		return nil, errors.Join(err, unix.Close(fd))
	}
	// Nonblocking descriptors let os.File use Go's poller and deadlines.
	file := os.NewFile(uintptr(fd), cfg.DevicePath)
	if err := file.SetDeadline(time.Time{}); err != nil {
		return nil, errors.Join(fmt.Errorf("serial deadlines unavailable: %w", err), file.Close())
	}
	return &serialClient{file: file, cfg: cfg, line: make([]byte, 0, MaxFrameSize)}, nil
}

func configureSerial(fd int, speed uint32) error {
	settings := &unix.Termios{
		Cflag:  speed | unix.CS8 | unix.CLOCAL | unix.CREAD,
		Ispeed: speed,
		Ospeed: speed,
	}
	settings.Cc[unix.VMIN] = 1
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, settings); err != nil {
		return fmt.Errorf("configure serial 8N1: %w", err)
	}
	return nil
}
