package plugins

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/zion-off/blanc/internal/atomicfile"
)

const (
	cacheFile   = "plugins.json"
	cacheFormat = 2
)

type cacheKey struct {
	path    string
	size    int64
	modTime int64
}

func (k cacheKey) known() bool { return k.path != "" }

type cacheEntry struct {
	Size     int64  `json:"size"`
	ModTime  int64  `json:"mod_time"`
	Describe answer `json:"describe"`
}

type cacheContent struct {
	Format  int                   `json:"format"`
	Plugins map[string]cacheEntry `json:"plugins"`
}

type cache struct {
	path string
	log  *slog.Logger
	mu   sync.Mutex
}

func newCache(stateDir string, log *slog.Logger) *cache {
	if stateDir == "" {
		return &cache{log: log}
	}
	return &cache{path: filepath.Join(stateDir, cacheFile), log: log}
}

func (c *cache) lookup(key cacheKey) (answer, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.read().Plugins[key.path]
	if !ok || entry.Size != key.size || entry.ModTime != key.modTime {
		return answer{}, false
	}
	return entry.Describe, true
}

func (c *cache) store(key cacheKey, a answer) {
	if c.path == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	content := c.read()
	content.Plugins[key.path] = cacheEntry{Size: key.size, ModTime: key.modTime, Describe: a}
	if err := c.write(content); err != nil {
		c.log.Warn("plugin cache not written", "path", c.path, "error", err)
	}
}

func (c *cache) read() cacheContent {
	content := cacheContent{}
	if c.path != "" {
		data, err := os.ReadFile(c.path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			c.log.Warn("plugin cache not read", "path", c.path, "error", err)
		case json.Unmarshal(data, &content) != nil:
			c.log.Warn("plugin cache ignored: not valid JSON", "path", c.path)
			content = cacheContent{}
		case content.Format != cacheFormat:
			c.log.Debug("plugin cache ignored: written in another format", "path", c.path, "format", content.Format)
			content = cacheContent{}
		}
	}
	content.Format = cacheFormat
	if content.Plugins == nil {
		content.Plugins = map[string]cacheEntry{}
	}
	return content
}

func (c *cache) write(content cacheContent) error {
	data, err := json.Marshal(content)
	if err != nil {
		return err
	}
	return atomicfile.Write(c.path, data, atomicfile.Private)
}
