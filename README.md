# tui-guardian

`tui-guardian` is the Weave TUI safety surface for Guardian approvals and sandbox expansion requests. It replaces the old sandbox cycling UI with a Guardian-first status pill, approval dialogs, slash commands, and a tray panel.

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

## Keybinding

`Ctrl+S` opens the Guardian panel. It does not publish `sandbox.cycle` or `sandbox.mode.change`.

## Guardian Panel

The Guardian panel shows:

- current Guardian profile
- current sandbox status
- available profiles
- cached session grants
- recent Guardian decisions

Panel keys:

- `1` through `9`: select the profile at that index
- `r`: request a fresh Guardian snapshot
- `c`: clear session grants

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
