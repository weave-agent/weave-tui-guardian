# TUI Guardian Extension

## Overview
Create `tui-guardian`, replacing `tui-sandbox` as the UI surface for safety controls. The extension will show guardian and sandbox status, handle ID-based guardian approvals, handle sandbox expansion requests, expose a `/guardian` panel, and bind Ctrl+S to open the Guardian panel instead of cycling sandbox modes.

## Context (from discovery)
- Files/components involved:
  - new repo directory: `/Users/andrey/.weave/extensions/tui-guardian`
  - new module: `github.com/weave-agent/weave-tui-guardian`
  - existing UI patterns from `/Users/andrey/.weave/extensions/tui-sandbox`
  - TUI extension APIs from `/Users/andrey/.weave/extensions/tui`
- Related patterns found:
  - `tui-sandbox` uses `sdk.RegisterUIExtension` for status, keybinding, and approval dialog.
  - TUI-specific panels can use `tui.RegisterTUIExtension` and `TUIExtAPI`.
  - SDK UI extensions can register slash commands and listen on bus via `RegisterWithBus`.
- Dependencies identified:
  - Root SDK must provide guardian and sandbox event payloads.
  - `guardian` extension must publish decisions, approvals, profile changes, grants, and snapshots.
  - `sandbox` extension must publish expansion requests and status.

## Development Approach
- **Testing approach**: Regular (code first, then tests)
- Complete each task fully before moving to the next.
- Make small, focused changes.
- **CRITICAL: every task MUST include new/updated tests** for code changes in that task.
- **CRITICAL: all tests must pass before starting next task**.
- **CRITICAL: update this plan file when scope changes during implementation**.
- Run tests after each change.
- Backward compatibility with `tui-sandbox` events is not required.

## Testing Strategy
- Unit tests for UI extension registration, status updates, command handlers, approval dialogs, expansion dialogs, and panel state.
- TUI panel drawing tests should validate stable output/state without relying on fragile terminal snapshots.

## Progress Tracking
- Mark completed items with `[x]` immediately when done.
- Add newly discovered tasks with ➕ prefix.
- Document issues/blockers with ⚠️ prefix.
- Update plan if implementation deviates from original scope.
- Keep plan in sync with actual work done.

## What Goes Where
- **Implementation Steps** (`[ ]` checkboxes): tasks achievable within this repo.
- **Post-Completion**: manual or external checks only.
- **Checkbox placement**: Checkboxes belong only in Task sections.

## Implementation Steps

### Task 1: Scaffold tui-guardian extension module
- [x] create `go.mod` for `github.com/weave-agent/weave-tui-guardian`
- [x] register SDK UI extension `tui-guardian`
- [x] add initial status pill showing guardian profile and sandbox status
- [x] write tests for extension registration and initial status behavior
- [x] run `go test ./...` - must pass before task 2

### Task 2: Implement guardian approval dialog
- [x] listen for typed `guardian.approval.request` events
- [x] render approval prompt with action, command/tool, reason, rule, risk, and evidence summary
- [x] publish typed resolution events for allow once, allow similar for session, add rule to profile, and deny
- [x] write tests for approval, session grant, profile grant, denial, invalid payload, and dialog error behavior
- [x] run `go test ./...` - must pass before task 3

### Task 3: Implement sandbox expansion dialog
- [x] listen for typed `sandbox.expansion.request` events
- [x] render expansion prompt with command, expansion kind, target, reason, and available scopes
- [x] publish typed expansion resolution events for allow once, allow session, add sandbox rule to profile, run unsandboxed once, and deny
- [x] write tests for all expansion choices, invalid payloads, and dialog errors
- [x] run `go test ./...` - must pass before task 4

### Task 4: Implement slash commands and keybinding
- [x] register `/guardian` command to open the Guardian panel or show summary
- [x] register `/guardian profile <name>` command to request profile changes
- [x] register `/guardian grants` and `/guardian clear-grants` commands
- [x] register Ctrl+S to open Guardian panel instead of cycling sandbox modes
- [x] write tests for command registration, command behavior, and keybinding registration
- [x] run `go test ./...` - must pass before task 5

### Task 5: Implement TUI Guardian panel
- [x] implement TUI-specific extension registration if panel APIs are required
- [x] show current profile, sandbox status, recent decisions, and session grants
- [x] support profile selection for `ask`, `auto`, `yolo`, and custom profiles
- [x] request snapshots and refresh panel state from guardian snapshot events
- [x] write tests for panel state updates, profile selection messages, and grant clearing
- [x] run `go test ./...` - must pass before task 6

### Task 6: Implement durable status updates
- [x] update status on `guardian.profile.change`
- [x] update status on `sandbox.status`
- [x] show compact status such as `G:auto | SB:on`
- [x] notify on blocks, repeated denials, profile changes, and expansion decisions
- [x] write tests for status updates and notifications
- [x] run `go test ./...` - must pass before task 7

### Task 7: Verify acceptance criteria
- [ ] verify no old `sandbox.cycle` or `sandbox.mode.change` behavior remains
- [ ] verify all approvals and expansions use request IDs
- [ ] run full test suite with `go test ./...`
- [ ] run linter if configured
- [ ] update README.md with commands, keybinding, and UI behavior

## Technical Details

### UI surfaces
```text
status: G:<profile> | SB:<on/off>
dialogs: guardian approvals and sandbox expansions
panel: profile, recent decisions, session grants, policy summary
commands: /guardian, /guardian profile, /guardian grants, /guardian clear-grants
keybinding: Ctrl+S opens Guardian panel
```

### Design rule
Do not match approvals by command string. Every request and resolution must carry the same ID.

## Post-Completion

**Manual verification**:
- Open Weave TUI, press Ctrl+S, and verify Guardian panel opens.
- Trigger a guardian ask and sandbox expansion from a live command.

**External system updates**:
- Create upstream `github.com/weave-agent/weave-tui-guardian` repository before first-run bootstrap can clone it.
