package tui

import (
	"image/color"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	metaHeader      = "META"
	metaRemoveGlyph = "×"
	metaAddLabel    = "+ add"
	metaEmptyLabel  = "(empty)"
)

func (p *inspectorPane) meta(it domain.Item) {
	p.text(p.t.dim, 0, metaHeader)
	for i, key := range it.Meta.Keys() {
		p.metaEntry(it, i, key)
	}
	p.metaPending(it)
}

func (p *inspectorPane) metaEntry(it domain.Item, idx int, key string) {
	if p.v.marks.shown(metaMark(it.ID, key)) {
		p.metaRemoving(key, it.Meta[key])
		return
	}
	p.metaRemovableKey(it, idx, key)
	if p.editing(it, fieldMetaValue, key) {
		p.editor(it, "")
		return
	}
	p.metaValue(it, idx, it.Meta[key])
}

func (p *inspectorPane) metaRemoving(key, value string) {
	t := p.t
	p.row(func(l *ln) {
		l.fadedPainter(t, t.card)(t.dim, 0, p.metaKeyCell(key))
		l.putPending(t, t.card, pendingGlyph)
	})
	base, lines := p.metaValueLines(value)
	for _, line := range lines {
		p.row(func(l *ln) { l.fadedPainter(t, t.card)(base, 0, line) })
	}
}

func (p *inspectorPane) metaKeyCell(key string) string {
	return fit(truncateLeft(key, p.contentW()-2), p.contentW()-1)
}

func (p *inspectorPane) metaRemovableKey(it domain.Item, idx int, key string) {
	t, cw := p.t, p.contentW()
	row := p.row(func(l *ln) {
		l.put(t, t.dim, t.card, 0, p.metaKeyCell(key))
		fg, a := t.hoverText(t.dim, p.hoveredAt(hitInspectorMetaRemove, idx))
		l.put(t, fg, t.card, a, metaRemoveGlyph)
	})
	p.hit(row, cw-2, 2, p.targetAt(hitInspectorMetaRemove, it, idx))
}

func (p *inspectorPane) metaFixedKey(key string) {
	p.row(func(l *ln) { l.put(p.t, p.t.dim, p.t.card, 0, p.metaKeyCell(key)) })
}

func (p *inspectorPane) metaValueLines(value string) (color.Color, []string) {
	if value == "" {
		return p.t.dim, []string{metaEmptyLabel}
	}
	return p.t.text, wrapText(value, p.contentW())
}

func (p *inspectorPane) metaValue(it domain.Item, idx int, value string) {
	base, lines := p.metaValueLines(value)
	fg, a := p.t.hoverText(base, p.hoveredAt(hitInspectorMeta, idx))
	for _, line := range lines {
		row := p.text(fg, a, line)
		p.hit(row, 0, p.contentW(), p.targetAt(hitInspectorMeta, it, idx))
	}
}

func (p *inspectorPane) metaPending(it domain.Item) {
	kind, key, ok := p.v.editor.pendingKey(editTarget{p.v.c.list.ID, it.ID})
	switch {
	case ok && kind == fieldMetaKey:
		p.editor(it, "")
	case ok:
		p.metaFixedKey(key)
		p.editor(it, "")
	default:
		fg, a := p.t.hoverText(p.t.accentText, p.hovered(hitInspectorMetaAdd))
		row := p.text(fg, attrBold|a, metaAddLabel)
		p.hit(row, 0, textWidth(metaAddLabel), p.target(hitInspectorMetaAdd, it))
	}
}
