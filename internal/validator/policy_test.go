package validator

import (
	"os"
	"strings"
	"testing"
)

// The rendered chart marker names are the v2 ones.
func TestSampleBlueprintDescriptorTemplateUsesV2Names(t *testing.T) {
	raw, err := os.ReadFile("../../charts/sample-blueprint/templates/blueprint-descriptor.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	for _, want := range []string{
		"-blueprint-descriptor",
		`krateo.io/blueprint-descriptor: "true"`,
		"krateo.io/blueprint-contract-version",
		"blueprintContract.yaml:",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("descriptor template must contain %q", want)
		}
	}
	if strings.Contains(doc, "serviceContract") || strings.Contains(doc, "service-descriptor") {
		t.Error("descriptor template must not use legacy names")
	}
}
