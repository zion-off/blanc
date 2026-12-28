package tui

import (
	"context"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"
)

type appDeps struct {
	ctx      context.Context
	menus    context.Context
	services Services
	keys     *keymap
	theme    string
	corners  string
	colors   map[string]map[string]string
	view     ViewSpec
	activity ActivitySettings
	prefs    Preferences
	scroll   AutoScrollSettings
	log      *slog.Logger
	now      func() time.Time
}

type model struct {
	th      *theme
	ws      *workspace
	ov      *overlays
	ctl     *controller
	ptr     *pointer
	scr     *screen
	keys    *keymap
	resolve *resolver
	hits    *hitMap
	hover   hitTarget
	drag    *dragState
	toast   *toaster
	live    *liveSync
	loads   *loader
	view    ViewSpec
	ctx     context.Context
	log     *slog.Logger
	w, h    int
	frame   string
}

func newModel(d appDeps) *model {
	mode, known := normalizeTheme(d.theme)
	if !known {
		d.log.Warn("unknown theme; using auto", "theme", d.theme)
	}
	cornerName, knownCorners := normalizeCorners(d.corners)
	if !knownCorners {
		d.log.Warn("unknown corners; using square", "corners", d.corners)
	}
	th := newTheme(mode, d.colors, cornerName)
	for _, w := range th.warnings {
		d.log.Warn("theme color ignored", "problem", w)
	}
	m := &model{
		th: th, ws: newWorkspace(th), keys: d.keys, resolve: newResolver(d.keys.bindings),
		hits: &hitMap{}, drag: &dragState{}, toast: &toaster{}, view: d.view, ctx: d.ctx, log: d.log,
		live: newLiveSync(d.services.Changes, d.log),
	}
	if d.prefs == nil {
		d.prefs = noPreferences{}
	}
	m.ws.scroller = newAutoScroller(d.scroll, d.log)
	activity := newActivityClock(d.activity)
	inspector := newInspectorMemory(d.prefs, d.log)
	m.ws.split.width = inspector.restore()
	layout := newLayoutMemory(d.prefs, d.log)
	m.ws.inspectorHidden = layout.inspectorHidden()
	m.ov = &overlays{modals: &modalStack{}, field: newNewListField(th)}
	m.loads = &loader{ctx: d.ctx, lists: d.services.Lists, items: d.services.Items, statuses: d.services.Statuses, live: m.live, log: d.log}
	ops := &operations{ctx: d.ctx, lists: d.services.Lists, items: d.services.Items, statuses: d.services.Statuses, held: workspaceItems{m.ws}, checkLimit: d.services.CheckLimit, log: d.log, inflight: &inflight{}}
	m.ctl = &controller{
		th: th, ws: m.ws, ov: m.ov, loads: m.loads, toast: m.toast, hits: m.hits, sched: &reloadScheduler{}, keys: d.keys, view: d.view,
		ops: ops, inspector: inspector, layout: layout, columns: newColumnMemory(d.prefs, d.log), activity: activity, autoHide: newAutoHider(d.activity.AutoHideAfterDays, d.prefs, d.log), catalog: d.services.Statuses,
		suggest: &suggester{menus: d.menus, assignees: d.services.Assignees, log: d.log},
		actions: &actionRunner{runs: d.ctx, menus: d.menus, actions: d.services.Actions, log: d.log, inflight: ops.inflight},
		size:    func() (int, int) { return m.w, m.h }, now: d.now, log: d.log,
	}
	m.ov.editor = newInlineEditor(th, func(owner saveOwner) itemSaves { return ops.by(owner) }, workspaceItems{m.ws}, m.ctl.suggest, d.log)
	m.ptr = &pointer{c: m.ctl, hits: m.hits, ws: m.ws, ov: m.ov, drag: m.drag, hover: &m.hover, clicks: newClickTracker(d.now), lights: newClickTracker(d.now)}
	m.scr = &screen{activity: activity, th: th, ws: m.ws, ov: m.ov, keys: d.keys, hits: m.hits, toast: m.toast, drag: m.drag, now: d.now, log: d.log, offers: d.services.Actions.Offers}
	m.refresh()
	return m
}

func (m *model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.loads.boot(), m.ctl.activity.start(), m.ctl.autoHide.schedule()}
	if m.th.mode == themeAuto {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}
	return tea.Batch(cmds...)
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.route(msg)
	m.live.watch(m.ctl.scope())
	m.refresh()
	return m, cmd
}

func (m *model) route(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.ov.modals.setSize(msg.Width, msg.Height)
	case tea.BackgroundColorMsg:
		if m.th.setBackground(msg.IsDark()) {
			m.log.Debug("theme follows terminal background", "dark", msg.IsDark())
		}
	case tea.ColorProfileMsg:
		if m.th.setProfile(msg.Profile) {
			m.log.Debug("color depth detected", "depth", m.th.depth.String())
		}
	case tea.KeyPressMsg:
		return m.onKey(msg)
	case tea.PasteMsg:
		return m.onPaste(msg)
	case tea.MouseMsg:
		return m.onMouse(msg)
	case bootMsg:
		return m.onBoot(msg)
	case loadedMsg:
		return m.ctl.applyLoaded(msg)
	case opResultMsg:
		return m.ctl.applyResult(msg)
	case moveSavedMsg:
		return m.ctl.moveSaved(msg)
	case jobGraceMsg:
		msg.job.grace()
	case jobReportMsg:
		return msg.to.reported(msg.job)
	case suggestionsMsg:
		return m.ctl.suggest.deliver(msg)
	case actionsLoadingMsg:
		return m.ctl.openLoadingActions(msg)
	case lateActionsMsg:
		return m.ctl.fillLoadingActions(msg)
	case pickerProgressMsg:
		return m.ctl.showPickerProgress(msg)
	case actionsMsg:
		return m.ctl.applyActions(msg)
	case runningActionProgressMsg:
		return m.ctl.showRunningActionProgress(msg)
	case actionDoneMsg:
		return m.ctl.applyActionDone(msg)
	case changeMsg:
		m.log.Debug("change received", "entity", msg.change.Entity, "op", msg.change.Op, "list_id", msg.change.ListID)
		return tea.Batch(m.ctl.sched.request(m.ctl.onChange(msg.change)), m.live.wait())
	case feedClosedMsg:
		m.live.markClosed()
	case reloadTickMsg:
		return m.ctl.reload(m.ctl.sched.take())
	case activityTickMsg:
		return m.ctl.onActivityTick()
	case autoHideTickMsg:
		return m.ctl.onAutoHideTick()
	case dragScrollMsg:
		return m.ptr.onDragScroll()
	case toastExpiredMsg:
		m.toast.expire(msg.seq)
	}
	return nil
}

// onBoot shows the first load and then starts taking changes. After a
// failed load the changes wait in the subscription until a load succeeds,
// so none is lost or applied to a board that is not there.
func (m *model) onBoot(msg bootMsg) tea.Cmd {
	cmd := m.ctl.applyBoot(msg)
	if msg.err != nil {
		return cmd
	}
	return tea.Batch(cmd, m.live.attach(msg.sub))
}

func (m *model) refresh() {
	m.ws.view().settle(m.ov.editor.item())
	m.scr.w, m.scr.h, m.scr.hover = m.w, m.h, m.hover
	m.frame = m.scr.compose()
}

func (m *model) View() tea.View {
	view := tea.NewView(m.frame)
	view.AltScreen = true
	view.MouseMode = tea.MouseModeAllMotion
	view.WindowTitle = m.ctl.windowTitle()
	return view
}

func isCountable(k actionKind) bool {
	switch k {
	case actDown, actUp, actTop, actBottom, actHalfPageDown, actHalfPageUp, actMoveDown, actMoveUp:
		return true
	}
	return false
}

func (m *model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.ov.modals.open():
		return m.ov.modals.update(msg)
	case m.ov.popover != nil:
		return m.popoverKey(msg)
	case m.ov.peek != nil:
		m.ctl.dismissPeek("key " + msg.String())
		return nil
	case m.ov.editor.active():
		return m.ov.editor.key(msg)
	case m.ov.field.active:
		return m.fieldKey(msg)
	}
	if cd := m.ws.focused(); cd != nil && cd.filtering {
		return m.ctl.filterKey(cd, msg)
	}
	key := msg.String()
	if len(key) == 1 && key[0] >= '1' && key[0] <= '9' && len(m.resolve.pending) == 0 {
		m.ctl.digit(m.resolve, int(key[0]-'0'))
	}
	res := m.resolve.feed(key)
	if !res.matched {
		return nil
	}
	if res.act.Count > 0 && isCountable(res.act.Kind) {
		m.ctl.undoJump()
	} else {
		m.ctl.jump = jumpMemory{}
	}
	return m.ctl.perform(res.act)
}

func (m *model) popoverKey(msg tea.KeyPressMsg) tea.Cmd {
	p := m.ov.popover
	result, idx := p.key(msg)
	switch result {
	case popoverClosed:
		m.ov.popover = nil
	case popoverPicked:
		m.ov.popover = nil
		return m.ctl.pickStatus(p, idx)
	}
	return nil
}

func (m *model) fieldKey(msg tea.KeyPressMsg) tea.Cmd {
	if !m.ov.field.admits(msg) {
		return nil
	}
	switch {
	case isCancelKey(msg):
		m.ov.field.close()
		return nil
	case msg.String() == "enter":
		return m.ctl.submitNewList()
	}
	return m.ov.field.update(msg)
}

func (m *model) onPaste(msg tea.PasteMsg) tea.Cmd {
	switch {
	case m.ov.modals.open():
		return m.ov.modals.update(msg)
	case m.ov.editor.active():
		return m.ov.editor.paste(msg)
	case m.ov.field.active && m.ov.field.admits(msg):
		return m.ov.field.update(msg)
	case m.ov.field.active:
		return nil
	}
	if cd := m.ws.focused(); cd != nil && cd.filtering {
		return m.ctl.filterPaste(cd, msg)
	}
	m.log.Debug("paste ignored outside text fields", "bytes", len(msg.Content))
	return nil
}

func (m *model) onMouse(msg tea.MouseMsg) tea.Cmd {
	kind, mouse, ok := classify(msg)
	if !ok || !m.scr.usable() {
		return nil
	}
	if m.ov.modals.open() {
		return m.onModalMouse(kind, mouse)
	}
	return m.ptr.handle(kind, mouse.X, mouse.Y)
}

func (m *model) modalRect() rect {
	top := m.ov.modals.top()
	if top == nil {
		return rect{}
	}
	view := top.view()
	return placeModal(m.ws, top, m.w, m.h, textWidthMax(view), lineCount(view))
}

func (m *model) onModalMouse(kind mouseKind, mouse tea.Mouse) tea.Cmd {
	box := m.modalRect()
	if !box.contains(mouse.X, mouse.Y) {
		if kind == mousePress {
			m.log.Debug("modal dismissed by outside click")
			m.ov.modals.cancelTop()
		}
		return nil
	}
	return m.ov.modals.update(modalMouse{x: mouse.X - box.x - boxInsetX, y: mouse.Y - box.y - boxInsetY, kind: kind})
}
