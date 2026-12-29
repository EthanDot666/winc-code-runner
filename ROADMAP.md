# Roadmap

## 2026-12-28 Round 1 — Multi-language native runner (v0.3.0)

Ethan approved the independent Winc Code Runner project and requested predefined, one-click language templates. Round goals communicated via Feishu by the project coordinator at ~20:07–20:08 UTC+08.

Goals: retain 0.2.0 source history/Scala line-level runMain, add automatic and explicit language templates, custom executors, working directory, arguments, editor selection, stable Winc packaging, Linux actual tool tests, Windows x64 build. MITNC-1.0.

## 2026-12-28 Round 2 — Project tasks and process control (v0.4.0)

Round goals sent via Feishu at ~20:12–20:13 UTC+08 before further development. Implemented explicit project task picker (Cargo, Go package/module, npm scripts, Maven/Gradle wrappers as separate explicit choices, Make, sbt), local PATH detection, missing-tool diagnostics, owned terminal Stop/Rerun, project task arguments. 19 Go tests and vet, actual Linux Go/npm/Make plus controlled Cargo/Maven/Gradle/sbt wrapper probes, existing file and Scala protocol regressions, Windows/Linux x64 compiled. Winc stable CLI check/pack; Windows actual UI not yet verified. Linux helper on one Scala marker file measured VmRSS 4,384 kB in pre-final build (not total app memory).

## 2026-12-28 Round 3 — Bounded run history and error navigation (v0.5.0)

Round start announced via Feishu 20:22 UTC+08. Implemented 20-run/256 KiB session history, history reruns and clear; optional default-off diagnostics for failed run output, max 128 KiB captured; structured errors only, source/workspace validation, cap 100 diagnostics/24 files, Winc native Problems and explicit location jump. 24 Go unit tests and vet. Real GCC/G++/Python/Go failures and actual helper protocol, Rust parser fixture, stale/early exit handling, previous project/file/sbt regressions tested. Go standard-library/runtime notices copied verbatim from build toolchain for current and future ZIP; previous project license rights retained. No private output or history written to disk. Representative Linux helper RSS 4,920 kB after Scala marker; 5,028 kB after actual failed C compile and diagnostics. Actual Windows Winc GUI remains pending.

## 2026-12-28 Round 4 — Customizable per-language profiles (v0.6.0)

Round goal sent via Feishu at 20:34 UTC+08. Added per-language executable/arguments/cwd override; gcc/clang and g++/clang++ dropdowns, named custom multi-step templates, original sbt settings retained; read-only preview of current default template and saved sbt entries. Actual Python executable/args/cwd and named template run through real native helper; Clang selection preview only (not installed), Winc stable protocol tests prove preview is not an execution action. Go tests/vet and prior project/file/diagnostic regressions; Windows actual GUI remains unverified.

## 2026-12-28 Round 5 — Distribution and CI readiness (v0.7.0)

Round goal confirmed by Feishu 20:40 UTC+08. Canonical plugin directory, separate deterministic Windows/Linux x64 and arm64 runtime archives, SHA/size/architecture/license checks, combined stable portable ZIP, complete source plus fixed official GitHub Actions, local TOML dry-run. No marketplace PR or listing. Local stable Winc CLI checks both manifests (0 errors, 0 warnings). First CI builds proved host-path-dependent Go module-off import paths despite -trimpath. Added dependency-free go.mod (fixed canonical module path), local toolchain and offline build policy to eliminate this difference; CI run 52297975565 passed in full; all five local and CI ZIPs matched byte-for-byte and v0.7.0 released at commit a552ea2.

## 2026-12-28 Round 6 — Native configuration usability (v0.8.0)

Feishu goal announced at 20:50 UTC+08. Separate explicit native preview-template picker (including arbitrary named templates), no execution on choice/cancel; per-step tools/path/status and generated/deferred output checks; isolated config errors (unknown fields, invalid args/cwd/placeholders), valid sibling templates/overrides remain usable; project wrapper checks only stat. Stable Winc source itself tests chained quick-pick requests. Added native protocol regression for no side effects, malformed sibling and healthy execution. Preserve all older functions, four architecture ZIP pins and combined stable 0.4.0 ZIP.

## 2026-12-28 Round 7 — Independent compiler/runtime flags and temporary template args (v0.9.0)

Goal announced via Feishu at approximately 20:57 UTC+08. Independent per-language toolArgs native token array; flags before source (after Go/Scala CLI command, before PowerShell -File), program args only after source/compiled program, no shell. Run Template + Args and Preview Template + Args native chains, per-template prefill, cancel is inert and preview uses same validated plan. Real Python runtime -X dev, GCC define and include path containing spaces, C++20 standard, Java JVM property, exact historical rerun, controlled pure sbt run and preview verified. Existing settings and action IDs retained. Four-platform reproducible registry runtime archives and combined stable archive, CI validation required before release.

## 2026-12-28 Round 8 — Flexible file-based matching (v0.10.0)

Feishu goal announced at 21:05 UTC+08. Ordered settings-only file rules select built-in/named profiles in Auto, bounded filename and relative ** glob matching (no directory scanning), normalized slash, reject escaping/absolute/dot paths; matching and preview explain exact selection reason and precedence. Invalid entries are individually diagnosed and skipped; pure sbt default/line markers preserved except explicitly matched valid override; settings refresh markers and clear history. Actual native RPC test routes named commands, verifies previews/cancel do not execute, extension fallback, explicit fixed override, and Scala marker behavior. Four-architecture CI and reproducible release requirements remain.

## 2026-12-28 Round 9 — Actual Windows x64 CI and UTF-8 correction (v0.10.1)

Feishu goal confirmed 21:13 UTC+08. Added standard Windows 2025 x64 GitHub Actions job consuming the same verified Linux-built portable artifact. First run 52303303591: all native Go tests/vet and official pinned Winc 0.4.0 Windows CLI passed; native Node, Go (Unicode path), GCC/G++, PowerShell, actual npm.cmd, controlled sbt.bat/Maven wrapper and generic BAT rejection passed. Python 3.12 redirected stdout CP1252 failed Chinese output; fixed by Python-child-only UTF-8 environment when enabled. Java launcher converted non-ACP Chinese path to question marks; compare direct executable to distinguish JDK limitation and show ACP loss warning, without mutating global locale or args. Final run 52304442189 passed Linux and real Windows native jobs; Python fixed, direct OpenJDK 17.0.21.1 confirms non-ACP launcher argument limitation with warning, CLI both 0/0. v0.10.1 released from commit 73c4770. No GUI/ConPTY or ARM64 execution claimed.

## 2026-12-28 Round 10 — Project task run and preview parity (v0.11.0)

Feishu start confirmed. Native Run Project + Args/Preview Project/Preview Project + Args, per-tool flags and trailing argv with per-task and wrapper hierarchy, temporary state only; Make target and sbt fixed tasks have correct prompts. Go flags precede packages, Go build legacy tail converted to flags, npm flags before run and -- script args in tail, Cargo and Maven/Gradle/Make positions retained. Preview and Windows BAT preflight share actual validated plan; cancellation no launch, settings unchanged, old file and sbt line markers and history retained. Actual Go run/build, npm, Make; controlled Cargo/Gradle/Maven/sbt probes; native Windows/Linux CI and reproducible package pins required.

## 2026-12-28 Round 11 — Scala/JDK failure navigation (v0.12.0)

Feishu start confirmed. Default-off bounded JVM compiler location parser for Scala CLI, pure sbt line runMain/project compile/test, Java/javac and Maven/Gradle known compiler formats. Real compiler formats verified on Linux: javac/Java source launch, Scala 2.13.18, Scala 3.3.8, and actual isolated offline sbt 1.12.0 + Scala 2.12.21 compile and pure sbt line runMain failed and native Problems/jump worked. Scala3 real zero-based columns converted to Winc one-based; Scala2/Zinc and javac caret one-based. Multi-line found/required/symbol/location captured in bounded summary, source echo not retained; reject runtime frames, outside/nonexistent/stale files and cap tail/count/files. Windows native CI real Java/javac and controlled Scala2/3 Unicode+spaces/CRLF/ANSI paths; no Windows sbt compile or GUI claimed. Release requires Linux/Windows CI, verified four-architecture binaries and remote release SHA.

## 2026-12-28 Round 12 — Exact launcher status and timing (v0.13.0)

Feishu start confirmed before work. Direct child exit status preserved rather than mapping all errors to 1; POSIX termination maps to 128+signal. Default-off execution summary and observed duration/history of terminal lifecycle; no additional capture, no output persisted and no attribution of nested launcher statuses. Legacy sbt terminal cancellation remains zero and clearly printed, host history labels an ambiguous exit as exited, not success. Tests use actual native exit codes, npm direct-wrapper comparison, controlled sbt wrapper/cancel, scoped real process tree termination with protocol harness. Linux and real Windows CI plus reproducible four architecture archives required.

## 2026-12-28 Round 13 — Reusable named project tasks (v0.14.0)

Feishu goal confirmed before work. User setting namedProjectTasks adds project-level standalone multi-step native argv, workspace-relative existing cwd with symlink checks, explicit project placeholders, per-task default vs temporary arguments, no source editor required. Native existing project and preview pickers, sibling errors and tool inspection, explicit fixed sbt/npm/mvn/gradle aliases using existing safe launcher handling, generic arbitrary batch rejection; no repository task config loading or auto execution. Real Python and npm, controlled sbt launcher, actual owned stop and no subsequent step, inert preview/cancel, previous functionality; Linux/Windows CI and four reproducible architecture archives and remote checksums required.

## 2026-12-28 Round 14 — Explicit build launcher and sbt JDK (v0.15.0)

Feishu goal confirmed before work. Dedicated file/folder setting for sbt launch executable and JDK directory; auto PATH/inherited environment when unset, explicit invalid path no fallback. Project-executables JSON for six existing project-tool types, fixed aliases reused by named project tasks, actual Maven/Gradle wrapper choices unchanged. Only selected sbt child receives JAVA_HOME; all other tools and global environment/PATH unchanged. Preview/check tools read path metadata, no executable launch; keep existing Windows batch restrictions. Native controlled launcher with real java -version from selected JDK, exact args, Unicode/space paths, scope isolation, real owned stop and old regressions; double CI and reproducible four-platform artifacts required.

## 2026-12-28 Round 15 — Scala3 entry discovery (v0.16.0)

Feishu goal confirmed; add conservative indentation blocks and direct top-level @main method discovery with class name package.method, definition line, basic verified types/varargs, retain Scala2 App/main and scoped stale source protection. Skip nested/private, string interpolation/comments, invalid syntactic shapes, ambiguous duplicate entry classes. Initial local offline Scala3 sbt lacked scaladoc and compiler bridge; standard Maven Central public dependencies resolved with existing system CA truststore (TLS verification retained). Actual Scala3.3.8 compiler/JVM exercised all ten fixture entries, actual isolated sbt1.12.0 discoveredMainClasses and Winc line runMain object, typed @main and varargs. Native fixture on both CI OS includes BOM/CRLF, exact line/class, arguments, Test / runMain, stale source and false positives; no Windows actual compiler/GUI/ConPTY claim. Linux representative native helper RSS old 5276kB (0 markers), new 5172kB (16 markers), one measurement not benchmark. Double CI + reproducible four-architecture assets and remote verification required.

## 2026-12-28 Round 16 — Explicit sbt multi-module targets (v0.17.0)

Feishu start confirmed. Ordered workspace-relative glob rules designate actual user-provided project ID and optional auto/Compile/Test scope; explicit root empty ID, global fallback only when all rules valid and none match. File and line Run, Discover, project compile/test, preview and tool checks consistent target; stale marker IDs bound to route. Unsafe nearest build and malformed rules fail closed, no loading/guessing repository build definitions. Actual isolated Scala2.12.21/sbt1.12.0 two-project build with identical fully-qualified Compile/Test entry classes in alpha/beta, one module path with space, verified four real runMain outputs, module-specific Discover, Test compile. Native Windows/Linux controlled launcher fixtures and old regressions, reproducible 4 architecture CI artifacts and remote SHA gate.

## 2026-12-28 Round 17 — Native memory and robustness (v0.18.0)

Feishu start confirmed. Non-Scala document frames use metadata-only routing; Scala source cache 64 documents/16 MiB/4 MiB each, entry metadata limits; reuse unchanged scans, source-bound marker IDs instead of per-button cached choices. Byte-slice lexer, on-demand indentation, lazy normalization, bounded token/depth/entry and incremental work; never partial on budget, recover after close/full snapshot. Same pinned v0.17.0 vs new native executable stress on Linux and Windows with 1/4 MiB multi-document loads and repeated full/incremental edits, actual OS RSS/working set/peak and latency, no GC override, report helper only. First local Linux comparison non-Scala peak ~59→18 MiB, dense Scala stress peak ~154→71 MiB; 1 MiB unchanged full edit median ~36→7ms; actual values vary, report final CI and benchmark limitations. Require all prior feature/real sbt/compiler regression, four-platform reproducible packages and remote SHA.

Initial Windows CI resource guard fixture used text mode, translating LF to CRLF and exceeding the exact 4 MiB on-disk budget. The helper correctly rejected the oversized file; fixed test to write exact UTF-8 bytes and require 4 MiB, then rerun full CI.

## Finite 1.0 convergence (v0.19.0 candidate)

User approved the limited UI convergence via Feishu; the coordinator confirmed delivery of the round goals before work. Base is published v0.18.0; paused Discover & Run experiment is not merged. Two toolbar buttons Run/Stop, core right-click Run/Run + Args/Stop, dedicated selection action, eight ordinary settings (custom folder conditional). One default-off visibility toggle exposes all preserved legacy advanced settings and commands; no setting or command ID deleted, existing configured behavior continues. New unset Scala strategy defaults to pure sbt; explicitly stored Auto/Scala CLI keep their former behavior, no tool downloads. Run full old and new native tests, official stable CLI, reproducible CI builds; actual Windows GUI smoke remains required before final 1.0. Upon acceptance this project enters maintenance, no continuous feature expansion.

## 0.19.1 acceptance candidate defect repair

Following actual Windows Winc 0.4.0 GUI feedback, correct automatic Python resolution: inherited active virtual/Conda prefixes, absolute PATH order, no executable discovery probes, skip unverified zero-length Windows app aliases, recognize known installed Store runtime AppExecLink metadata, respect explicit Python executable overrides. Preserve planned interpreter across terminal, preview, selection and rerun. No new feature/settings or automatic environment modification. Candidate branch must pass native Windows/Linux CI and reproduce every archive before publication; final 1.0 remains gated on actual Windows GUI acceptance.
