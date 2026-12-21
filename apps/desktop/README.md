# apps/desktop (reserved)

Planned for Phase 2: a desktop app built with **Tauri v2** (Rust shell) and a **React + TypeScript + Vite** front end.

The app contains no subscription or configuration logic. It starts the Go side as a sidecar (`primary`, later the privileged helper `primaryd`) and talks to it over local JSON, so the CLI and the GUI always behave the same. Shared logic lives in [`core/service`](../../core/service); see [docs/architecture.md](../../docs/architecture.md).

Nothing to build here yet.
