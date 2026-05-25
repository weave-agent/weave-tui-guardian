# Redesign Guardian Panel for Transparency and Interactivity

Status: Completed on 2026-05-25.

## Overview
Redesign the `tui-guardian` extension panel to address opaque interaction, add global profile cycling, and replace the tray-only panel with a focused modal overlay.

Key changes:
- Panel becomes an `AsOverlay` + `Blocking` modal (no tray tab)
- Flat list with visual cursor navigation (`↑`/`↓`, `Enter`, `q`/`Esc`)
- Context-aware footer hints showing available actions
- Global `Shift+Tab` cycles Guardian profiles without opening the panel
- `r` refresh and `c` clear grants work as global shortcuts inside the panel
- Visual style matches existing weave-tui panels (no custom styling)

## Context (from discovery)
- Files/components involved:
  - `tui_guardian.go` — main extension logic, panel drawer, event handlers
  - `tui_guardian_test.go` — unit tests with mock UI, mock TUI API, mock bus
- Related patterns found:
  - `guardianPanelDrawer` implements `tui.PanelDrawer` with `Draw`, `Update`, `Handles`
  - Current panel uses `TrayOnly` placement with static text lines
  - `OnTerminalInput` in `RegisterTUI` handles raw keys (currently `ctrl+s`)
  - `dialogMu` prevents concurrent dialogs
  - Tests use `mockTUIAPI`, `mockUI`, `mockBus` from the test file
- Dependencies identified:
  - `weave-tui` panel APIs (`PanelConfig`, `PanelDrawer`, `TUIExtAPI`)
  - Bubble Tea v2 (`tea.KeyPressMsg`)
  - Ultraviolet for rendering (`uv.Screen`, `uv.Rectangle`)

## Development Approach
- **Testing approach**: Regular (code first, then tests)
- Complete each task fully before moving to the next
- Make small, focused changes
- **CRITICAL: every task MUST include new/updated tests** for code changes in that task
- **CRITICAL: all tests must pass before starting next task**
- **CRITICAL: update this plan file when scope changes during implementation**
- Run tests after each change
- Maintain backward compatibility with existing events and commands

## Testing Strategy
- Unit tests for panel drawer state (cursor, navigation, scrolling)
- Unit tests for `Shift+Tab` profile cycling via `OnTerminalInput`
- Unit tests for panel placement change (`TrayOnly` → `AsOverlay`)
- Unit tests for keyboard handling in panel (`Update`/`Handles`)
- Update existing tests if behavior changes (e.g., panel visibility checks)

## Progress Tracking
- Mark completed items with `[x]` immediately when done
- Add newly discovered tasks with ➕ prefix
- Document issues/blockers with ⚠️ prefix
- Update plan if implementation deviates from original scope
- Keep plan in sync with actual work done

## What Goes Where
- **Implementation Steps** (`[ ]` checkboxes): tasks achievable within this repo
- **Post-Completion**: manual or external checks only
- **Checkbox placement**: Checkboxes belong only in Task sections

## Implementation Steps

### Task 1: Add panel drawer state and flat list model
- [x] Add `panelItem` struct and `panelCursor` fields to `guardianPanelDrawer`
- [x] Add `buildItems()` method that flattens profiles, grants, decisions into selectable items
- [x] Build selectable panel items directly in drawer state
- [x] Add cursor bounds checking and wrap-around logic
- [x] Write tests for `buildItems()` with various guardian states (profiles, grants, decisions, empty)
- [x] Write tests for cursor navigation (move up, move down, wrap around)
- [x] Run tests — must pass before next task

### Task 2: Implement arrow key navigation and footer hints
- [x] Handle `tea.KeyPressMsg` in `guardianPanelDrawer.Update` for `↑`, `↓`, `enter`, `q`, `esc`, `r`, `c`
- [x] Update `Handles` to return true for navigation keys, action keys, and close keys
- [x] Add `footerHint()` method that returns context-aware hint based on cursor item type
- [x] Ensure `Enter` on a profile publishes `GuardianProfileChangeTopic` and closes panel
- [x] Ensure `r` publishes snapshot request without closing panel
- [x] Ensure `c` publishes clear-grants request without closing panel
- [x] Write tests for `Update` with each key (navigation, selection, refresh, clear, close)
- [x] Write tests for `Handles` returning correct values per key
- [x] Write tests for `footerHint()` output per item type
- [x] Run tests — must pass before next task

### Task 3: Change panel to modal overlay and add close support
- [x] Change `PanelConfig.Placement` from `TrayOnly` to `AsOverlay`
- [x] Add `Blocking: true` to `PanelConfig`
- [x] Add `HidePanel(guardianPanelID)` call on `q`/`Esc` in panel drawer
- [x] Verify `openGuardianPanel` still works via `Ctrl+S` and `/guardian` command
- [x] Remove or update tray-related logic (e.g., `refreshPanel` tray visibility check if needed)
- [x] Write tests verifying panel is registered with `AsOverlay` and `Blocking: true`
- [x] Write tests verifying `HidePanel` is called on `q`/`Esc`
- [x] Update existing tests if `TrayOnly` assertions exist
- [x] Run tests — must pass before next task

### Task 4: Add Shift+Tab global profile cycling
- [x] Detect `shift+tab` key in `RegisterTUI` `OnTerminalInput` handler
- [x] Implement `cycleProfile()` on `TUIGuardian` that advances to next known profile
- [x] Publish `GuardianProfileChangeTopic` with previous and next profile
- [x] Show notification confirming profile change
- [x] Ensure `Shift+Tab` works only when panel is NOT open (or handle overlap gracefully)
- [x] Write tests for `cycleProfile()` with known profiles, wrapping, and custom profiles
- [x] Write tests for `OnTerminalInput` with `shift+tab` key event
- [x] Write tests confirming notification is shown on profile cycle
- [x] Run tests — must pass before next task

### Task 5: Update panel rendering with cursor and hints
- [x] Update `guardianPanelDrawer.Draw` to render cursor indicator (`>`) on current item
- [x] Use existing weave-tui panel styling (match tray/auth selector patterns)
- [x] Render footer hint line at bottom of panel
- [x] Handle scrolling when items exceed panel height (keep cursor centered)
- [x] Ensure section headers ("Profiles:", "Session grants:", "Recent decisions:") are non-selectable and visually distinct
- [x] Write tests for `Draw` output verifying cursor position, section headers, and footer
- [x] Write tests for scroll offset calculation
- [x] Run tests — must pass before next task

### Task 6: Verify acceptance criteria and final checks
- [x] Verify all requirements from Overview are implemented
- [x] Verify `Ctrl+S` still opens panel
- [x] Verify `/guardian` command still opens panel
- [x] Verify `Shift+Tab` cycles profiles when panel is closed
- [x] Verify `q`/`Esc` closes panel
- [x] Verify `Enter` selects profile and closes panel
- [x] Run full test suite (`go test ./...`)
- [x] Run linter (`golangci-lint run`) — all issues must be fixed
- [x] Verify test coverage meets project standard

### Task 7: Update documentation
- [x] Update `README.md` with new panel behavior, keybindings, and Shift+Tab cycling
- [x] Update `CLAUDE.md` if new patterns discovered

## Technical Details

### Panel item model
```go
type panelItemKind int

const (
    itemProfile panelItemKind = iota
    itemGrant
    itemDecision
)

type panelItem struct {
    kind    panelItemKind
    label   string
    profile string // set only for profile items
}
```

### Cursor state
```go
type guardianPanelDrawer struct {
    guardian     *TUIGuardian
    items        []panelItem
    panelCursor  int // index into items
    scrollOffset int // first visible item index
}

type TUIGuardian struct {
    panelCursor int // persisted so refreshed drawers keep the selected row
}
```

### Footer hints
- On profile: `↑↓ navigate · Enter select profile · q close`
- On grant: `↑↓ navigate · q close`
- On decision: `↑↓ navigate · q close`
- Default: `↑↓ navigate · q close`

### Profile cycling order
Cycles through `knownProfilesLocked()`: `ask` → `auto` → `yolo` → sorted custom/current profiles → back to `ask`.

## Post-Completion

**Manual verification:**
- Test panel rendering in actual TUI
- Test Shift+Tab cycling with different profile sets
- Test modal blocking behavior (editor should not receive input while panel is open)

**External system updates:**
- None — this is a self-contained extension change
