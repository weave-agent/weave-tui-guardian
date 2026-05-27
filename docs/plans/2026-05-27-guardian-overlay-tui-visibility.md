# Guardian Overlay TUI Visibility

## Overview
- Display active Guardian policy overlays in the TUI Guardian status/panel without adding them to the profile list or profile cycle.
- This makes temporary runtime policy layers visible while keeping user-selected profiles clean.
- Enforcement and overlay lifecycle live in `weave-guardian`; this repo only consumes `GuardianSnapshot.Overlays` and renders UI state.
- Plan mode implementation is out of scope; any overlay such as `plan-mode` should be displayed generically.

## Context (from discovery)
- Files/components involved:
  - `tui_guardian.go` owns Guardian status text, snapshot handling, panel rendering, commands, profile cycling, grants, and decision notifications.
  - `tui_guardian_test.go` has comprehensive tests for status, snapshots, profile changes, panel rendering, and profile cycling.
- Related patterns found:
  - `RegisterWithBus` handles `GuardianRegisteredTopic`, `GuardianSnapshotTopic`, and `GuardianProfileChangeTopic`.
  - Snapshot handling currently calls `setProfile`, `setProfiles`, and `setGrants`, then updates status and refreshes the panel.
  - `setProfiles` and `knownProfilesLocked` intentionally control the profile cycle list.
  - `statusText` currently renders `Guardian:<profile> | Sandbox:<state>`.
- Dependencies identified:
  - Requires root SDK to add `GuardianSnapshot.Overlays` and overlay payload types.
  - Requires `weave-guardian` to publish overlays in snapshots after push/pop.

## Development Approach
- **Testing approach**: Regular (code first, then tests)
- Complete each task fully before moving to the next.
- Make small, focused changes.
- **CRITICAL: every task MUST include new/updated tests** for code changes in that task.
- **CRITICAL: all tests must pass before starting next task**.
- **CRITICAL: update this plan file when scope changes during implementation**.
- Run tests after each change.
- Maintain backward compatibility.

## Testing Strategy
- **Unit tests**: required for every task.
- Run focused tests after each task: `go test ./...` from this repo.
- Cover status rendering, panel rendering, profile cycle exclusion, snapshot updates, and sanitization.

## Progress Tracking
- Mark completed items with `[x]` immediately when done.
- Add newly discovered tasks with ➕ prefix.
- Document issues/blockers with ⚠️ prefix.
- Update plan if implementation deviates from original scope.
- Keep plan in sync with actual work done.

## What Goes Where
- **Implementation Steps** (`[ ]` checkboxes): code changes, tests, documentation updates.
- **Post-Completion**: cross-repo coordination and manual verification.
- **Checkbox placement**: Checkboxes belong only in Task sections.

## Implementation Steps

### Task 1: Store active overlays from Guardian snapshots
- [x] add overlay state to `TUIGuardian` without changing profile state semantics
- [x] update `GuardianRegisteredTopic` snapshot handling to store `snapshot.Overlays`
- [x] update `GuardianSnapshotTopic` handling to store `snapshot.Overlays`
- [x] sanitize overlay IDs/descriptions/sources before display
- [x] write tests that snapshot overlays update TUI state
- [x] write tests that empty snapshots clear overlay state
- [x] run `go test ./...` - must pass before next task

### Task 2: Render overlays in compact status
- [x] update `statusText` to include active overlays separately from profile and sandbox state
- [x] use a compact format such as `Guardian:auto + plan-mode | Sandbox:on` for one overlay
- [x] use a compact count or joined labels when multiple overlays are active
- [x] keep existing warning styling for `yolo` profile and sandbox off state
- [x] write tests for status with no overlays, one overlay, and multiple overlays
- [x] write tests for escaped/control-character overlay labels
- [x] run `go test ./...` - must pass before next task

### Task 3: Render overlays in the Guardian panel
- [x] add an Active overlays section to the Guardian panel drawer
- [x] show overlay ID and optional description/source when available
- [x] keep overlays visually separate from profiles and grants
- [x] ensure panel still renders cleanly when no overlays are active
- [x] write panel rendering tests for active overlays
- [x] write panel rendering tests for no-overlays state
- [x] run `go test ./...` - must pass before next task

### Task 4: Keep overlays out of profile selection and cycling
- [x] verify `setProfiles` only receives snapshot profiles and does not merge overlays
- [x] ensure `knownProfilesLocked` and `cycleProfile` never include overlay IDs
- [x] ensure `/guardian profile <name>` does not accept overlay IDs unless also present as real profiles
- [x] write tests that overlay IDs do not appear in profile cycle list
- [x] write tests that profile command rejects overlay-only IDs
- [x] run `go test ./...` - must pass before next task

### Task 5: Update summary/commands for overlay visibility
- [ ] update `/guardian` summary text to mention active overlay count or names
- [ ] ensure `/guardian grants` behavior remains unchanged
- [ ] consider whether the panel open action should request a fresh snapshot for overlays; keep current snapshot request behavior if sufficient
- [ ] write tests for summary text with and without overlays
- [ ] run `go test ./...` - must pass before next task

### Task 6: Verify acceptance criteria
- [ ] verify active overlays are visible in status and panel
- [ ] verify overlays do not appear in profile list or profile cycle
- [ ] verify profile changes do not clear overlays unless snapshot says they are gone
- [ ] verify malformed snapshot payloads are ignored as before
- [ ] run `go test ./...`
- [ ] run repository linter if configured

## Technical Details
- UI state should store overlays as SDK payloads or a small display model derived from them.
- Overlay display should prefer ID, then description/source if ID is missing; however Guardian should normally reject missing IDs.
- Status should remain short to avoid crowding the editor/footer.
- Panel can show richer details:
  - ID
  - source
  - description
  - `OverrideHardBlocks` indicator if true
- Overlay visibility is informational only; push/pop commands are not part of this plan.

## Post-Completion

**Cross-repo order**
- Requires root SDK overlay API plan to complete first.
- Requires `weave-guardian` runtime overlay plan to publish snapshots with overlays.

**Manual verification**
- Run Weave with a temporary extension that pushes an overlay.
- Confirm status shows the overlay while the selected Guardian profile remains unchanged.
- Confirm Shift+Tab cycles profiles without selecting overlay IDs.
