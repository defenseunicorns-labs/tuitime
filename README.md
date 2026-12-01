# tuitime

![](assets/preview.png)

## Features

- View projects, tasks, time off, daily hours, and totals in a Monday–Sunday table
- Keep project/task and leave rows used in the prior week visible as empty rows in the selected week, excluding holidays
- Mark today with `*`, ClickTime timesheet period ends with `+`, and both with `※`
- Show each timesheet period's current status and highlight the period containing the selected day
- Center the application within the terminal viewport
- Move between days and weeks, and jump back to today
- Create project time from recently used project/task combinations or by browsing all projects
- Create time off by choosing an available leave type
- Enter the date, hours, and notes
- Review an entry before it is sent to ClickTime
- Add 1–9 whole hours as **quicktime** on an existing time-entry row, replacing a single existing entry when present
- Fill a range of cells with the same hours in one operation
- After saving a single entry on the final weekday of a pay period, optionally jump to timesheet review when the day totals at least 8 hours or every editable row has an entry for that day, including zero hours
- Edit an existing entry and confirm the update
- Submit the ClickTime timesheet containing the selected day for approval
- Filter client, project, and task pickers

ClickTime calls projects **Jobs** in its API; tuitime uses the friendlier “Project” label in the UI.

## Requirements

- A ClickTime account with REST API v2 access
- A ClickTime authentication token
- A terminal at least 100 columns wide for the weekly table

Get your token in ClickTime under **My Preferences → Authentication Token**. The token is read only from `CLICKTIME_TOKEN` and is never displayed.

## Run

Download and extract the archive for your OS and CPU from [GitHub Releases](https://github.com/defenseunicorns-labs/tuitime/releases) (macOS or Linux, `arm64` or `amd64`). Then run:

```sh
export CLICKTIME_TOKEN='your-clicktime-api-token'
./tuitime
```

To run from source instead, install Go 1.24 or newer and run `go run ./cmd/tuitime`.

Running without `CLICKTIME_TOKEN` exits with an error before the TUI starts.

## Keys

### Weekly view

| Key | Action |
| --- | --- |
| `kj↑↓` | Select a project/task row |
| `hl←→` | Select a day |
| `Shift` + arrows or `hjkl` | Extend or shrink a rectangular cell selection; move without Shift or press `esc` to clear it |
| `[]` or `PgUp` / `PgDn` | Previous or next week |
| `n` | Add an entry in the selected day; recent projects are suggested first |
| `e` `enter` | Edit or add time in one cell, or enter hours once for a selected range |
| `1`–`9` | Add whole hours as quicktime in one cell, or review a range fill with that value |
| `d` | Review and delete all entries in the selected cell |
| `s` | Review and submit the timesheet containing the selected day |
| `t` | Current week |
| `r` | Refresh |
| `q` | Quit |

### Entry workflow

- Pressing `n` looks back four weeks from the selected date and offers recently used project/task combinations. **Browse all projects** and **Time Off** remain available in that picker.
- Pressing `e` on an empty project/task cell opens a new entry for that date and row.
- Rows carried from the prior week have no hours until you add an entry. They do not affect current-week totals or timesheet submission.
- Quicktime creates an entry without notes in an empty cell, or replaces the hours of a single existing entry while preserving its note. Cells with multiple entries must be edited normally. Press `.` for a reminder that fractional hours must be added by editing the cell.
- To fill Monday through Friday, start on Monday and press `Shift+→` four times. Press `enter`, enter the hours per day, then review and confirm. Batch fill preserves existing notes and refuses ranges containing locked holidays or cells with multiple entries. If a save fails, earlier saves remain and the week refreshes.
- In a picker, `/` starts filtering, `enter` selects, `esc` goes back one page, and `q` cancels the entry flow.
- The selected date is read-only in the entry form.
- Hours can be 0 through 24. ClickTime must allow [zero-hour entries](https://www.clicktime.com/assets/Help_WeekView.pdf) for your company to save them. A saved zero-hour entry displays as `0.00` and counts as a filled cell; an empty cell displays as `·`.
- In the form, `tab` moves between fields, `ctrl+r` opens review, and `esc` returns to the previous picker.
- On review, `y` `enter` submits; `b` `esc` goes back.
- `ctrl+c` exits from any screen.

### Timesheet submission

- Press `s` to load the ClickTime timesheet containing the selected day.
- The weekly view identifies each visible period as open, submitted, approved, rejected, or an API-provided status; the selected day's period is highlighted.
- The confirmation screen shows ClickTime's full period, status, and total hours.
- Submission is offered only when ClickTime reports `Submit` as an available action.
- Press `y` or `enter` to attest that the timesheet is accurate and submit the entire period for approval; `b` or `esc` cancels.
- When saving an entry on the period's final weekday, tuitime asks whether to review that period for submission once the day's total reaches at least 8 hours or every editable row in the weekly view has a saved entry for that day, including zero hours. This includes rows carried from the prior week; locked holiday rows do not need to be filled. Press `y` or `enter` to continue, or `n`, `b`, or `esc` to remain in the weekly view.

## Development

Install [mise](https://mise.jdx.dev/getting-started.html) and a C compiler (required by Go's race detector), then run:

```sh
mise trust
mise install
mise exec -- hk install --mise
```

The pre-commit hook runs the same formatting, vet, race-enabled tests, and workflow lint checks as CI. To run them manually, use `mise exec -- hk check --all`.

The API client is in [`internal/clicktime`](internal/clicktime), and the Bubble Tea application is in [`internal/tui`](internal/tui).

## Release

After merging to `main`, push a new `vMAJOR.MINOR.PATCH` tag from the commit you want to release:

```sh
git switch main
git pull --ff-only
git tag v0.1.0
git push origin v0.1.0
```

GitHub Actions runs the tests and publishes the binaries and a SHA-256 checksum file to GitHub Releases.
