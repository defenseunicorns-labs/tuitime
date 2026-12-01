package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"tuitime/internal/clicktime"
)

type cellPosition struct{ row, day int }

type cellRange struct{ first, last cellPosition }

func (s cellRange) contains(row, day int) bool {
	return s.first.row <= row && row <= s.last.row && s.first.day <= day && day <= s.last.day
}

func (s cellRange) count() int {
	return (s.last.row - s.first.row + 1) * (s.last.day - s.first.day + 1)
}

func (m Model) selectionRange() (cellRange, bool) {
	cursor := cellPosition{m.cursor, m.dayCursor}
	if m.selectionAnchor == nil || *m.selectionAnchor == cursor {
		return cellRange{}, false
	}
	anchor := *m.selectionAnchor
	return cellRange{
		first: cellPosition{min(anchor.row, cursor.row), min(anchor.day, cursor.day)},
		last:  cellPosition{max(anchor.row, cursor.row), max(anchor.day, cursor.day)},
	}, true
}

func (m *Model) moveDashboard(key string, rowCount int) bool {
	direction := strings.ToLower(strings.TrimPrefix(key, "shift+"))
	var rowDelta, dayDelta int
	switch direction {
	case "up", "k":
		rowDelta = -1
	case "down", "j":
		rowDelta = 1
	case "left", "h":
		dayDelta = -1
	case "right", "l":
		dayDelta = 1
	default:
		return false
	}

	extend := key != direction
	if extend && (m.refreshing || rowCount == 0) {
		return true
	}
	m.clearQuicktimeFailure()
	if m.selectionAnchor != nil {
		m.lastError = nil
	}
	before := cellPosition{m.cursor, m.dayCursor}
	m.cursor = min(max(m.cursor+rowDelta, 0), max(0, rowCount-1))
	m.dayCursor = min(max(m.dayCursor+dayDelta, 0), 6)
	if m.dayCursor != before.day {
		m.pendingDayCursor = nil
	}
	if !extend {
		m.selectionAnchor = nil
	} else if m.selectionAnchor == nil && before != (cellPosition{m.cursor, m.dayCursor}) {
		m.selectionAnchor = &before
	}
	return true
}

func (m Model) beginBatchFill(rows []timesheetRow, hours string) (tea.Model, tea.Cmd) {
	selection, _ := m.selectionRange()
	m.clearQuicktimeFailure()
	m.status = ""
	entries, err := m.batchDrafts(rows, selection)
	m.lastError = err
	if err != nil {
		return m, nil
	}

	m.pendingFill = entries
	m.hoursInput.SetValue(hours)
	m.screen = screenBatchFill
	if hours != "" {
		return m.prepareBatchFillReview()
	}
	cmd := m.hoursInput.Focus()
	return m, cmd
}

func (m Model) batchDrafts(rows []timesheetRow, selection cellRange) ([]draft, error) {
	entries := make([]draft, 0, selection.count())
	for index := selection.first.row; index <= selection.last.row; index++ {
		row := rows[index]
		if row.locked {
			return nil, fmt.Errorf("the selection includes a locked Company Holiday row")
		}
		for day := selection.first.day; day <= selection.last.day; day++ {
			date := m.weekStart.AddDate(0, 0, day).Format(time.DateOnly)
			value := draft{kind: row.kind, date: date, jobName: row.project, taskName: row.task}
			if row.kind == timeOffEntry {
				value.timeOffTypeID = row.taskID
			} else {
				value.jobID, value.taskID = row.jobID, row.taskID
			}
			cell := row.entries[day]
			if len(cell) > 1 {
				return nil, fmt.Errorf("%s on %s has multiple entries; edit that cell individually", row.task, date)
			}
			if len(cell) == 1 {
				value.entryID, value.comment = cell[0].entryID(), cell[0].comment()
				if value.entryID == "" {
					return nil, fmt.Errorf("%s on %s has an entry without a ClickTime ID", row.task, date)
				}
			}
			entries = append(entries, value)
		}
	}
	return entries, nil
}

func (m Model) updateBatchFill(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "esc":
		m.hoursInput.Blur()
		m.pendingFill = nil
		m.lastError = nil
		m.screen = screenDashboard
		return m, nil
	case "enter", "ctrl+r":
		return m.prepareBatchFillReview()
	}
	var cmd tea.Cmd
	m.hoursInput, cmd = m.hoursInput.Update(key)
	return m, cmd
}

func (m Model) prepareBatchFillReview() (tea.Model, tea.Cmd) {
	hours, err := parseHours(m.hoursInput.Value())
	m.lastError = err
	if err != nil {
		return m, nil
	}
	m.fillHours = hours
	m.hoursInput.Blur()
	m.screen = screenBatchFillReview
	return m, nil
}

func (m Model) updateBatchFillReview(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "b", "esc":
		m.screen = screenBatchFill
		cmd := m.hoursInput.Focus()
		return m, cmd
	case "y", "enter":
		m.screen = screenSaving
		m.loadingText = fmt.Sprintf("Filling %d cells", len(m.pendingFill))
		return m, m.withSpinner(saveBatchFillCmd(m.api, m.pendingFill, m.fillHours))
	}
	return m, nil
}

func (m Model) batchFillView() string {
	first, last := m.pendingFill[0], m.pendingFill[len(m.pendingFill)-1]
	dates := displayDate(first.date)
	if first.date != last.date {
		dates = displayDateRange(first.date, last.date)
	}
	selection, _ := m.selectionRange()
	rowCount := selection.last.row - selection.first.row + 1
	rows := first.jobName + " / " + first.taskName
	if rowCount > 1 {
		rows = fmt.Sprintf("%d rows", rowCount)
	}
	var updates int
	for _, entry := range m.pendingFill {
		if entry.entryID != "" {
			updates++
		}
	}

	title := "Fill selected cells"
	if m.screen == screenBatchFillReview {
		title += "?"
	}
	body := titleStyle.Render(title) + "\n\n" +
		summaryLine("Dates", dates) + "\n" +
		summaryLine("Rows", rows) + "\n" +
		summaryLine("Cells", fmt.Sprintf("%d (%d new, %d updated)", len(m.pendingFill), len(m.pendingFill)-updates, updates)) + "\n\n"
	if m.screen == screenBatchFillReview {
		body += summaryLine("Hours", strconv.FormatFloat(m.fillHours, 'f', -1, 64)+" per cell")
		body += "\n\n" + helpStyle.Render("y enter confirm  b esc back")
	} else {
		body += m.formField("Hours per cell", m.hoursInput.View(), 0)
		if m.lastError != nil {
			body += "\n" + errorStyle.Render(m.lastError.Error())
		}
		body += "\n\n" + helpStyle.Render("enter review  esc cancel")
	}
	return m.appFrame(body)
}

type batchFillDoneMsg struct {
	saved, total int
	err          error
}

func saveBatchFillCmd(api *clicktime.Client, entries []draft, hours float64) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		result := batchFillDoneMsg{total: len(entries)}
		for _, entry := range entries {
			entry.hours = hours
			if err := saveEntry(ctx, api, entry); err != nil {
				result.err = fmt.Errorf("stopped at %s / %s on %s: %w", entry.jobName, entry.taskName, entry.date, err)
				return result
			}
			result.saved++
		}
		return result
	}
}
