# Changelog

## v0.18.0 — Bounded native helper resources

- Non-Scala document notifications are metadata-only: no source text decoding/cache/token scan for large generated Verilog or other irrelevant files. Keep bounded Scala snapshots and reuse entry scans when content is unchanged; avoid persistent per-button choice maps.
- Byte-slice lexer, on-demand indentation, lazy normalization and hard scan token/depth/entry budgets. Excess input produces no partial runnable entries, stale same-revision markers also bound to source digest. Bound incremental edit work and recover on complete snapshot/close/reopen.
- Native previous-release vs current same-machine Windows/Linux resource harness records actual OS RSS/working set, peak and round-trip latency for 1/4 MiB multi-document and repeated edit workloads. Does not measure entire Winc or force GC.

## v0.17.0 — Explicit multi-module sbt project routing

- Ordered user workspace-relative globs select sbt project ID and auto/Compile/Test source scope. Unmatched path preserves global projectId; empty ID explicitly selects build root. No repository build parsing/guessing.
- Shared target for line/file Run and Discover, built-in project compile/test and preview. Tooltip and tool checks show target and first-match reason. Changing route invalidates old line markers. Invalid rule mapping or unsafe nearest build fails closed rather than selecting a wrong same-named class.
- Actual isolated sbt1.12.0 Scala2.12.21 multi-module build ran four duplicate fully qualified Compile/Test classes correctly, plus isolated Discover and Test compile. Native Linux/Windows CI verifies controlled launcher routing, fallback, explicit root/scope, stale route, malformed config and previous features.

## v0.16.0 — Scala 3 indentation and top-level @main entries

- Add conservative Scala3 indentation/package/object scope recognition while retaining Scala2 top-level App/main scanning and stale source guards.
- Verified top-level @main, @scala.main and @_root_.scala.main class mapping, def line markers, simple basic/varargs signatures. Skip nested/private, comments/interpolated strings, unsupported and obviously invalid syntax, duplicate classes.
- Actual Scala3.3.8 compiler/JVM ran all ten fixture entry classes on Linux; real isolated sbt1.12.0 Scala3 discoveredMainClasses and Winc line runMain exercised object, typed @main and varargs. Native Linux/Windows helper protocol and controlled sbt fixtures cover CRLF/BOM, Test / runMain, args, stale versions and false positives. Real Windows Scala compiler GUI/ConPTY not claimed.

## v0.15.0 — Explicit build-tool launchers and sbt-only JDK

- Dedicated sbt executable/JDK path picker settings; blank preserves automatic PATH and inherited JAVA_HOME. All Scala line/file, discover, built-in sbt and named sbt tasks share selected launcher.
- Independent absolute project executable paths for Cargo, Go, npm, Maven, Gradle and Make. Named exact tool aliases share those paths. Explicit bad settings fail rather than falling back; project wrappers remain independent.
- Validate JDK bin/java and bin/javac without running tools in preview/checks. JAVA_HOME applied to the sbt child only; no global PATH/env changes. Preserve known batch launch safety.
- Native Linux/Windows fixture runs actual configured executable, JDK java -version and environment isolation, Unicode/space paths, invalid-path checks, owned process-tree Stop and precise rerun. Actual Windows explicit sbt BAT tested in CI; no GUI/ConPTY or ARM64 execution claimed.

## v0.14.0 — User-defined multi-step project tasks

- Named project tasks come exclusively from user plugin settings; no current source file or repository task config required. The existing native Project and Preview/+Args pickers expose them.
- Workspace-relative existing cwd, symlink/escape checks, explicit argv and project-only placeholders, per-task defaults and temporary override, exact rerun, fail-fast and owned Stop.
- Known sbt/npm/Maven/Gradle launcher aliases supported; arbitrary Windows batch commands are not implicitly executed.
- Native Linux/Windows integration tests use actual multi-step Python, real npm, controlled sbt wrapper and actual owned process tree termination. Preview and cancellation are inert; no source or output persistence.

## v0.13.0 — Exact launcher exit status and execution timing

- Preserve direct child exit codes across file, Scala sbt and project tasks; Linux signal exits use the conventional 128+signal code. No conflation with nested build tools or scripts.
- Optional default-off completion summary: elapsed time, success/nonzero launcher code, cancellation or failure before child launch. No output capture.
- Session history records terminal open failures, actual Winc exit status, observed duration and owned Stop, without claiming internal cancellation or child status from terminal exit alone.
- Linux/Windows native fixture tests exercise real exit codes, npm wrapper parity, controlled sbt launcher, cancellation and owned process tree termination; real Winc GUI/ConPTY remains unverified.

## v0.12.0 — Scala/sbt/JVM failure diagnostics
- Opt-in JVM compiler locations for Java/javac, Scala CLI, pure sbt line runMain/project compile/test and Maven/Gradle known formats.
- Distinguish Scala 3 dotc zero-based columns from one-based Scala 2/Zinc/Maven and javac caret positions; bounded multi-line summary, source echo excluded.
- Actual javac/source launcher and local cached Scala2/3 compilers, real isolated offline sbt compilation/runMain failures, native Problems and jumps validated. Windows native actual Java compilation and controlled Scala diagnostics, not Windows sbt compilation.

## v0.11.0 — Project task arguments and read-only preview
- Run Project + Args, Preview Project and Preview Project + Args native picker chains, with cancellation before launch.
- Global project flags/tail and per-tool/per-task settings; wrapper inherits base then own overrides.
- Correct flags placement for Go package/list, npm command, Cargo and build tools; fixed sbt compile/test stays independent.
- Preflight Windows project batch argv safety, exact preview and rerun. Real Linux/Windows CI gates retained.

## v0.10.1 — Native Windows verification and UTF-8 fix
- Real Windows x64 CI runs the release helper and official pinned Winc 0.4.0 CLI.
- Fix Python Windows redirected-stream Unicode output through child-only UTF-8 environment when enabled.
- Warn on possible Java launcher loss of characters outside the Windows ANSI code page; do not change system locale or argument data.
- Accurate generic error prefix; native Windows controlled BAT/stdio and tool tests.

## v0.10.0 — Ordered filename and workspace-relative template rules
- Auto selects the first valid owner-configured filename/relative glob rule, including recursive ** and named templates.
- Explicit fixed templates bypass rules; unmatched files retain existing extension and pure sbt strategies.
- Preview explains exact selection reason, tool checks report each invalid/matched/shadowed rule, and matching is bounded lexical comparison with no scans or execution.

## v0.9.0 — Compiler/runtime argv and temporary template args
- Separate built-in language toolArgs (pre-source compiler/runtime flags) from program args, with correct Go/Scala CLI and PowerShell ordering.
- Explicit Run Template + Args and Preview Template + Args native flows, effective per-template defaults, cancel-safe.
- Preview uses the same validated plan as launch, with readable literal metacharacters; history retains exact prepared argv.

## v0.8.0 — Named preview and configuration checks
- Inspect any built-in or named template through an explicit read-only native picker.
- Report each configured tool/step including resolved path, generated/deferred outputs, missing tools and unsupported executors without executing them.
- Isolate malformed sibling template/override entries and identify unknown keys, invalid placeholders, argument and cwd issues.

## v0.7.0 — Native CI and distribution layout
- Registry-ready source directory and separate platform/architecture binary ZIPs with exact metadata.
- Retain combined x64 portable installation ZIP for Winc stable 0.4.0.
- Reproducible builds, native test workflow, package integrity checks and explicit data/privacy documentation.

## v0.6.0 — Per-language settings and read-only execution preview
- Select gcc/clang and g++/clang++; override each built-in tool, default args and cwd.
- Named multi-step native argv templates in the Winc picker; preserve extension defaults and sbt.
- Preview current default template command and cwd; show saved Scala main tasks without starting any process.
- Temporary args input inherits the language default; history retains exact prepared command.

## v0.5.0 — Bounded session history and native error navigation (2026-12-28)
- Session-only last 20 runs (256 KiB budget), exact history rerun, clear history, workspace/settings invalidation.
- Opt-in failed-run diagnostics, read only most recent supported failure (128 KiB output maximum); bounded source validation.
- GCC/G++/Go/Python real failed-run parser and Winc Problems / explicit jump protocol. Rust location format fixture.
- Clear stale diagnostics, handle fast exit/capture error, filter paths within workspace, avoid retaining logs.
- Include Go standard library/runtime LICENSE and PATENTS notices unchanged.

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
