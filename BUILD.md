# Reproducible build

Standard-library-only Go helper, built with Go 1.27.5. Winc stable 0.4.0 (Windows/Linux x64).

```sh
export GO111MODULE=off
go test ./src
go vet ./src
mkdir -p bin
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/winc-code-runner ./src
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/winc-code-runner.exe ./src
python3 tests/template_integration.py bin/winc-code-runner
python3 tests/runner_integration.py bin/winc-code-runner
python3 tests/diagnostic_integration.py bin/winc-code-runner
# Project integration requires go/npm/make in PATH; use module mode.
env -u GO111MODULE python3 tests/project_integration.py bin/winc-code-runner
winc plugin check .
winc plugin pack . -o winc-code-runner-0.6.0.zip
sha256sum winc-code-runner-0.6.0.zip
```

Winc v0.4.0 official stable CLI checks the source manifest and ZIP. Integration harness sends Winc's JSON-RPC messages (not a substitute for actual Windows GUI verification). Native tools must be installed on the host to execute examples; the harness reports missing tools as skips. `tests/integration.py --real-project` can additionally run actual sbt on a disposable public SpinalTemplateSbt checkout, if sbt is available.
