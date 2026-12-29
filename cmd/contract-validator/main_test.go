package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runCLI builds the validator and runs it, returning combined output and the
// exit code.
func runCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "contract-validator")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin, args...).CombinedOutput()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

const (
	chart    = "../../charts/sample-blueprint"
	legacy   = "../../testdata/legacy-v1-chart"
	td       = "../../internal/validator/testdata/"
	bothKeys = td + "v2/both-keys.yaml"
)

func TestCLIV2ConformsWithoutWarning(t *testing.T) {
	out, code := runCLI(t, chart)
	if code != 0 || !strings.Contains(out, "(version v2)") || strings.Contains(out, "warning") {
		t.Fatalf("exit %d, want 0 / v2 / no warning:\n%s", code, out)
	}
}

func TestCLINonConformantV2Rejected(t *testing.T) {
	out, code := runCLI(t, "../../testdata/nonconformant-chart")
	if code != 1 || !strings.Contains(out, "/blueprintContract") {
		t.Fatalf("exit %d, want 1:\n%s", code, out)
	}
}

func TestCLILegacyV1AcceptedWithDeprecationWarning(t *testing.T) {
	out, code := runCLI(t, legacy)
	if code != 0 || !strings.Contains(out, "(version v1)") {
		t.Fatalf("exit %d, want 0 / v1:\n%s", code, out)
	}
	for _, want := range []string{"warning", "serviceContract", "deprecated", "read-only", "blueprintContract"} {
		if !strings.Contains(out, want) {
			t.Errorf("deprecation warning must mention %q:\n%s", want, out)
		}
	}
}

func TestCLIBothKeysFails(t *testing.T) {
	out, code := runCLI(t, bothKeys)
	if code != 1 || !strings.Contains(out, "both blueprintContract") {
		t.Fatalf("exit %d, want 1 with the both-keys message:\n%s", code, out)
	}
}

func TestCLINullOverrideDeletesKeyLikeHelm(t *testing.T) {
	out, code := runCLI(t, "-f", td+"v2/override-null-optional.yaml", chart)
	if code != 0 {
		t.Fatalf("exit %d, want 0 (Helm would drop the key):\n%s", code, out)
	}
}

func TestCLINullOverrideOfRequiredKeyFails(t *testing.T) {
	out, code := runCLI(t, "-f", td+"v2/override-null-required.yaml", chart)
	if code != 1 || !strings.Contains(out, "missing properties: 'ticketing'") {
		t.Fatalf("exit %d, want 1 with ticketing missing:\n%s", code, out)
	}
}

func TestCLILegacyNullOverrideOfRequiredKeyFails(t *testing.T) {
	out, code := runCLI(t, "-f", td+"v1/override-null-required.yaml", legacy)
	if code != 1 || !strings.Contains(out, "missing properties: 'ticketing'") {
		t.Fatalf("exit %d, want 1 with ticketing missing:\n%s", code, out)
	}
}

func TestCLIMissingPathIsUsageError(t *testing.T) {
	if _, code := runCLI(t, "does-not-exist"); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}
