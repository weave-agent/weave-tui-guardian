# tui-guardian Notes

- The extension registers both `sdk.RegisterUIExtension("tui-guardian", ...)` and `tui.RegisterTUIExtension("tui-guardian", ...)`.
- `Register` owns status and keybinding setup; `RegisterWithBus` owns command and event wiring; `RegisterTUI` stores panel APIs.
- Guardian approvals must use typed `guardian.approval.request` / `guardian.approval.resolution` payloads and preserve approval, decision, and request IDs.
- Sandbox expansions must use typed `sandbox.expansion.request` / `sandbox.expansion.resolution` payloads and carry request IDs in `metadata.request_id`.
- `Ctrl+S` opens the Guardian tray panel and must not revive `sandbox.cycle` or `sandbox.mode.change`.
- Run `go test ./...` after changes.
