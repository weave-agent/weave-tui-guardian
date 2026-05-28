# TUI Guardian Gradual Profile Rule Dialog

## Overview
- Change the `Add rule to profile` approval option so it opens a second dialog for selecting rule breadth.
- Publish the selected breadth in the Guardian approval resolution while leaving persistence and policy semantics to the Guardian extension.
- Make rule choices gradual and understandable: exact file, directory, project, exact command, command prefix, command family, host, or explicitly broad action type.

## Context (from discovery)
- Files/components involved:
  - `tui_guardian.go` defines approval option labels and currently maps `Add rule to profile` directly to `sdk.GuardianGrantScopeProfile`.
  - `handleGuardianApprovalRequest` validates approvals, calls `guardianApprovalOptions`, shows `ui.Select`, and publishes `sdk.GuardianApprovalResolution`.
  - `guardianApprovalOptions`, `allowedGuardianScopes`, and `approvalOptionLabel` construct the current one-step dialog.
  - `formatGuardianApprovalTitle` already shows action, target, reason, rule, risk, and evidence.
  - `tui_guardian_test.go` has tests for approval options, allowed scopes, profile grant publishing, deny publishing, and invalid payloads.
- Related patterns found:
  - Dialogs are serialized with `dialogMu` and use `sdk.WithKeepContent()`.
  - Sandbox expansion dialogs have a similar option flow but should remain separate unless a shared helper is clearly beneficial.
  - The TUI extension does not write settings directly and should continue publishing events only.
- Dependencies identified:
  - Requires root `weave` SDK addition of `GuardianResolution.RuleScope` and rule-scope constants.
  - Requires `weave-guardian` to interpret `RuleScope` and save constrained profile rules.

## Development Approach
- **Testing approach**: Regular (code first, then tests in the same task)
- Complete each task fully before moving to the next.
- Make small, focused changes.
- **CRITICAL: every task MUST include new/updated tests** for code changes in that task.
- **CRITICAL: all tests must pass before starting next task**.
- **CRITICAL: update this plan file when scope changes during implementation**.
- Run tests after each change.
- Maintain backward compatibility for approvals when profile scope is not allowed.

## Testing Strategy
- **Unit tests**: required for every task.
- Add tests in `tui_guardian_test.go` using existing mock UI/bus helpers.
- No e2e tests are currently required for this extension.
- Run `go test ./...` after each task in this repo.

## Progress Tracking
- Mark completed items with `[x]` immediately when done.
- Add newly discovered tasks with ➕ prefix.
- Document issues/blockers with ⚠️ prefix.
- Update plan if implementation deviates from original scope.
- Keep plan in sync with actual work done.

## What Goes Where
- **Implementation Steps** (`[ ]` checkboxes): tasks achievable within this codebase - code changes, tests, documentation updates.
- **Post-Completion** (no checkboxes): items requiring external action - manual testing, changes in consuming projects, deployment configs, third-party verifications.
- **Checkbox placement**: Checkboxes belong only in Task sections.

## Implementation Steps

### Task 1: Add rule-scope option derivation
- [x] add helper types/functions in `tui_guardian.go` to derive available profile rule-scope options from `sdk.GuardianApproval.Request`
- [x] derive file options for exact file, containing directory, project, and broad action type where enough path/cwd data exists
- [x] derive command options for exact command, command prefix, command family in working dir, and broad action type where enough command/cwd data exists
- [x] derive network options for host and broad action type where host data exists
- [x] provide a safe fallback that only offers broad action type when no narrower scope can be derived
- [x] write tests for file, command, network, and fallback option lists
- [x] run `go test ./...` - must pass before next task

### Task 2: Add second dialog for profile rule breadth
- [x] update `handleGuardianApprovalRequest` so selecting `Add rule to profile` opens a second `ui.Select` dialog before publishing resolution
- [x] keep the existing one-step behavior for `Allow once`, `Allow similar for session`, and `Deny`
- [x] format the rule-scope dialog title with profile, action, target, and selected rule intent
- [x] publish `sdk.GuardianResolution{Action: allow, Scope: profile, RuleScope: selectedScope}` when the user selects a rule breadth
- [x] publish a deny resolution if the second dialog returns an error or an invalid index
- [x] write tests that profile selection opens the second dialog and publishes selected `RuleScope`
- [x] write tests that non-profile options do not open the second dialog
- [x] write tests that second-dialog cancellation denies safely
- [x] run `go test ./...` - must pass before next task

### Task 3: Preserve allowed-scope behavior and invalid payload handling
- [x] ensure profile rule-scope dialog is unreachable when `GuardianGrantScopeProfile` is not allowed
- [x] ensure unknown allowed scopes still collapse to Deny as current tests expect
- [x] ensure invalid approval payloads still publish denial without showing dialogs
- [x] update existing tests for `TestTUIGuardianPublishesProfileGrantGuardianApprovalResolution` to expect rule scope
- [x] write tests for profile-not-allowed approval options with no second dialog
- [x] run `go test ./...` - must pass before next task

### Task 4: Verify acceptance criteria
- [ ] verify approval dialog still shows `Allow once`, `Allow similar for session`, `Add rule to profile`, and `Deny` when all scopes are allowed
- [ ] verify `Add rule to profile` requires explicit breadth selection before publishing allow/profile
- [ ] verify selected labels are clear and do not imply broader access than the selected rule scope
- [ ] run full test suite with `go test ./...`
- [ ] run linter with `golangci-lint run` or the repo Makefile if present

### Task 5: Update documentation
- [ ] update `README.md` if Guardian approval options are documented
- [ ] update `CLAUDE.md` if TUI Guardian dialog behavior should be known by agents

## Technical Details
- The TUI should not persist settings and should not build profile rules.
- The only TUI-to-Guardian contract change should be `GuardianResolution.RuleScope` on profile-scope allow resolutions.
- Keep option labels specific:
  - `This exact file`
  - `Files in this directory`
  - `Files under this project`
  - `This exact command`
  - `Commands with this prefix`
  - `This command family in this directory`
  - `This network host`
  - `Any action of this type`
- Prefer duplicating small file/command/network option builders over introducing a broad abstraction unless repeated logic becomes difficult to maintain.

## Post-Completion

**Manual verification**:
- Trigger a file-write approval and verify the second dialog offers exact file, directory, project, and broad choices.
- Trigger a command approval and verify command-specific choices are shown.
- Trigger a network approval and verify host-specific choices are shown.

**External system updates**:
- Requires root `weave` SDK changes before implementation.
- Requires `weave-guardian` persistence changes for selected scopes to take effect after restart.
