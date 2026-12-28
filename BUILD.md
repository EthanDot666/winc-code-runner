# Build, test and release

Go 1.27.5 standard-library-only native helper; support Windows and Linux x64/arm64. The older combined portable ZIP targets Windows/Linux x64 only and preserves the Winc 0.4.0 stable installation workflow.

The canonical plugin folder is `plugins/code-runner/`. Its manifest points to pinned native runtime assets for use by Winc Registry. Building requires a trusted Go 1.27.5 installation and Python 3.11+; tests use installed local tools, never install extras.

```sh
env GO111MODULE=on GOTOOLCHAIN=local GOPROXY=off go test ./src
env GO111MODULE=on GOTOOLCHAIN=local GOPROXY=off go vet ./src
# Rebuild deterministic archives and check pins (no network/upload):
python3 scripts/package.py
python3 scripts/verify_packages.py dist/registry
mkdir -p bin
unzip -p dist/registry/winc-code-runner-0.14.0.zip bin/winc-code-runner > bin/winc-code-runner
chmod +x bin/winc-code-runner
python3 tests/template_integration.py bin/winc-code-runner
python3 tests/config_integration.py bin/winc-code-runner
python3 tests/tool_args_integration.py bin/winc-code-runner
python3 tests/file_rules_integration.py bin/winc-code-runner
python3 tests/runner_integration.py bin/winc-code-runner
python3 tests/project_integration.py bin/winc-code-runner
python3 tests/project_options_integration.py bin/winc-code-runner
python3 tests/diagnostic_integration.py bin/winc-code-runner
python3 tests/jvm_diagnostic_integration.py bin/winc-code-runner
winc plugin check plugins/code-runner
mkdir -p dist/legacy-check
unzip -qo dist/registry/winc-code-runner-0.14.0.zip -d dist/legacy-check
winc plugin check dist/legacy-check
```

For a new release, update manifest version and helper version, then run `python3 scripts/package.py --write-pins`. Review the generated checksums, commit manifest and complete source. The GitHub Actions workflow rebuilds from source, runs native tests, uploads candidate runtime and combined portable ZIPs for inspection, and fails closed on mismatched binary pins. Publish only from a fully successful run. A dependency-free go.mod ensures the program build metadata does not embed a checkout-specific absolute import path. Download CI artifacts from the passing run, verify them, and publish to the matching release without replacing prior assets. CI has no release-write token. Validate portable manifest through Winc 0.4.0 stable CLI. Do not claim GUI/architecture execution tests without running the actual architecture.

## Future Registry registration (not submitted)

Official [registration guide](https://github.com/DEEIX-AI/winc-registry/blob/main/.github/CONTRIBUTING.md) and [code plugin specification](https://github.com/DEEIX-AI/winc-registry/blob/main/docs/plugins/README.md) require complete source in public repository, platform/arch ZIPs produced by GitHub Actions, binary URL/size/SHA pins, exact source directory/version/full commit, and reviewer verification. Both x64 and arm64 archives are built for listed Windows and Linux. Root `src/` is complete native source; `plugins/code-runner/` contains all source manifest references, locale files and license notices. The assets unpack to Winc's `.winc-bin/`.

After verified release, run `python3 scripts/registration_dry_run.py` at the intended published default-branch commit to print the exact candidate `plugins/dot.sbt-file-run.toml`. Verify full repository commit, release URLs and CI run. It makes no network changes; do not submit an upstream PR without separate authorization. No marketplace registration or availability is claimed. The official community code-plugin catalog requires a Winc version later than 0.4.0; continue using manual combined ZIP for stable 0.4.0.

The standard GitHub-hosted Windows x64 job runs actual Go tests and the candidate portable EXE with native Python/Node/Java/Go/GCC/G++/PowerShell/npm runners and controlled BAT wrappers. It also checks the official Windows Winc v0.4.0 portable release (15,005,172 bytes, SHA-256 04b994681547079e4b1af0cb527ea6e828e75900c58a777a395e724e471e2ada), without installing Winc or any third-party runtime. Native stdio testing does not replace actual Winc GUI/ConPTY/ARM64 tests.

The JVM diagnostic integration runs actual Java source launcher and javac when installed, plus controlled Scala2/3 native-path transcripts. To optionally verify real cached Scala compilers, supply existing official jar classpaths through WINC_SCALA2_CP and/or WINC_SCALA3_CP plus WINC_SCALA3_LIB, and WINC_JAVA if needed. For actual local offline sbt verification, provide a disposable project with the documented Broken.scala error fixture and a trusted sbt launcher configured to use local caches via WINC_SBT_FIXTURE and WINC_SBT_BIN. No additional tools are bundled or fetched by the helper.
