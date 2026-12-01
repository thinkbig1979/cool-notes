package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/thinkbig1979/cool-notes/internal/config"
	"github.com/thinkbig1979/cool-notes/internal/store"
)

func newTestModel(t *testing.T, notes ...string) *Model {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	if notes != nil {
		if err := os.WriteFile(path, []byte(store.Serialize(notes)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m, err := New(Options{ConfigDir: filepath.Join(dir, "cfg"), FileFlag: path})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "ctrl+t":
			msg = tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}
		case "ctrl+w":
			msg = tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}
		case "ctrl+alt+backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace, Mod: tea.ModCtrl | tea.ModAlt}
		case "alt+left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt}
		case "f2":
			msg = tea.KeyPressMsg{Code: tea.KeyF2}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "ctrl+z":
			msg = tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl}
		case "ctrl+f":
			msg = tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}
		case "alt+shift+left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt | tea.ModShift}
		case "alt+shift+right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModAlt | tea.ModShift}
		case "shift+enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
		case "backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		case "ctrl+r":
			msg = tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "alt+a":
			msg = tea.KeyPressMsg{Code: 'a', Mod: tea.ModAlt}
		case "alt+n":
			msg = tea.KeyPressMsg{Code: 'n', Mod: tea.ModAlt}
		default:
			for _, r := range k {
				m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
			continue
		}
		m.Update(msg)
	}
}

// clickAt clicks a cell given in app coordinates, converting it to the
// terminal coordinates a real click would report.
func clickAt(m *Model, x, y int) {
	m.Update(tea.MouseClickMsg{X: x + m.mx, Y: y + m.my, Button: tea.MouseLeft})
}

func fileNotes(t *testing.T, m *Model) []string {
	t.Helper()
	data, err := os.ReadFile(m.file.Path)
	if err != nil {
		t.Fatal(err)
	}
	return store.Parse(string(data))
}

func TestNewFileStartsWithOneSavedNote(t *testing.T) {
	m := newTestModel(t)
	if len(m.tabs) != 1 {
		t.Fatalf("tabs = %d", len(m.tabs))
	}
	if got := fileNotes(t, m); !reflect.DeepEqual(got, []string{""}) {
		t.Fatalf("file = %q", got)
	}
}

func TestNewTabAppendsAndCloseDeletesAfterConfirm(t *testing.T) {
	m := newTestModel(t, "first")
	press(m, "ctrl+t", "second")
	m.Flush()
	if got := fileNotes(t, m); !reflect.DeepEqual(got, []string{"first", "second"}) {
		t.Fatalf("after add: %q", got)
	}
	press(m, "ctrl+alt+backspace")
	if m.modal != modalConfirmDelete {
		t.Fatal("no confirmation shown")
	}
	press(m, "esc")
	if len(m.tabs) != 2 || m.modal != modalNone {
		t.Fatal("esc should cancel")
	}
	press(m, "ctrl+alt+backspace", "enter") // Delete is focused by default
	m.Flush()
	if got := fileNotes(t, m); !reflect.DeepEqual(got, []string{"first"}) {
		t.Fatalf("after delete: %q", got)
	}
	if m.active != 0 {
		t.Fatalf("active = %d", m.active)
	}
	// Deleting the last note leaves one empty note.
	press(m, "ctrl+alt+backspace", "y")
	m.Flush()
	if len(m.tabs) != 1 || m.ed().Text() != "" {
		t.Fatalf("tabs after deleting last: %d %q", len(m.tabs), m.ed().Text())
	}
}

// Many terminals send Ctrl+Backspace as ^W, so Ctrl+W must delete the
// previous word, like it does in shells, and never the note.
func TestCtrlWDeletesWordNotNote(t *testing.T) {
	m := newTestModel(t, "")
	press(m, "hello world", "ctrl+w")
	if m.modal != modalNone || len(m.tabs) != 1 {
		t.Fatalf("modal %v tabs %d, want no delete prompt", m.modal, len(m.tabs))
	}
	if got := m.ed().Text(); got != "hello " {
		t.Fatalf("text = %q, want %q", got, "hello ")
	}
}

func TestCtrlWDeletesWordInFindQuery(t *testing.T) {
	m := newTestModel(t, "note")
	press(m, "ctrl+f", "foo bar", "ctrl+w")
	if m.search == nil {
		t.Fatal("find bar closed")
	}
	if got := m.search.query.Text(); got != "foo " {
		t.Fatalf("query = %q, want %q", got, "foo ")
	}
}

func TestTypingInConfirmDialogDoesNotEdit(t *testing.T) {
	m := newTestModel(t, "keep")
	press(m, "ctrl+alt+backspace", "zz")
	if m.ed().Text() != "keep" || m.modal != modalConfirmDelete {
		t.Fatalf("text %q modal %v", m.ed().Text(), m.modal)
	}
}

func TestExternalChangeReloadsWhenClean(t *testing.T) {
	m := newTestModel(t, "a", "b")
	os.WriteFile(m.file.Path, []byte(store.Serialize([]string{"a edited", "b", "c"})), 0o600)
	ext, err := m.file.CheckExternal()
	if err != nil || ext == nil {
		t.Fatalf("no change detected: %v", err)
	}
	m.applyExternal(ext)
	if got := m.texts(); !reflect.DeepEqual(got, []string{"a edited", "b", "c"}) {
		t.Fatalf("tabs = %q", got)
	}
}

func TestExternalChangeWhileDirtyKeepsBoth(t *testing.T) {
	m := newTestModel(t, "mine")
	press(m, "X")
	if !m.dirty() {
		t.Fatal("expected unsaved edits")
	}
	theirs := store.Serialize([]string{"theirs"})
	os.WriteFile(m.file.Path, []byte(theirs), 0o600)
	ext, _ := m.file.CheckExternal()
	m.applyExternal(ext)
	m.Flush()
	if got := fileNotes(t, m); !reflect.DeepEqual(got, []string{"Xmine"}) {
		t.Fatalf("file = %q", got)
	}
	backups, _ := filepath.Glob(m.file.Path + ".conflict-*.bak")
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if data, _ := os.ReadFile(backups[0]); string(data) != theirs {
		t.Fatalf("backup = %q", data)
	}
}

func TestExternalChangeOverwrittenBySaveIsKept(t *testing.T) {
	m := newTestModel(t, "mine")
	press(m, "X")
	theirs := store.Serialize([]string{"theirs"})
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(m.file.Path, []byte(theirs), 0o600)
	// The poll reads their version, then our save lands before the poll's
	// result is handled, so the model is clean when it arrives.
	ext, _ := m.file.CheckExternal()
	m.Update(m.saveCmd()())
	if m.dirty() {
		t.Fatal("save should have finished")
	}
	m.Update(externalMsg{ext: ext})
	if got := m.texts(); !reflect.DeepEqual(got, []string{"Xmine"}) {
		t.Fatalf("tabs = %q, want our text kept", got)
	}
	if got := fileNotes(t, m); !reflect.DeepEqual(got, []string{"Xmine"}) {
		t.Fatalf("file = %q", got)
	}
	backups, _ := filepath.Glob(m.file.Path + ".conflict-*.bak")
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if data, _ := os.ReadFile(backups[0]); string(data) != theirs {
		t.Fatalf("backup = %q", data)
	}
}

func TestFlushReportsBackup(t *testing.T) {
	m := newTestModel(t, "mine")
	press(m, "X")
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(m.file.Path, []byte(store.Serialize([]string{"theirs"})), 0o600)
	if err := m.Flush(); err != nil {
		t.Fatal(err)
	}
	if b := m.FlushBackup(); b == "" || !strings.Contains(b, ".conflict-") {
		t.Fatalf("FlushBackup = %q", b)
	}
}

func TestStateRestoredOnReopen(t *testing.T) {
	m := newTestModel(t, "one", "two\nsecond line")
	press(m, "alt+left") // wraps to the last note
	m.ed().SetCursor(m.ed().Cursor())
	m.Flush()
	m2, err := New(Options{ConfigDir: m.opts.ConfigDir, FileFlag: m.file.Path})
	if err != nil {
		t.Fatal(err)
	}
	if m2.active != 1 {
		t.Fatalf("active = %d", m2.active)
	}
}

func TestStateRestoredThroughSymlink(t *testing.T) {
	m := newTestModel(t, "one", "two")
	link := filepath.Join(t.TempDir(), "link.txt")
	if err := os.Symlink(m.file.Path, link); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	m, err := New(Options{ConfigDir: m.opts.ConfigDir, FileFlag: link})
	if err != nil {
		t.Fatal(err)
	}
	press(m, "alt+left")
	m.Flush()
	m2, err := New(Options{ConfigDir: m.opts.ConfigDir, FileFlag: link})
	if err != nil {
		t.Fatal(err)
	}
	if m2.active != 1 {
		t.Fatalf("active = %d, want the note open at quit", m2.active)
	}
}

func TestViewFitsEverySize(t *testing.T) {
	notes := make([]string, 15)
	for i := range notes {
		notes[i] = fmt.Sprintf("Note number %d with a long title\n\tbody", i)
	}
	for _, size := range [][2]int{{20, 5}, {40, 10}, {60, 20}, {80, 24}, {200, 50}} {
		for _, mod := range []modal{modalNone, modalConfirmDelete, modalHelp} {
			m := newTestModel(t, notes...)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			m.active = 14
			m.modal = mod
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != size[1] {
				t.Errorf("%v modal %d: %d lines", size, mod, len(lines))
			}
			for i, l := range lines {
				if w := lipgloss.Width(l); w != size[0] {
					t.Errorf("%v modal %d: line %d width %d", size, mod, i, w)
					break
				}
			}
		}
	}
}

func TestTabBarOverflowKeepsActiveVisible(t *testing.T) {
	notes := make([]string, 15)
	for i := range notes {
		notes[i] = fmt.Sprintf("Tab %02d", i)
	}
	m := newTestModel(t, notes...)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	m.switchTab(14)
	bar := m.viewTabBar()
	if !strings.Contains(bar, "Tab 14") || !strings.Contains(bar, "‹") {
		t.Fatalf("bar = %q", bar)
	}
	if strings.Contains(bar, "Tab 00") {
		t.Fatal("first tab should be scrolled off")
	}
	m.switchTab(0)
	bar = m.viewTabBar()
	if !strings.Contains(bar, "Tab 00") || !strings.Contains(bar, "›") {
		t.Fatalf("bar = %q", bar)
	}
	// Clicking the › arrow reveals the next hidden tab.
	for _, h := range m.hits {
		if h.kind == hitNext {
			clickAt(m, h.x0, h.y)
		}
	}
	if m.active == 0 {
		t.Fatal("› did not switch tab")
	}
}

func TestThemeCyclePersists(t *testing.T) {
	m := newTestModel(t, "x")
	press(m, "f2")
	cfg, err := config.Load(m.opts.ConfigDir)
	if err != nil || cfg.Theme != "catppuccin-mocha" {
		t.Fatalf("config theme = %q, %v", cfg.Theme, err)
	}
	for range len(m.themes.names()) - 1 {
		press(m, "f2")
	}
	if cfg, _ := config.Load(m.opts.ConfigDir); cfg.Theme != "" {
		t.Fatalf("back to auto should clear theme, got %q", cfg.Theme)
	}
}

func TestCustomThemeExtendsBuiltin(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "themes"), 0o700)
	os.WriteFile(filepath.Join(dir, "themes", "mine.json"), []byte(`{"extends":"nord","accent":"#ff0000"}`), 0o600)
	os.WriteFile(filepath.Join(dir, "themes", "bad.json"), []byte(`{`), 0o600)
	set, problems := loadThemes(dir)
	th, ok := set.find("mine")
	if !ok || th.Accent != "#ff0000" || th.Bar != "#2e3440" {
		t.Fatalf("theme = %+v", th)
	}
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "bad.json") {
		t.Fatalf("problems = %v", problems)
	}
}

func TestHotkeyBarClicksAndNarrowWidths(t *testing.T) {
	m := newTestModel(t, "one")
	m.View()
	var newHint *hit
	for i, h := range m.hits {
		if h.kind == hitAction && action(h.idx) == actNew {
			newHint = &m.hits[i]
		}
	}
	if newHint == nil || newHint.y != m.height-2 {
		t.Fatalf("no ^T hint on the hotkey row: %+v", m.hits)
	}
	clickAt(m, newHint.x0, newHint.y)
	if len(m.tabs) != 2 {
		t.Fatalf("clicking ^T hint: tabs = %d", len(m.tabs))
	}

	// Copy and cut only appear with a selection.
	if row := m.viewHints(0); strings.Contains(row, "copy") {
		t.Fatal("copy shown without selection")
	}
	press(m, "abc")
	m.ed().SelectAll()
	if row := m.viewHints(0); !strings.Contains(row, "copy") || !strings.Contains(row, "cut") {
		t.Fatalf("selection hints missing: %q", row)
	}

	// Narrow terminals drop hints but always keep help.
	for _, w := range []int{20, 30, 40, 60, 80, 120} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 10})
		row := m.viewHints(0)
		if lipgloss.Width(row) != w || !strings.Contains(row, "help") {
			t.Errorf("width %d: %q", w, row)
		}
	}
}

func TestMarginInsetsAppAndShiftsInput(t *testing.T) {
	m := newTestModel(t, "one")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	v := m.View()
	lines := strings.Split(v.Content, "\n")
	if len(lines) != 24 || m.my != 0 || m.height != 24 {
		t.Fatalf("expected no top or bottom margin: %d lines, my %d", len(lines), m.my)
	}
	if !strings.HasPrefix(lines[0], "  ") || !strings.Contains(lines[0], "one") {
		t.Fatalf("expected the tab bar on the first row, after the left margin: %q", lines[0])
	}
	if v.Cursor == nil || v.Cursor.X < m.mx || v.Cursor.Y < m.my {
		t.Fatalf("cursor not shifted into the margin: %+v", v.Cursor)
	}
	// A click on the terminal's top-left corner is in the margin: no effect.
	m.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if len(m.tabs) != 1 || m.modal != modalNone {
		t.Fatal("click in margin did something")
	}
	// Small terminals drop the margin.
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 8})
	if m.mx != 0 || m.my != 0 || m.width != 30 {
		t.Fatalf("margin on small terminal: %d %d %d", m.mx, m.my, m.width)
	}
}
