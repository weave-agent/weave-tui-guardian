# tui-guardian Notes

- The extension registers both `sdk.RegisterUIExtension("tui-guardian", ...)` and `tui.RegisterTUIExtension("tui-guardian", ...)`.
- `Register` owns status and keybinding setup; `RegisterWithBus` owns command and event wiring; `RegisterTUI` stores panel APIs.
- Guardian approvals must use typed `guardian.approval.request` / `guardian.approval.resolution` payloads and preserve approval, decision, and request IDs.
- Sandbox expansions must use typed `sandbox.expansion.request` / `sandbox.expansion.resolution` payloads and carry request IDs in `metadata.request_id`.
- `Ctrl+S` opens the Guardian modal overlay panel and must not revive `sandbox.cycle` or `sandbox.mode.change`.
- `Shift+Tab` is handled globally in `RegisterTUI` to cycle Guardian profiles only while the Guardian panel is closed.
- Detect `Shift+Tab` through `isShiftTabEvent()`; terminals may report it as `String == "shift+tab"` or as tab with `tea.ModShift`.
- The Guardian panel drawer owns cursor navigation and handles `up`, `down`, `enter`, `q`, `esc`, `r`, and `c` keypresses.
- Any user-controlled Guardian, grant, decision, sandbox, metadata, command, or profile text rendered in the TUI must pass through `safeDisplay()` or helpers that call it.
- `TUIGuardian` stores `panelCursor`; new panel drawers rehydrate it so refreshes preserve the selected row.
- `knownProfilesLocked()` is the canonical source for profile ordering: built-ins stay `ask`, `auto`, `yolo`, and custom/current profiles are sanitized, de-duplicated, and sorted after the defaults.
- `GuardianSnapshot.Overlays` are cached with `setOverlays()` and rendered separately from profiles in status text, `/guardian` summaries, and the Guardian panel.
- Overlay display text must be sanitized with `safeDisplay()`; compact labels prefer ID, then description, then source.
- Overlay IDs must never be merged into `knownProfilesLocked()` or profile cycling unless they also arrive as real Guardian profiles.
- Panel overlay rows are informational only; Enter should continue to act only on profile rows.
- Run `go test ./...` after changes.
- Run `golangci-lint run` before completing panel or workflow changes when available.
