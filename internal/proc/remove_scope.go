package proc

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tsdo/internal/control"
	"tsdo/internal/i18n"
	"tsdo/internal/opstore"
	"tsdo/internal/persist"
)

// Only the files produced by this replica are eligible. In particular, do
// not open an unknown directory (even tsnet), probe a nested server or
// follow a link to decide whether its contents are disposable.
type removalTree map[string]os.FileInfo

func scopeError() error { return errors.New(i18n.T("cli.uninstall.scope")) }

func generationDir(name string) bool {
	id, ok := strings.CutPrefix(name, "generation-")
	return ok && control.IsHex(id, 32)
}

func ownedFile(parent, name string) bool {
	if generationDir(parent) {
		switch name {
		case "authorization.json", "complete.json", "submissions.jsonl", "submissions.first", "submissions.head", "submissions.pending":
			return true
		}
		return false
	}
	switch parent {
	case ".":
		switch name {
		case "generations.json", "conversion.first", "state.json", "group.json", "tailcat.json", lockName,
			"submissions.jsonl", "submissions.first", "submissions.head", "submissions.pending":
			return true
		}
	case "upgrade":
		switch name {
		case "phase.json", "authorization.json", "complete.json", "submissions.pending", "submissions.jsonl", "submissions.first", "submissions.head":
			return true
		}
	case "ops":
		node, ok := strings.CutSuffix(name, ".jsonl")
		return ok && opstore.ValidNode(node)
	case "group":
		return name == "replica.key"
	case "logs":
		return name == "server.log"
	}
	return false
}

func inspectTree(dir string, info, marker os.FileInfo) (removalTree, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, scopeError()
	}
	defer root.Close()
	if fi, err := root.Lstat("."); err != nil || !os.SameFile(fi, info) {
		return nil, scopeError()
	}
	tree := removalTree{}
	dirs := []string{"."}
	for i := 0; i < len(dirs); i++ {
		parent := dirs[i]
		children, err := fs.ReadDir(root.FS(), parent)
		if err != nil {
			return nil, scopeError()
		}
		for _, child := range children {
			name := child.Name()
			path := filepath.Join(parent, name)
			fi, err := root.Lstat(path)
			if err != nil || !localEntry(info, fi) {
				return nil, scopeError()
			}
			switch {
			case parent == "." && (name == "start.lock" || name == removing && marker == nil):
				return nil, errors.New(i18n.T("cli.err.busy"))
			case fi.IsDir():
				if parent != "." || !generationDir(name) && name != "upgrade" && name != "ops" && name != "logs" && name != "group" &&
					!(name == removing && marker != nil && os.SameFile(marker, fi)) {
					return nil, scopeError()
				}
				dirs = append(dirs, path)
			case !fi.Mode().IsRegular() || fi.Mode().Perm()&0111 != 0 || !ownedFile(parent, name):
				return nil, scopeError()
			}
			tree[path] = fi
		}
	}
	if marker != nil && tree[removing] == nil {
		return nil, scopeError()
	}
	return tree, nil
}

// The lease may create server.lock. Detached server output may grow as it
// stops. Replacing the original directories, identities, logs or evidence
// requires another review even when the new files are individually valid.
func (tree removalTree) matches(old removalTree) bool {
	for path, prior := range old {
		now := tree[path]
		if now == nil || !os.SameFile(now, prior) {
			return false
		}
		if !now.IsDir() && path != lockName && path != filepath.Join("logs", "server.log") && !persist.Unchanged(prior, now) {
			return false
		}
	}
	for path := range tree {
		if path != lockName && path != removing && old[path] == nil {
			return false
		}
	}
	return true
}

// The replica has been detached into a private sibling. Unlink only these
// inspected entries, leaves first. Never recursively traverse a late arrival.
func (tree removalTree) erase(dir string, info os.FileInfo) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if fi, err := root.Lstat("."); err != nil || !os.SameFile(info, fi) {
		return scopeError()
	}
	paths := make([]string, 0, len(tree))
	for name := range tree {
		paths = append(paths, name)
	}
	slices.Sort(paths)
	slices.Reverse(paths)
	for _, path := range paths {
		cur, err := root.Lstat(path)
		if err != nil || !os.SameFile(tree[path], cur) || !localEntry(info, cur) {
			return scopeError()
		}
		if err := root.Remove(path); err != nil {
			return err
		}
	}
	if err := root.Close(); err != nil {
		return err
	}
	return os.Remove(dir)
}
