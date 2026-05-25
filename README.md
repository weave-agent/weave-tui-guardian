# tui-guardian

`tui-guardian` is the Weave TUI safety surface for Guardian approvals and sandbox expansion requests. It replaces the old sandbox cycling UI with a Guardian-first status pill, approval dialogs, slash commands, and a modal Guardian panel.

## Status

The extension adds a compact status entry:

```text
G:<profile> | SB:<on/off/degraded>
```

Examples:

```text
G:ask | SB:off
G:auto | SB:on
```

The status updates from `guardian.profile.change`, Guardian snapshots, `sandbox.status`, and sandbox registration events.

## Commands

- `/guardian` opens the Guardian panel and shows a summary notification.
- `/guardian profile <name>` requests a Guardian profile change. Built-in profiles are `ask`, `auto`, and `yolo`; custom profile names from Guardian snapshots are also shown in the panel.
- `/guardian grants` requests a fresh Guardian snapshot and shows cached session grants.
- `/guardian clear-grants` clears cached Guardian grants and publishes a clear-grants request.

## Keybindings

`Ctrl+S` opens the Guardian panel. It does not publish `sandbox.cycle` or `sandbox.mode.change`.

`Shift+Tab` cycles to the next known Guardian profile when the Guardian panel is closed. The cycle order is `ask`, `auto`, `yolo`, then known custom profiles sorted by name. Custom profiles come from Guardian snapshots, profile change events, and the current profile when it is not already known.

## Guardian Panel

The Guardian panel opens as a blocking modal overlay and shows a flat, cursor-navigable list with:

- current Guardian profile
- current sandbox status
- available profiles
- cached session grants
- recent Guardian decisions

Panel keys:

- `Up` / `Down`: move the cursor through profiles, session grants, and recent decisions
- `Enter`: when a profile row is highlighted, publish a Guardian profile change and close the panel; grants and decisions are informational rows
- `r`: request a fresh Guardian snapshot
- `c`: clear session grants
- `q` / `Esc`: close the panel

The footer updates with the actions available for the highlighted item.

## Dialogs

Guardian approval dialogs are opened from typed `guardian.approval.request` events and require approval, decision, and nested Guardian request IDs. Resolutions publish typed `guardian.approval.resolution` events containing the approval ID and decision ID.

Supported Guardian approval choices are:

- allow once
- allow similar for session
- add rule to profile
- deny

Sandbox expansion dialogs are opened from typed `sandbox.expansion.request` events and require a sandbox expansion request ID. Resolutions publish typed `sandbox.expansion.resolution` events and carry the request ID in `metadata.request_id`.

Supported sandbox expansion choices are:

- allow once
- allow for session
- add sandbox rule to profile
- run unsandboxed once
- deny

## Notifications

The extension shows notifications for Guardian profile changes, Guardian blocks, repeated denials, and sandbox expansion allow/deny resolutions.

## Requirements

This module targets Go 1.26.2 and uses the Weave SDK, Weave TUI APIs, Bubble Tea v2, and Ultraviolet for TUI panel rendering.
