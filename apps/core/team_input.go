package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/bluegardenproject/tracks/packages/protocol"
)

// teamRequestLimit is the most Core reads from one request (server.serve).
const teamRequestLimit = 64 << 10

var stdinTimeout = 30 * time.Second

// readBounded reads at most limit bytes and fails on more, on a silent stdin
// and on cancellation, so an agent that forgets its pipe never hangs.
func readBounded(ctx context.Context, r io.Reader, limit int, wait time.Duration) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
		done <- result{data, err}
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case res := <-done:
		if res.err != nil {
			return nil, fmt.Errorf("read stdin: %w", res.err)
		}
		if len(res.data) > limit {
			return nil, fmt.Errorf("input is larger than %d bytes", limit)
		}
		return res.data, nil
	case <-timer.C:
		return nil, fmt.Errorf("no complete input on stdin within %s: pipe one JSON object into this command", wait)
	case <-ctx.Done():
		return nil, errors.New("interrupted while reading stdin")
	}
}

// parseTeamCommand reads one JSON object, accepting only the fields the
// operation takes. The key is never accepted, not even blank: Core's caller
// identity comes from the environment alone.
func parseTeamCommand(raw []byte, op teamOp) (protocol.TeamCommand, error) {
	var cmd protocol.TeamCommand
	if len(bytes.TrimSpace(raw)) == 0 {
		return cmd, errors.New("empty input: pipe one JSON object into this command (see --help)")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return cmd, errors.New("input must be one JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return cmd, fmt.Errorf("invalid JSON: %w", err)
		}
		name, _ := tok.(string)
		if strings.EqualFold(name, "key") {
			return cmd, errors.New(`input may not contain "key": Core identifies the caller from the environment`)
		}
		if !slices.Contains(op.fields, name) {
			return cmd, fmt.Errorf("team %s does not take field %q (takes: %s)", op.name, name, strings.Join(op.fields, ", "))
		}
		if seen[name] {
			return cmd, fmt.Errorf("duplicate field %q", name)
		}
		seen[name] = true
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return cmd, fmt.Errorf("invalid JSON: %w", err)
		}
	}
	if _, err := dec.Token(); err != nil {
		return cmd, fmt.Errorf("invalid JSON: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return cmd, errors.New("unexpected data after the JSON object")
	}
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&cmd); err != nil {
		return cmd, fmt.Errorf("invalid input: %w", err)
	}
	if cmd.Key != "" {
		return cmd, errors.New(`input may not contain "key"`)
	}
	return cmd, nil
}

func readTeamCommand(ctx context.Context, in io.Reader, op teamOp) (protocol.TeamCommand, error) {
	raw, err := readBounded(ctx, in, teamRequestLimit, stdinTimeout)
	if err != nil {
		return protocol.TeamCommand{}, err
	}
	return parseTeamCommand(raw, op)
}
