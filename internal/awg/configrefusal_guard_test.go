package awg_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The guard pins configRefusal's signatures to the amneziawg-tools source.
// These fixtures carry the real pinned lines (tag v3.1.20260812), not invented
// ones: the guard must pass on them and fail as soon as a signature's source
// text drifts - the same "fail the build, do not ship silently unpatched"
// discipline as scripts/patch-awg-quick.sh, which quickpatch_test.go
// exercises alongside.
func TestConfigRefusalGuardDetectsUpstreamMessageDrift(t *testing.T) {
	guard := filepath.Join("..", "..", "scripts", "check-config-refusal.sh")
	files := map[string]string{
		"config.c": "" +
			"fprintf(stderr, \"Line unrecognized: `%s'\\n\", line);\n" +
			"fprintf(stderr, \"Unable to parse %s: `%s'\\n\", name, value);\n" +
			"fprintf(stderr, \"Unable to parse %s: `%s'\\n\", name, value);\n" +
			"fprintf(stderr, \"Unable to parse WG_ENDPOINT_RESOLUTION_RETRIES: `%s'\\n\", retries);\n",
		"setconf.c": "" +
			"fprintf(stderr, \"Configuration parsing error\\n\");\n" +
			"fprintf(stderr, \"Invalid configuration\\n\");\n" +
			"perror(\"Unable to modify interface\");\n",
		"wg-quick/linux.bash": "" +
			"PROGRAM=\"${0##*/}\"\n" +
			"echo \"$PROGRAM: $*\" >&2\n" +
			"die \"\\`$2' is neither true nor false\"\n",
	}

	write := func(t *testing.T, dir string) {
		t.Helper()
		for name, body := range files {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	// The pinned source passes.
	dir := t.TempDir()
	write(t, dir)
	if out, err := exec.Command("sh", guard, dir).CombinedOutput(); err != nil {
		t.Fatalf("guard on pinned source: %v\n%s", err, out)
	}

	// Drift shapes a stem grep cannot see: re-quoting and punctuation leave
	// the old message text in place but kill configRefusal's exact match
	// forms, and a die() format change kills the whole "$PROGRAM: " family.
	// The guard must fail each one with the drifted signature named.
	drifts := []struct{ name, file, from, to, want string }{
		{"message renamed", "setconf.c", "Configuration parsing error", "Config parse error", "Configuration parsing error"},
		{"message re-quoted", "config.c", "Line unrecognized: `%s'", "Line unrecognized: \\\"%s\\\"", "Line unrecognized"},
		{"whole-line message gains punctuation", "setconf.c", "Configuration parsing error\\n", "Configuration parsing error.\\n", "Configuration parsing error"},
		{"die() drops its format", "wg-quick/linux.bash", "echo \"$PROGRAM: $*\" >&2", "echo \"$*\" >&2", "$PROGRAM"},
		{"read_bool re-quotes the value", "wg-quick/linux.bash", "\\`$2'", "\\\"$2\\\"", "is neither true nor false"},
	}
	for _, d := range drifts {
		t.Run(d.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir)
			path := filepath.Join(dir, d.file)
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			drifted := strings.Replace(string(body), d.from, d.to, 1)
			if drifted == string(body) {
				t.Fatalf("fixture no longer contains %q", d.from)
			}
			if err := os.WriteFile(path, []byte(drifted), 0o644); err != nil {
				t.Fatal(err)
			}
			out, err := exec.Command("sh", guard, dir).CombinedOutput()
			if err == nil {
				t.Fatalf("guard passed a drifted source:\n%s", out)
			}
			if !strings.Contains(string(out), d.want) {
				t.Errorf("guard output does not name the drifted signature:\n%s", out)
			}
		})
	}
}
