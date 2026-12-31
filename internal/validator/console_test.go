package validator

import (
	"strings"
	"testing"
)

// consoleValues is the sample's values with sso.requiresAcr set to level and the client bent by mutate.
func consoleValues(t *testing.T, level interface{}, mutate func(client map[string]interface{})) *Result {
	t.Helper()
	doc, err := loadYAML(sampleV2 + "/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c := doc["blueprintContract"].(map[string]interface{})
	c["sso"].(map[string]interface{})["requiresAcr"] = level
	if mutate != nil {
		mutate(c["identity"].(map[string]interface{})["keycloak"].(map[string]interface{})["client"].(map[string]interface{}))
	}
	return ValidateValues(doc)
}

// onlyError requires exactly one error, and that it carries want: the case fails for its own reason only.
func onlyError(t *testing.T, res *Result, want string) {
	t.Helper()
	wantInvalid(t, res, want)
	if len(res.Errors) != 1 {
		t.Fatalf("expected one error, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestConsoleLevelIsOptional(t *testing.T) {
	doc, err := loadYAML(sampleV2 + "/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	sso := doc["blueprintContract"].(map[string]interface{})["sso"].(map[string]interface{})
	if _, has := sso["requiresAcr"]; has {
		t.Fatal("the sample must not declare sso.requiresAcr: it stands for the charts that do not")
	}
	if res := ValidateValues(doc); !res.Valid() {
		t.Fatalf("a contract without sso.requiresAcr must stay valid, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestConsoleLevelAccepted(t *testing.T) {
	for _, level := range []string{"gold", "2", "urn:krateo:loa:2", "a.b_c-d:e", strings.Repeat("a", 63)} {
		t.Run(level, func(t *testing.T) {
			if res := consoleValues(t, level, nil); !res.Valid() {
				t.Fatalf("must conform, got:\n%s", strings.Join(res.Errors, "\n"))
			}
		})
	}
	// The protocol may be left out: openid-connect is its default.
	if res := consoleValues(t, "gold", func(c map[string]interface{}) { delete(c, "protocol") }); !res.Valid() {
		t.Fatalf("no protocol must conform, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestConsoleLevelRefused(t *testing.T) {
	for name, level := range map[string]interface{}{"empty": "", "space": "gold level", "quote": `go"ld`, "slash": "a/b", "line break": "gold\n",
		"too long": strings.Repeat("a", 64), "number": 2.0, "list": []interface{}{"gold"}, "null": nil} {
		t.Run(name, func(t *testing.T) {
			onlyError(t, consoleValues(t, level, nil), "/blueprintContract/sso/requiresAcr: ")
		})
	}
}

func TestConsoleLevelNeedsAUsableClient(t *testing.T) {
	const wantID = "needs a clientId of 1 to 63 letters, digits"
	for name, id := range map[string]string{"address": "https://console.example.com", "space": "my console", "starts with a dash": "-console",
		"too long": strings.Repeat("a", 64)} {
		t.Run(name, func(t *testing.T) {
			onlyError(t, consoleValues(t, "gold", func(c map[string]interface{}) { c["clientId"] = id }), wantID)
		})
	}
	saml := func(c map[string]interface{}) { c["protocol"] = "saml" }
	onlyError(t, consoleValues(t, "gold", saml), "protocol openid-connect")
}

func TestClientStaysFreeWithoutConsoleLevel(t *testing.T) {
	// Without sso.requiresAcr nothing new is asked of the client.
	doc, err := loadYAML(sampleV2 + "/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	client := doc["blueprintContract"].(map[string]interface{})["identity"].(map[string]interface{})["keycloak"].(map[string]interface{})["client"].(map[string]interface{})
	client["clientId"], client["protocol"] = "https://console.example.com", "saml"
	if res := ValidateValues(doc); !res.Valid() {
		t.Fatalf("must stay valid, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestLegacyV1HasNoConsoleLevel(t *testing.T) {
	doc, err := loadYAML(legacyV1 + "/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc["serviceContract"].(map[string]interface{})["sso"].(map[string]interface{})["requiresAcr"] = "gold"
	wantInvalid(t, ValidateValues(doc), "additionalProperties 'requiresAcr' not allowed")
}
