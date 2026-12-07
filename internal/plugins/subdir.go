package plugins

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bluegardenproject/tracks/internal/plugin"
)

// locate returns the plugin's folder in the checked-out clone root: the
// root itself for no subdir. The folder must be a real one inside the
// clone, with no symlink on the way, and hold a plugin.yaml.
func locate(root, subdir string) (string, error) {
	if subdir == "" {
		return root, nil
	}
	if clean, err := CleanPath(subdir); err != nil || clean != subdir {
		if err == nil {
			err = fmt.Errorf("--path %s isn't a clean folder: %s", subdir, clean)
		}
		return "", err
	}
	if err := exactCase(root, subdir); err != nil {
		return "", err
	}
	folder := filepath.Join(root, filepath.FromSlash(subdir))
	real, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", fmt.Errorf("no folder %s in the repository: check --path", subdir)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, real)
	switch {
	case err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)):
		return "", fmt.Errorf("--path %s leads out of the repository through a symlink; name a folder inside it", subdir)
	case rel != filepath.FromSlash(subdir):
		return "", fmt.Errorf("--path %s goes through a symlink; name the real folder", subdir)
	}
	info, err := os.Stat(folder)
	switch {
	case err != nil || !info.IsDir():
		return "", fmt.Errorf("%s in the repository isn't a folder: check --path", subdir)
	}
	if _, err := os.Lstat(filepath.Join(folder, plugin.File)); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("no %s in %s: --path names the folder that holds it", plugin.File, subdir)
	}
	return folder, nil
}

// exactCase checks that every folder of subdir is spelt as it is in
// root: a case-insensitive filesystem would find it however it's
// written, but git's paths wouldn't match.
func exactCase(root, subdir string) error {
	dir := root
	for _, part := range strings.Split(subdir, "/") {
		entries, err := os.ReadDir(dir)
		if err != nil || !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == part }) {
			return fmt.Errorf("no folder %s in the repository: check --path, and its capital letters", subdir)
		}
		dir = filepath.Join(dir, part)
	}
	return nil
}

// clonePath is the clone's root: dir, a plugin's installed folder, less
// the subdir it's in.
func clonePath(dir, subdir string) string {
	if subdir == "" {
		return dir
	}
	return strings.TrimSuffix(dir, string(filepath.Separator)+filepath.FromSlash(subdir))
}
