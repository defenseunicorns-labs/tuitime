package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"tuitime/internal/clicktime"
)

func fillTestModel(api *clicktime.Client) Model {
	week := time.Date(2026, time.July, 27, 0, 0, 0, 0, time.UTC)
	m := NewAt(api, func() time.Time { return week })
	m.screen = screenDashboard
	m.entries = []clicktime.TimeEntry{
		{ID: "entry-1", Date: "2026-07-27", JobID: "project", TaskID: "work", Hours: 2, Comment: "Keep this note"},
	}
	m.timeOffEntries = []clicktime.TimeOffEntry{
		{ID: "leave-1", Date: "2026-07-28", TimeOffTypeID: "vacation", Hours: 2, Notes: "Keep this too"},
	}
	return m
}

func pressKeys(m Model, keys ...tea.KeyMsg) Model {
	for _, key := range keys {
		next, _ := m.Update(key)
		m = next.(Model)
	}
	return m
}

func runeKey(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestDashboardRangeSelection(t *testing.T) {
	t.Parallel()
	m := fillTestModel(nil)
	m = pressKeys(m, tea.KeyMsg{Type: tea.KeyShiftRight}, runeKey('L'), runeKey('J'))
	selection, active := m.selectionRange()
	if !active || selection != (cellRange{cellPosition{0, 0}, cellPosition{1, 2}}) || m.refreshing {
		t.Fatalf("selection = %#v, active = %v, refreshing = %v", selection, active, m.refreshing)
	}
	if view := m.View(); !strings.Contains(view, "6 cells selected") {
		t.Fatalf("missing range detail:\n%s", view)
	}
	m = pressKeys(m, tea.KeyMsg{Type: tea.KeyShiftLeft}, runeKey('K'))
	if selection, active = m.selectionRange(); !active || selection.count() != 2 {
		t.Fatalf("shrunk selection = %#v, active = %v", selection, active)
	}
	m = pressKeys(m, runeKey('l'))
	if m.selectionAnchor != nil || m.dayCursor != 2 || m.cursor != 0 {
		t.Fatalf("unmodified movement left anchor %v at row %d, day %d", m.selectionAnchor, m.cursor, m.dayCursor)
	}
	m = pressKeys(m, runeKey('h'), runeKey('h'), tea.KeyMsg{Type: tea.KeyShiftDown})
	m = pressKeys(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.selectionAnchor != nil || m.dayCursor != 0 || m.cursor != 1 {
		t.Fatalf("unmodified movement at edge left anchor %v at row %d, day %d", m.selectionAnchor, m.cursor, m.dayCursor)
	}
	m = pressKeys(m, tea.KeyMsg{Type: tea.KeyShiftUp}, runeKey(']'))
	if m.selectionAnchor != nil || !m.refreshing || !sameDay(m.pendingWeek, m.weekStart.AddDate(0, 0, 7)) {
		t.Fatalf("week navigation left anchor %v, pending week %v", m.selectionAnchor, m.pendingWeek)
	}
}

func TestBatchFillCreatesAndUpdatesSelectedCells(t *testing.T) {
	t.Parallel()
	type write struct {
		method, path string
		body         struct {
			Date, JobID, TaskID, Comment, TimeOffTypeID, Notes string
			Hours                                              float64
		}
	}
	writes := make(chan write, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"data":[]}`))
			return
		}
		recorded := write{method: r.Method, path: r.URL.Path}
		if err := json.NewDecoder(r.Body).Decode(&recorded.body); err != nil {
			t.Error(err)
		}
		writes <- recorded
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	defer server.Close()

	m := fillTestModel(clicktime.NewWithBaseURL("secret", server.URL, server.Client()))
	m = pressKeys(m, tea.KeyMsg{Type: tea.KeyShiftRight}, tea.KeyMsg{Type: tea.KeyShiftDown}, tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenBatchFill || !m.hoursInput.Focused() {
		t.Fatalf("batch form screen = %v, input focused = %v", m.screen, m.hoursInput.Focused())
	}
	m = pressKeys(m, runeKey('2'), runeKey('5'), tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenBatchFill || m.lastError == nil {
		t.Fatalf("invalid hours reached screen %v with error %v", m.screen, m.lastError)
	}
	m = pressKeys(m, tea.KeyMsg{Type: tea.KeyBackspace}, tea.KeyMsg{Type: tea.KeyBackspace}, runeKey('7'), runeKey('.'), runeKey('5'), tea.KeyMsg{Type: tea.KeyEnter})
	if view := m.View(); m.screen != screenBatchFillReview || !strings.Contains(view, "7.5 per cell") || !strings.Contains(view, "4 (2 new, 2 updated)") {
		t.Fatalf("unexpected batch review (screen %v):\n%s", m.screen, view)
	}
	if len(writes) != 0 {
		t.Fatal("batch wrote entries before confirmation")
	}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, refresh := m.Update(nonSpinnerMessage(t, cmd))
	m = updated.(Model)
	updated, _ = m.Update(nonSpinnerMessage(t, refresh))
	m = updated.(Model)
	if m.screen != screenDashboard || m.refreshing || m.selectionAnchor != nil || m.status != "Filled 4 cells." || m.lastError != nil {
		t.Fatalf("after fill: screen %v, refreshing %v, anchor %v, status %q, error %v", m.screen, m.refreshing, m.selectionAnchor, m.status, m.lastError)
	}
	if len(writes) != 4 {
		t.Fatalf("wrote %d entries, want 4", len(writes))
	}
	for _, want := range []struct{ method, path, date, note string }{
		{http.MethodPatch, "/Me/TimeEntries/entry-1", "2026-07-27", "Keep this note"},
		{http.MethodPost, "/Me/TimeEntries", "2026-07-28", ""},
		{http.MethodPost, "/Me/TimeOff", "2026-07-27", ""},
		{http.MethodPatch, "/Me/TimeOff/leave-1", "", "Keep this too"},
	} {
		got := <-writes
		if got.method != want.method || got.path != want.path || got.body.Date != want.date || got.body.Hours != 7.5 || got.body.Comment+got.body.Notes != want.note {
			t.Fatalf("write = %+v, want %+v at 7.5 hours", got, want)
		}
		if strings.Contains(want.path, "TimeEntries") && (got.body.JobID != "project" || got.body.TaskID != "work") {
			t.Fatalf("project write lost row IDs: %+v", got)
		}
		if strings.Contains(want.path, "TimeOff") && got.body.TimeOffTypeID != "vacation" {
			t.Fatalf("time off write lost leave type: %+v", got)
		}
	}
}

func TestBatchFillPreflightsEveryCell(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		mutate func(*Model)
	}{
		{"multiple entries", func(m *Model) { m.entries = append(m.entries, m.entries[0]) }},
		{"without a ClickTime ID", func(m *Model) { m.entries[0].ID = "" }},
		{"locked", func(m *Model) {
			m.timeOffEntries = nil
			m.alternativeTimeOffEntries = []clicktime.AlternativeTimeOffEntry{{Date: "2026-07-27", Hours: 8}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := fillTestModel(nil)
			tc.mutate(&m)
			m = pressKeys(m, tea.KeyMsg{Type: tea.KeyShiftRight}, tea.KeyMsg{Type: tea.KeyShiftDown})
			updated, cmd := m.Update(runeKey('8'))
			m = updated.(Model)
			if m.screen != screenDashboard || cmd != nil || m.lastError == nil || !strings.Contains(m.lastError.Error(), tc.name) {
				t.Fatalf("preflight: screen %v, command present %v, error %v", m.screen, cmd != nil, m.lastError)
			}
		})
	}
}

func TestBatchFillStopsAndRefreshesAfterPartialFailure(t *testing.T) {
	t.Parallel()
	writes := make(chan string, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			writes <- r.Method
			http.Error(w, "day is closed", http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodPatch {
			writes <- r.Method
			_, _ = w.Write([]byte(`{"data":{}}`))
			return
		}
		if r.URL.Path == "/Me/TimeEntries" {
			_, _ = w.Write([]byte(`{"data":[{"ID":"entry-1","Date":"2026-07-27","Hours":8,"JobID":"project","TaskID":"work"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	m := fillTestModel(clicktime.NewWithBaseURL("secret", server.URL, server.Client()))
	m = pressKeys(m, runeKey('L'), runeKey('L'), runeKey('8'))
	if m.screen != screenBatchFillReview || m.fillHours != 8 {
		t.Fatalf("digit shortcut: screen %v, hours %v", m.screen, m.fillHours)
	}
	updated, save := m.Update(runeKey('y'))
	updated, refresh := updated.Update(nonSpinnerMessage(t, save))
	updated, _ = updated.Update(nonSpinnerMessage(t, refresh))
	m = updated.(Model)
	if len(writes) != 2 || <-writes != http.MethodPatch || <-writes != http.MethodPost {
		t.Fatal("batch did not stop on first failed write")
	}
	if m.screen != screenDashboard || m.refreshing || len(m.entries) != 1 || m.entries[0].Hours != 8 {
		t.Fatalf("partial fill did not refresh the week: screen %v, entries %+v", m.screen, m.entries)
	}
	if m.lastError == nil || !strings.Contains(m.lastError.Error(), "filled 1 of 3 cells") || !strings.Contains(m.lastError.Error(), "2026-07-28") {
		t.Fatalf("partial fill error = %v", m.lastError)
	}
}
