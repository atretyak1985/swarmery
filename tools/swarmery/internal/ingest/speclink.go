package ingest

// Attribution of a specification store to the code it specifies.
//
// A spec store keeps the specifications of several projects in one place, apart
// from the code, and an agent works on them inside the project's folder there:
//
//	<store>/registry.yaml          projects: [{id: orders, path: projects/orders}]
//	<store>/settings.local.yaml    repoLinks: {orders/orders: /home/dev/orders}
//	<store>/projects/orders/       the agent's cwd
//
// That folder is no ancestor, worktree or subdirectory of the checkout, so by
// path alone it became a second project with the same name. The store itself
// says which checkout it belongs to; this file reads that.

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// specStoreMaxDepth bounds the walk from a cwd up to the store root: the store
// keeps projects two levels down, and an agent may stand a little deeper.
const specStoreMaxDepth = 6

// specLinkedPath maps a cwd inside a spec store's project folder to the
// linked code checkout, and returns every other path unchanged. A pinned row at
// path keeps its own sessions, as pinning does in HealProjectAttribution.
//
// It decides only where NEW sessions go: HealProjectAttribution does not consult
// it, so rows minted earlier keep their history and are never merged or deleted.
func specLinkedPath(q dbtx, path string) string {
	target := specStoreCheckout(path)
	if target == "" {
		return path
	}
	var pinned int
	if err := q.QueryRow(`SELECT pinned FROM projects WHERE path = ?`, path).Scan(&pinned); err == nil && pinned != 0 {
		return path
	}
	return target
}

// specStoreCheckout returns the checkout linked to the store project that holds
// path, or "" when path is in no store, or the store names no single existing
// checkout for it.
func specStoreCheckout(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	dir := filepath.Clean(path)
	for i := 0; i < specStoreMaxDepth; i++ {
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
		var registry struct {
			Projects []struct {
				ID   string `yaml:"id"`
				Path string `yaml:"path"`
			} `yaml:"projects"`
		}
		if !readYAML(filepath.Join(dir, "registry.yaml"), &registry) {
			continue
		}
		for _, p := range registry.Projects {
			if p.ID == "" || p.Path == "" {
				continue
			}
			root := filepath.Join(dir, p.Path)
			if path == root || strings.HasPrefix(path, root+"/") {
				return linkedCheckout(dir, p.ID)
			}
		}
	}
	return ""
}

// linkedCheckout picks the checkout of project id from the store's machine-local
// links: the repository named like the project, else the only one linked.
// Several repositories with no such name are ambiguous and yield "".
func linkedCheckout(store, id string) string {
	var settings struct {
		RepoLinks map[string]string `yaml:"repoLinks"`
	}
	if !readYAML(filepath.Join(store, "settings.local.yaml"), &settings) {
		return ""
	}
	target, ok := settings.RepoLinks[id+"/"+id]
	if !ok {
		for key, dir := range settings.RepoLinks {
			if !strings.HasPrefix(key, id+"/") {
				continue
			}
			if target != "" {
				return ""
			}
			target = dir
		}
	}
	if !filepath.IsAbs(target) {
		return ""
	}
	target = filepath.Clean(target)
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		return ""
	}
	return target
}

// maxSpecFileSize bounds a store file; the real ones are under a few kilobytes.
const maxSpecFileSize = 1 << 20

// readYAML decodes a small regular file. The directory comes from a session's
// cwd, so anything else under that name (a FIFO would block the ingester, a huge
// file would fill its memory) is treated as absent.
func readYAML(path string, into any) bool {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxSpecFileSize {
		return false
	}
	raw, err := os.ReadFile(path)
	return err == nil && yaml.Unmarshal(raw, into) == nil
}
