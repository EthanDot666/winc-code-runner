# Source build & validation

Winc 0.4.0 stable code plugin with native Go helper (standard library only, Go 1.27.5).
From src, set GO111MODULE=off (or initialize a module); create ../bin then execute:

    go test ./...
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o ../bin/sbt-file-run .
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o ../bin/sbt-file-run.exe .

From plugin root:

    winc plugin check .
    winc plugin pack . -o dot.sbt-file-run-0.2.0.zip

The code plugin uses Winc v0.4.0 tagged protocol: winc/initialize, documentOpened, documentChanged, documentClosed, setDecorations, decorationClicked, showInput, openTerminal with save=all, terminalExited and releaseTerminal. The child runner checks the normalized UTF-8 source SHA-256 and selected entry before invoking sbt. Process and workspace-file permission are necessary for the host's native terminal and save-all API. Avoid broader file scope. Actual Windows UI verification is not possible on the Linux cloud executor.

Integration test: python3 tests/integration.py bin/sbt-file-run simulates Winc protocol and uses a temporary fake sbt to verify the terminal invocation (including stale source refusal). For real sbt, supply --real-project /path/to/a/disposable/SpinalTemplateSbt checkout and make sbt available on PATH. The script adds/removes a temporary argument-echo source and writes generated RTL in the disposable checkout. Actual run on Linux: all tests passed, both .v and .vhd were generated, quoted arguments reached the main class correctly. Official v0.4.0 tag commit 4b1a55ec1aafa154ffecc3122385d368af5623c8; SpinalTemplateSbt master head 324e3dce52b6edb6ece2e58218aef6e7984b958d.
