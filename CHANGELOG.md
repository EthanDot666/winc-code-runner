# Changelog

## v0.4.0 — Project tasks and native terminal lifecycle (2026-12-28)
- Explicit project task picker for Cargo, Go modules/packages, existing npm scripts, Maven/Gradle and their wrappers, Make, sbt compile/test.
- Local PATH detection and missing-tool explanation; no automatic install or script execution during detection.
- Scoped Stop/Rerun using Winc-owned terminal handles, early-exit race handling, settings/workspace invalidation.
- Isolated project command argument setting, bounded script metadata, symlink/workspace checks.
- Preserved v0.3.0 single-file/selection and pure sbt entry APIs.

## v0.3.0 — Winc Code Runner (2026-12-28)
- Converted the existing pure sbt runner into a general native code runner.
- Added auto/explicit fixed language templates and native template selection.
- Added custom per-extension argv arrays with multi-step commands, working directory and parameters.
- Added independent script selection run via in-memory Winc snapshot.
- Preserved original Scala scanner, exact line-level sbt runMain and selected main re-validation.
- Kept internal plugin ID and original sbt setting keys for upgrading.
- New code uses MITNC-1.0; prior MIT release retained.

## v0.2.0 — original sbt runner (MIT)
- Stable Winc 0.4.0 supported native line-level Run and Run + Args decorations.
- Source digest validation, toolbar fallback, sbt multi-entry and arguments.
