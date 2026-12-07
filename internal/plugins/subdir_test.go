package plugins

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const otherManifest = `protocol: 1
name: other-plugin
components:
  - kind: train
    name: scout
    lifecycle: one-shot
    permissions: read
    brief: briefs/scout.md
`

// monorepo makes a git repository of two plugins, plugins/acme (the
// fixture) and tools/other, beside a folder without a plugin.
func monorepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "plugins", "acme"), os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "tools", "other")
	if err := os.MkdirAll(filepath.Join(other, "briefs"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, other, "plugin.yaml", otherManifest)
	write(t, other, "briefs/scout.md", "Scout.\n")
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "docs/readme.md", "no plugin here\n")
	gitIn(t, dir, "init", "--quiet", "--initial-branch=main")
	commit(t, dir, "two plugins")
	return dir
}

func subSrc(repo, path string) Source {
	s := src(repo)
	s.Path = path
	return s
}

func TestAddFromSubfolder(t *testing.T) {
	s, ctx := service(t), context.Background()
	r := monorepo(t)
	head := gitIn(t, r, "rev-parse", "HEAD")

	p, err := s.Add(ctx, subSrc(r, "plugins/acme"), yes)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(s.Dir, "acme-planning", head)
	if p.Dir != filepath.Join(root, "plugins", "acme") || p.Subdir() != "plugins/acme" || p.Pinned != head || p.Source != "file://"+r {
		t.Errorf("installed %+v", p)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, "briefs", "research.md")); err != nil {
		t.Error(err)
	}

	o, err := s.Add(ctx, subSrc(r, "tools/other"), yes)
	if err != nil {
		t.Fatal(err)
	}
	if o.Name != "other-plugin" || o.Subdir() != "tools/other" || o.Dir != filepath.Join(s.Dir, "other-plugin", head, "tools", "other") {
		t.Errorf("second plugin %+v", o)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 2 || list[0].Subdir() != "plugins/acme" || list[1].Subdir() != "tools/other" {
		t.Fatalf("list %+v, %v", list, err)
	}

	if err := s.Remove(ctx, "other-plugin"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.Dir); err != nil {
		t.Errorf("removing one plugin left the other without its folder: %v", err)
	}
	noStaging(t, s)
}

func TestAddFromSubfolderAtRef(t *testing.T) {
	s, ctx := service(t), context.Background()
	r := monorepo(t)
	first := gitIn(t, r, "rev-parse", "HEAD")
	write(t, filepath.Join(r, "tools", "other"), "briefs/scout.md", "Later.\n")
	commit(t, r, "later")

	source := subSrc(r, "tools/other")
	source.Ref = first
	p, err := s.Add(ctx, source, yes)
	if err != nil {
		t.Fatal(err)
	}
	if p.Pinned != first || p.Ref != first || p.Subdir() != "tools/other" {
		t.Errorf("installed %+v", p)
	}
}

func TestUpdateKeepsSubfolder(t *testing.T) {
	s, ctx := service(t), context.Background()
	r := monorepo(t)
	acme := filepath.Join(r, "plugins", "acme")
	p, err := s.Add(ctx, subSrc(r, "plugins/acme"), yes)
	if err != nil {
		t.Fatal(err)
	}
	var c Change
	asked := func(got Change) (bool, error) { c = got; return true, nil }

	write(t, filepath.Join(r, "tools", "other"), "briefs/scout.md", "Elsewhere.\n")
	elsewhere := commit(t, r, "another plugin changed")
	if _, err := s.Update(ctx, "acme-planning", asked); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Store.Plugin(ctx, "acme-planning")
	if c.Ask || len(c.Code) > 0 || c.ManifestDiff != "" || c.To != elsewhere || got.Pinned != elsewhere {
		t.Errorf("a change outside the subfolder: %+v, %+v", c, got)
	}
	if got.Subdir() != "plugins/acme" || got.Dir != filepath.Join(s.Dir, "acme-planning", elsewhere, "plugins", "acme") {
		t.Errorf("after update %+v", got)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "acme-planning", p.Pinned)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("old commit's folder left: %v", err)
	}

	write(t, acme, "briefs/research.md", "A better brief.\n")
	commit(t, r, "brief")
	if _, err := s.Update(ctx, "acme-planning", asked); err != nil {
		t.Fatal(err)
	}
	if c.Ask || len(c.Code) > 0 {
		t.Errorf("brief: %+v", c)
	}

	write(t, acme, "servers/jira/server.sh", "#!/bin/sh\necho changed\n")
	commit(t, r, "code")
	if _, err := s.Update(ctx, "acme-planning", asked); err != nil {
		t.Fatal(err)
	}
	if !c.Ask || !slices.Equal(c.Code, []string{"servers/jira/server.sh"}) {
		t.Errorf("code: %+v", c)
	}

	edit(t, acme, "permissions: read", "permissions: write")
	commit(t, r, "write")
	if _, err := s.Update(ctx, "acme-planning", asked); err != nil {
		t.Fatal(err)
	}
	if !c.Ask || !slices.Equal(c.Widens, []string{"research: permissions write, were read"}) ||
		!strings.Contains(c.ManifestDiff, "+    permissions: write") {
		t.Errorf("permissions: %+v", c)
	}
	if c, err = s.Update(ctx, "acme-planning", asked); err != nil || !c.Current {
		t.Errorf("up to date: %+v, %v", c, err)
	}
	noStaging(t, s)
}

func TestUpdateSubfolderGone(t *testing.T) {
	s, ctx := service(t), context.Background()
	r := monorepo(t)
	if _, err := s.Add(ctx, subSrc(r, "tools/other"), yes); err != nil {
		t.Fatal(err)
	}
	gitIn(t, r, "mv", "tools/other", "tools/moved")
	commit(t, r, "moved")
	before, _ := s.Store.Plugin(ctx, "other-plugin")
	_, err := s.Update(ctx, "other-plugin", func(Change) (bool, error) { return true, nil })
	if err == nil || !strings.Contains(err.Error(), "no folder tools/other in the repository") {
		t.Fatalf("update: %v", err)
	}
	after, _ := s.Store.Plugin(ctx, "other-plugin")
	if after != before {
		t.Errorf("a failed update changed %+v to %+v", before, after)
	}
	noStaging(t, s)
}

func TestAddSubfolderRefused(t *testing.T) {
	s, ctx := service(t), context.Background()
	r := monorepo(t)
	outside := t.TempDir()
	if err := os.CopyFS(outside, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(r, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("plugins/acme", filepath.Join(r, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../plugins/acme", filepath.Join(r, "tools", "other", "up")); err != nil {
		t.Fatal(err)
	}
	commit(t, r, "links")

	tests := []struct{ path, want string }{
		{"../x", "leads out of the repository"},
		{"plugins/../../x", "leads out of the repository"},
		{"/etc", "relative to the repository"},
		{".git", "git's own folder"},
		{"escape", "leads out of the repository through a symlink"},
		{"escape/briefs", "leads out of the repository through a symlink"},
		{"alias", "goes through a symlink"},
		{"tools/other/up", "goes through a symlink"},
		{"docs", "no plugin.yaml in docs"},
		{"plugins", "no plugin.yaml in plugins"},
		{"plugins/acme/plugin.yaml", "isn't a folder"},
		{"nowhere", "no folder nowhere in the repository"},
		{"Plugins/Acme", "no folder Plugins/Acme in the repository"},
		{"plugins/ACME", "capital letters"},
	}
	for _, tt := range tests {
		_, err := s.Add(ctx, subSrc(r, tt.path), yes)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("--path %s: %v; want an error with %q", tt.path, err, tt.want)
		}
	}
	if list, _ := s.List(ctx); len(list) != 0 {
		t.Errorf("installed %+v", list)
	}
	noStaging(t, s)
}

func TestClonePath(t *testing.T) {
	for _, tt := range []struct{ dir, sub, want string }{
		{"/p/n/abc", "", "/p/n/abc"},
		{"/p/n/abc/a/b", "a/b", "/p/n/abc"},
		{"/p/n/abc/a", "a", "/p/n/abc"},
	} {
		if got := clonePath(filepath.FromSlash(tt.dir), tt.sub); got != filepath.FromSlash(tt.want) {
			t.Errorf("clonePath(%q, %q) = %q", tt.dir, tt.sub, got)
		}
	}
}

func TestAddNormalisesSubfolder(t *testing.T) {
	s, ctx := service(t), context.Background()
	r := monorepo(t)
	p, err := s.Add(ctx, subSrc(r, "./plugins//acme/"), yes)
	if err != nil {
		t.Fatal(err)
	}
	if p.Subdir() != "plugins/acme" || filepath.Base(filepath.Dir(p.Dir)) != "plugins" {
		t.Errorf("installed %+v", p)
	}
	if c, err := s.Update(ctx, "acme-planning", func(Change) (bool, error) { return true, nil }); err != nil || !c.Current {
		t.Errorf("update: %+v, %v", c, err)
	}
}
