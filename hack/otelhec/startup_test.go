package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDisposableSplunkStartup(t *testing.T) {
	// Restrict PATH to this stub. The test never invokes the Docker engine.
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("INVOCATION", filepath.Join(root, "invocation"))
	const stub = `#!/bin/sh
case "$1" in
run) printf '%s\n' "$@" > "$INVOCATION" ;;
inspect)
    case "$3" in
    *IPAddress*) echo '192.0.2.1' ;;
    '{{.State.Status}} {{.State.ExitCode}}') echo "$STATE" ;;
    *) exit 2 ;;
    esac ;;
*) exit 3 ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "docker"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	f := fixture{network: "test"}
	api, err := f.startSplunk(ctx, "test")
	if err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(os.Getenv("INVOCATION"))
	if err != nil {
		t.Fatal(err)
	}
	command := string(args)
	if strings.Count(command, "/opt/splunk/var") != 1 ||
		!strings.Contains(command, "--mount\ntype=volume,target=/opt/splunk/var,volume-nocopy\n") ||
		!strings.Contains(command, "/hack/splunk/qualification_storage.py,target=/openbao/storage.py,readonly\n") ||
		!strings.HasSuffix(command, splunkImage+"\n-ec\n/usr/bin/python3 -I -S /openbao/storage.py && "+
			"exec /bin/sh /openbao/start.sh\n") {
		t.Fatal("expected a fresh anonymous mount and mandatory storage check before provisioning")
	}

	t.Setenv("STATE", "running 0")
	if err = checkSplunkRunning(ctx, "test"); err != nil {
		t.Fatal(err)
	}
	// Fail request construction locally. An exited container must immediately end the readiness check.
	api.address = "://invalid"
	t.Setenv("STATE", "exited 8")
	if _, err = api.waitReady("test"); err == nil || !strings.Contains(err.Error(), "exited 8") ||
		!strings.Contains(err.Error(), "splunk-startup.log") {
		t.Fatal("missing startup failure evidence")
	}
}
