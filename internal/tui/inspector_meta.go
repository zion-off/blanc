package tui

import (
	"github.com/zion-off/blanc/internal/domain"
)

const (
	metaHeader     = "META"
	metaEmptyLabel = "(empty)"
)

func (p *inspectorPane) meta(it domain.Item) {
	p.text(p.t.dim, 0, metaHeader)
	for _, key := range it.Meta.Keys() {
		p.metaKey(key)
		p.metaValue(it.Meta[key])
	}
}

func (p *inspectorPane) metaKey(key string) {
	p.text(p.t.dim, 0, truncateLeft(key, p.contentW()-1))
}

func (p *inspectorPane) metaValue(value string) {
	if value == "" {
		p.text(p.t.dim, 0, metaEmptyLabel)
		return
	}
	for _, line := range wrapText(value, p.contentW()) {
		p.text(p.t.text, 0, line)
	}
}
