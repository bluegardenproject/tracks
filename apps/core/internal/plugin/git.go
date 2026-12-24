package plugin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

type Source struct {
	Data        []byte
	Git, Commit string
}

var gitRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

func gitLocation(spec string) (string, string, error) {
	repo, ref, hasRef := strings.Cut(spec, "#")
	if !hasRef {
		ref = "HEAD"
	}
	if !gitRef.MatchString(ref) || strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasSuffix(ref, "/") {
		return "", "", errors.New("expected a single Git branch, tag or commit after #")
	}
	if len(spec) > 4096 || strings.ContainsAny(spec, `?\`) {
		return "", "", errors.New("invalid Git source")
	}
	for _, r := range spec {
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) {
			return "", "", errors.New("Git source must not contain control characters")
		}
	}
	if !filepath.IsAbs(repo) {
		u, err := url.Parse(repo)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path == "" || strings.ContainsAny(repo, " %") {
			return "", "", errors.New("use a public HTTPS Git URL without credentials or an absolute local Git path")
		}
	}
	return repo, ref, nil
}

// Fetch reads the committed root blob, never a checkout, hook or submodule.
// Temporary Git state and configuration are independent of the running Track.
func Fetch(spec string) (Source, error) {
	repo, ref, err := gitLocation(spec)
	if err != nil {
		return Source{}, err
	}
	dir, err := os.MkdirTemp("", "tracks-plugin-")
	if err != nil {
		return Source{}, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	transport := "https"
	if filepath.IsAbs(repo) {
		transport = "file"
	}
	run := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "http.followRedirects=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=" + transport}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = time.Second
		out, err := cmd.Output()
		if ctx.Err() != nil {
			return nil, errors.New("Git plugin fetch timed out")
		}
		if err != nil {
			return nil, fmt.Errorf("git %s failed: %w; check the repository and ref", args[0], err)
		}
		return out, nil
	}
	if _, err := run("init", "--bare", "--template=", "."); err != nil {
		return Source{}, err
	}
	if _, err := run("fetch", "--quiet", "--depth=1", "--no-tags", "--no-recurse-submodules", "--", repo, ref); err != nil {
		return Source{}, err
	}
	rev, err := run("rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return Source{}, err
	}
	commit := strings.TrimSpace(string(rev))
	entry, err := run("ls-tree", "-l", commit, "--", "plugin.yaml")
	if err != nil {
		return Source{}, err
	}
	fields := strings.Fields(string(entry))
	if len(fields) != 5 || (fields[0] != "100644" && fields[0] != "100755") || fields[1] != "blob" {
		return Source{}, errors.New("expected a regular plugin.yaml at the repository root")
	}
	size, err := strconv.Atoi(fields[3])
	if err != nil || size > maxBytes {
		return Source{}, errors.New("manifest exceeds 128 KiB")
	}
	data, err := run("cat-file", "blob", fields[2])
	if err != nil {
		return Source{}, err
	}
	return Source{Data: data, Git: spec, Commit: commit}, nil
}
