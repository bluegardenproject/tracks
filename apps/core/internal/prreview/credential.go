package prreview

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const maxTokenBytes = 4096

const segment = `[A-Za-z0-9](?:[A-Za-z0-9 ._-]{0,126}[A-Za-z0-9._-])?`

var opReference = regexp.MustCompile(`^op://` + segment + `/` + segment + `/` + segment + `$`)

// ValidateCredential accepts the empty reference (the default gh login) or a
// 1Password secret reference. A reference only names a secret; it is not one.
func ValidateCredential(ref string) error {
	if ref == "" || opReference.MatchString(ref) {
		return nil
	}
	return errors.New("credential reference must be empty or a 1Password reference like op://vault/item/field")
}

// tokenSource resolves a validated reference to a GitHub token. Other secret
// managers can be added by implementing it and choosing it in sourceFor.
type tokenSource interface {
	Token(ctx context.Context) (string, error)
}

func sourceFor(ref string) tokenSource {
	if ref == "" {
		return nil
	}
	return onePassword{ref: ref}
}

type onePassword struct{ ref string }

func (s onePassword) Token(ctx context.Context) (string, error) {
	env := append(baseEnv(), pick("OP_ACCOUNT", "OP_SERVICE_ACCOUNT_TOKEN", "OP_CONNECT_HOST", "OP_CONNECT_TOKEN", "OP_BIOMETRIC_UNLOCK_ENABLED")...)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "OP_SESSION_") {
			env = append(env, kv)
		}
	}
	res, err := run(ctx, child{name: "op", args: []string{"read", "--no-newline", s.ref}, env: env,
		dir: os.TempDir(), limit: maxTokenBytes, timeout: opTimeout})
	if err != nil {
		return "", failure("op read", err)
	}
	token := string(res.stdout)
	if token == "" || len(token) > maxTokenBytes {
		return "", errors.New("the 1Password reference did not resolve to a token")
	}
	for i := 0; i < len(token); i++ {
		if token[i] <= ' ' || token[i] > '~' {
			return "", errors.New("the 1Password reference did not resolve to a usable token")
		}
	}
	return token, nil
}

// failure turns a runner error into one that names the tool and the cause, never its output.
func failure(what string, err error) error {
	switch {
	case errors.Is(err, errTooLarge):
		return fmt.Errorf("%s produced more output than allowed", what)
	case errors.Is(err, errTimeout):
		return fmt.Errorf("%s timed out: %w", what, context.DeadlineExceeded)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%s was canceled: %w", what, context.Canceled)
	}
	return fmt.Errorf("%s failed: %w", what, err)
}
