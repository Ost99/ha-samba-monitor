package samba

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

const maxOutput = 16 << 20

type limitedOutput struct{ buf bytes.Buffer }

func (out *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > maxOutput-out.buf.Len() {
		return 0, errors.New("smbstatus output exceeds 16 MiB")
	}
	return out.buf.Write(p)
}

func Collect(ctx context.Context, command string, timeout time.Duration) (*Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command, "--json")
	cmd.WaitDelay = time.Second
	var out limitedOutput
	cmd.Stdout = &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("run smbstatus: %w", err)
	}
	return Parse(out.buf.Bytes())
}
