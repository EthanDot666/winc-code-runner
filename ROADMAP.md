# Roadmap

## 2026-12-28 Round 1 — Multi-language native runner (v0.3.0)

Ethan approved the independent Winc Code Runner project and requested predefined, one-click language templates. Round goals communicated via Feishu by the project coordinator at ~20:07–20:08 UTC+08.

Goals: retain 0.2.0 source history/Scala line-level runMain, add automatic and explicit language templates, custom executors, working directory, arguments, editor selection, stable Winc packaging, Linux actual tool tests, Windows x64 build. MITNC-1.0.

## 2026-12-28 Round 2 — Project tasks and process control (v0.4.0)

Round goals sent via Feishu at ~20:12–20:13 UTC+08 before further development. Implemented explicit project task picker (Cargo, Go package/module, npm scripts, Maven/Gradle wrappers as separate explicit choices, Make, sbt), local PATH detection, missing-tool diagnostics, owned terminal Stop/Rerun, project task arguments. 19 Go tests and vet, actual Linux Go/npm/Make plus controlled Cargo/Maven/Gradle/sbt wrapper probes, existing file and Scala protocol regressions, Windows/Linux x64 compiled. Winc stable CLI check/pack; Windows actual UI not yet verified. Linux helper on one Scala marker file measured VmRSS 4,384 kB in pre-final build (not total app memory).

## Proposed next round — run history and error navigation (not started)

Use only supported Winc stable protocol. Explore bounded output capture and diagnostic mapping for actual compiler errors (C/C++/Python/Rust/Go where available); retain terminal output, clear stale issues on a new run; expose recent commands via an in-session history picker, with controlled reruns and no disk-retained output or secrets. Verify actual mechanism, maintain resource caps and previous Run behavior. Announce exact round goals via Feishu before development.
