package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/bluegardenproject/tracks/apps/internal/profile"
	"github.com/bluegardenproject/tracks/packages/protocol"
)

const (
	envTeamMain = "TRACKS_TEAM_MAIN"
	envTeamKey  = "TRACKS_TEAM_KEY"

	teamReplyLimit = 8 << 20
	redacted       = "[redacted]"
)

var callTimeout = 10 * time.Second

// teamClient is one team member as the environment describes it. The key
// never leaves this type except inside a request to Core.
type teamClient struct {
	socket, main, key string
}

func teamClientFromEnv() (teamClient, error) {
	main, key := os.Getenv(envTeamMain), os.Getenv(envTeamKey)
	if main == "" || key == "" {
		return teamClient{}, fmt.Errorf("%s and %s are not set: this shell is not a Tracks team member", envTeamMain, envTeamKey)
	}
	if !plainToken(main, 128) {
		return teamClient{}, fmt.Errorf("%s is not a valid track ID", envTeamMain)
	}
	if !plainToken(key, 1024) || strings.ContainsAny(key, `"\`) {
		return teamClient{}, fmt.Errorf("%s is malformed (value not shown)", envTeamKey)
	}
	paths, err := profile.Resolve()
	if err != nil {
		return teamClient{}, err
	}
	return teamClient{socket: paths.Socket, main: main, key: key}, nil
}

func plainToken(s string, limit int) bool {
	if len(s) > limit {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r > '~' {
			return false
		}
	}
	return true
}

// clean makes Core's words safe to show: no key, no control characters.
func (t teamClient) clean(s string) string {
	if t.key != "" {
		s = strings.ReplaceAll(s, t.key, redacted)
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if runes := []rune(s); len(runes) > 400 {
		s = string(runes[:400]) + "…"
	}
	return s
}

// call makes exactly one attempt. A write that fails after the request was
// sent has an unknown outcome and is never retried.
func (t teamClient) call(ctx context.Context, op string, cmd protocol.TeamCommand) (*protocol.Team, error) {
	write := op != "team_get"
	cmd.Key = t.key
	body, err := json.Marshal(protocol.Request{Version: protocol.Version, Op: op, ID: t.main, Team: &cmd})
	if err != nil {
		return nil, err
	}
	body = append(body, '\n')
	if len(body) > teamRequestLimit {
		return nil, fmt.Errorf("request is %d bytes; Core accepts at most %d: shorten the input", len(body), teamRequestLimit)
	}
	timeout := callTimeout
	switch op {
	case "team_plan", "team_accept", "team_report", "team_dispatch", "team_release":
		timeout = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", t.socket)
	if err != nil {
		return nil, &transportError{fmt.Errorf("cannot reach Core at %s (is `tracks-core-v4 serve` running?); nothing was sent: %s", t.socket, t.clean(err.Error()))}
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	defer context.AfterFunc(ctx, func() { conn.Close() })()

	var reply protocol.Reply
	_, err = conn.Write(body)
	if err == nil {
		err = json.NewDecoder(io.LimitReader(conn, teamReplyLimit)).Decode(&reply)
	}
	if err != nil {
		why := t.clean(err.Error())
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded):
			why = fmt.Sprintf("no reply within %s", timeout)
		case ctx.Err() != nil:
			why = "interrupted"
		}
		msg := fmt.Sprintf("%s: %s", op, why)
		if write {
			msg += "; the outcome is unknown and the command was not retried: run `team get` to see whether it took effect before sending it again"
		}
		return nil, &transportError{errors.New(msg)}
	}
	if reply.Version != protocol.Version {
		return nil, fmt.Errorf("Core replied with API version %d; this client speaks %d", reply.Version, protocol.Version)
	}
	if reply.Error != "" {
		return nil, fmt.Errorf("%s: Core: %s", op, t.clean(reply.Error))
	}
	if reply.Team != nil && reply.Team.Main != t.main {
		return nil, fmt.Errorf("%s: Core returned a different team than %s names", op, envTeamMain)
	}
	if write && reply.Team == nil {
		return nil, fmt.Errorf("%s: Core accepted the command but returned no team: run `team get` to see the result", op)
	}
	return reply.Team, nil
}

// transportError marks failures of the connection, as opposed to Core's
// answers. Only `team wait` retries them, and only for its reads.
type transportError struct{ error }

func (e *transportError) Unwrap() error { return e.error }

// render encodes the snapshot as one JSON line, hides the key if it ever
// appears, and returns a fingerprint of what Core said.
func (t teamClient) render(team *protocol.Team) (out []byte, fingerprint string, err error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(team); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(buf.Bytes())
	return bytes.ReplaceAll(buf.Bytes(), []byte(t.key), []byte(redacted)), hex.EncodeToString(sum[:12]), nil
}
