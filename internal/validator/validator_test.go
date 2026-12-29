package validator

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const (
	sampleV2 = "../../charts/sample-blueprint"
	legacyV1 = "../../testdata/legacy-v1-chart"
)

func validate(t *testing.T, chart string, extra ...string) *Result {
	t.Helper()
	res, err := ValidateChart(chart, extra)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func validateFile(t *testing.T, path string) *Result {
	t.Helper()
	res, err := ValidateValuesFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func wantInvalid(t *testing.T, res *Result, substr string) {
	t.Helper()
	if res.Valid() {
		t.Fatalf("expected rejection mentioning %q, but it validated", substr)
	}
	if joined := strings.Join(res.Errors, "\n"); !strings.Contains(joined, substr) {
		t.Fatalf("expected an error mentioning %q, got:\n%s", substr, joined)
	}
}

// ---- v2 (blueprintContract) ----

func TestSampleBlueprintConformsV2(t *testing.T) {
	res := validate(t, sampleV2)
	if !res.Valid() {
		t.Fatalf("sample blueprint must conform, got errors:\n%s", strings.Join(res.Errors, "\n"))
	}
	if res.Version != "v2" || res.Key != "blueprintContract" {
		t.Fatalf("expected v2 under blueprintContract, got %s under %s", res.Version, res.Key)
	}
	if res.Deprecated || len(res.Warnings) != 0 {
		t.Fatalf("v2 must not be deprecated or warn: %v", res.Warnings)
	}
}

func TestNonConformantV2ChartRejected(t *testing.T) {
	res := validate(t, "../../testdata/nonconformant-chart")
	for _, want := range []string{"roleMapping", "ticketing", "enforcement"} {
		wantInvalid(t, res, want)
	}
}

func TestV2UnknownVersionRejected(t *testing.T) {
	wantInvalid(t, validateFile(t, "testdata/v2/unknown-version.yaml"), "unsupported contract version")
}

func TestV2MissingStanzaRejected(t *testing.T) {
	wantInvalid(t, validateFile(t, "testdata/v2/missing-stanza.yaml"), "/blueprintContract: required stanza is missing")
}

func TestV1VersionUnderV2KeyRejected(t *testing.T) {
	wantInvalid(t, validateFile(t, "testdata/v2/wrong-key-version.yaml"), "unsupported contract version")
}

func TestV2AcrCapabilityRequiresAcrValue(t *testing.T) {
	wantInvalid(t, validate(t, sampleV2, "testdata/v2/override-acr-capability.yaml"), "requiresAcr")
}

func TestV2OverrideBreaksConformance(t *testing.T) {
	wantInvalid(t, validate(t, sampleV2, "testdata/v2/override-bad-version.yaml"), "unsupported contract version")
}

func TestV2NullOverrideOfOptionalKeyConforms(t *testing.T) {
	res := validate(t, sampleV2, "testdata/v2/override-null-optional.yaml")
	if !res.Valid() {
		t.Fatalf("Helm deletes the key, so the document conforms; got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestV2NullOverrideOfRequiredKeyIsMissing(t *testing.T) {
	wantInvalid(t, validate(t, sampleV2, "testdata/v2/override-null-required.yaml"), "missing properties: 'ticketing'")
}

// ---- ticketing.routing.queue: a tag-safe string, required ----

func TestV2RoutingQueueRejectsNonTagSafeValues(t *testing.T) {
	for _, f := range []string{"uppercase", "space", "too-long", "empty"} {
		t.Run(f, func(t *testing.T) {
			res := validate(t, sampleV2, "testdata/v2/override-queue-"+f+".yaml")
			wantInvalid(t, res, "/blueprintContract/ticketing/routing/queue")
		})
	}
}

func TestV2RoutingQueueIsRequired(t *testing.T) {
	wantInvalid(t, validate(t, sampleV2, "testdata/v2/override-queue-missing.yaml"), "missing properties: 'queue'")
	wantInvalid(t, validate(t, sampleV2, "testdata/v2/override-routing-missing.yaml"), "missing properties: 'routing'")
}

func TestV2RoutingQueueAcceptsTagSafeValues(t *testing.T) {
	// The sample's own `platform`, and a 63-character value made of digits, letters, '-' and '_'.
	for _, extra := range [][]string{nil, {"testdata/v2/override-queue-valid-edges.yaml"}} {
		res := validate(t, sampleV2, extra...)
		if !res.Valid() {
			t.Fatalf("a tag-safe queue must conform, got:\n%s", strings.Join(res.Errors, "\n"))
		}
	}
}

// ---- version selection: both keys ----

func TestBothKeysPresentRejected(t *testing.T) {
	res := validateFile(t, "testdata/v2/both-keys.yaml")
	wantInvalid(t, res, "both blueprintContract")
	wantInvalid(t, res, "serviceContract")
	if res.Version != "" {
		t.Fatalf("no version may be selected when both keys are present, got %q", res.Version)
	}
}

// ---- v1 (serviceContract): legacy, read-only, deprecated ----

func TestLegacyV1StillConformsWithDeprecationWarning(t *testing.T) {
	res := validate(t, legacyV1)
	if !res.Valid() {
		t.Fatalf("v1 must keep validating, got errors:\n%s", strings.Join(res.Errors, "\n"))
	}
	if res.Version != "v1" || res.Key != "serviceContract" || !res.Deprecated {
		t.Fatalf("expected deprecated v1 under serviceContract, got %+v", res)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "blueprintContract") ||
		!strings.Contains(res.Warnings[0], "read-only") {
		t.Fatalf("warning must name the replacement key and say read-only: %v", res.Warnings)
	}
}

func TestLegacyV1NonConformantChartRejected(t *testing.T) {
	res := validate(t, "../../testdata/nonconformant-chart-v1")
	for _, want := range []string{"roleMapping", "ticketing", "enforcement"} {
		wantInvalid(t, res, want)
	}
}

func TestLegacyV1alpha1AcceptedAsDeprecated(t *testing.T) {
	res := validateFile(t, "testdata/v1/valid-v1alpha1.yaml")
	if !res.Valid() {
		t.Fatalf("v1alpha1 values must validate, got errors:\n%s", strings.Join(res.Errors, "\n"))
	}
	if !res.Deprecated || len(res.Warnings) != 1 {
		t.Fatalf("v1alpha1 must be deprecated with a warning: %+v", res)
	}
}

func TestV2VersionUnderLegacyKeyRejected(t *testing.T) {
	wantInvalid(t, validateFile(t, "testdata/v1/unknown-version.yaml"), "unsupported contract version")
}

func TestLegacyMissingStanzaRejected(t *testing.T) {
	wantInvalid(t, validateFile(t, "testdata/v1/missing-stanza.yaml"), "required stanza is missing")
}

func TestLegacyV1AcrCapabilityRequiresAcrValue(t *testing.T) {
	wantInvalid(t, validate(t, legacyV1, "testdata/v1/override-acr-capability.yaml"), "requiresAcr")
}

func TestLegacyV1OverrideBreaksConformance(t *testing.T) {
	wantInvalid(t, validate(t, legacyV1, "testdata/v1/override-bad-version.yaml"), "unsupported contract version")
}

func TestLegacyV1NullOverrideOfOptionalKeyConforms(t *testing.T) {
	res := validate(t, legacyV1, "testdata/v1/override-null-optional.yaml")
	if !res.Valid() {
		t.Fatalf("got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestLegacyV1NullOverrideOfRequiredKeyIsMissing(t *testing.T) {
	wantInvalid(t, validate(t, legacyV1, "testdata/v1/override-null-required.yaml"), "missing properties: 'ticketing'")
}

func m(kv ...interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for i := 0; i < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func TestMergeNullDeletesTopLevelKey(t *testing.T) {
	got := mergeMaps(m("a", 1.0, "b", 2.0), m("a", nil))
	if want := m("b", 2.0); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestMergeNullDeletesNestedKey(t *testing.T) {
	got := mergeMaps(m("a", m("x", 1.0, "y", m("p", 1.0, "q", 2.0))), m("a", m("y", m("p", nil))))
	if want := m("a", m("x", 1.0, "y", m("q", 2.0))); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestMergeNullForAbsentKeyLeavesNothing(t *testing.T) {
	got := mergeMaps(m("a", 1.0), m("ghost", nil, "fresh", m("keep", 1.0, "drop", nil)))
	if want := m("a", 1.0, "fresh", m("keep", 1.0)); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
	if _, ok := got["ghost"]; ok {
		t.Fatal("a null for an absent key must leave no key behind")
	}
}

func TestMergeNonNullStillMerges(t *testing.T) {
	base := m("a", 1.0, "b", m("x", 1.0, "y", 2.0), "list", []interface{}{1.0, 2.0}, "scalar", "s")
	over := m("b", m("x", 9.0, "z", 3.0), "list", []interface{}{9.0}, "scalar", m("now", "a map"))
	got := mergeMaps(base, over)
	want := m("a", 1.0, "b", m("x", 9.0, "y", 2.0, "z", 3.0), "list", []interface{}{9.0}, "scalar", m("now", "a map"))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestMergeDoesNotModifyInputs(t *testing.T) {
	base := m("a", 1.0, "b", m("x", 1.0))
	over := m("a", nil, "b", m("x", nil, "n", 2.0))
	mergeMaps(base, over)
	if !reflect.DeepEqual(base, m("a", 1.0, "b", m("x", 1.0))) {
		t.Fatalf("base modified: %#v", base)
	}
	if !reflect.DeepEqual(over, m("a", nil, "b", m("x", nil, "n", 2.0))) {
		t.Fatalf("override modified: %#v", over)
	}
}

// ---- capabilities[].gate (additive, optional, enforcement: acr only) ----

// gateCap is one capability, valid by default, that a test bends in exactly one way. The sample's other
// capabilities are replaced by it (arrays are replaced, like helm -f), so every error comes from this one.
func gateCap(mutate func(c map[string]interface{})) map[string]interface{} {
	c := map[string]interface{}{
		"name":        "pods-shell",
		"title":       "Open a shell in a pod",
		"enforcement": "acr",
		"requiresAcr": "urn:krateo:loa:2",
		"gate": map[string]interface{}{
			"label": "Opening a shell",
			"operations": []interface{}{
				map[string]interface{}{"group": "composition.krateo.io", "resource": "samples", "verbs": []interface{}{"delete"}},
			},
		},
		"rules": []interface{}{
			map[string]interface{}{"apiGroups": []interface{}{"composition.krateo.io"}, "resources": []interface{}{"samples"}, "verbs": []interface{}{"delete"}},
		},
	}
	if mutate != nil {
		mutate(c)
	}
	return c
}

func op(c map[string]interface{}, i int) map[string]interface{} {
	return c["gate"].(map[string]interface{})["operations"].([]interface{})[i].(map[string]interface{})
}

func gateValues(t *testing.T, c map[string]interface{}) *Result {
	t.Helper()
	return gateValuesMany(t, c)
}

func gateValuesMany(t *testing.T, cs ...map[string]interface{}) *Result {
	t.Helper()
	doc, err := loadYAML(sampleV2 + "/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	list := make([]interface{}, 0, len(cs))
	for _, c := range cs {
		list = append(list, c)
	}
	doc["blueprintContract"].(map[string]interface{})["capabilities"] = list
	return ValidateValues(doc)
}

// onlyGateError requires that every error is about the gate, that at least one carries want, and returns them.
func onlyGateError(t *testing.T, res *Result, want string) {
	t.Helper()
	wantInvalid(t, res, want)
	for _, e := range res.Errors {
		if !strings.Contains(e, "/gate") && !strings.Contains(e, "gate") {
			t.Fatalf("an error unrelated to the gate (the case must fail for its own reason only): %s", e)
		}
	}
}

func TestGateValidExampleConforms(t *testing.T) {
	// The sample chart carries a gate on its delete capability.
	if res := validate(t, sampleV2); !res.Valid() {
		t.Fatalf("the sample with a gate must conform, got:\n%s", strings.Join(res.Errors, "\n"))
	}
	// Subresource in full, several verbs, covered by a wildcard-free rule.
	c := gateCap(func(c map[string]interface{}) {
		c["gate"] = map[string]interface{}{"label": "Opening a shell", "operations": []interface{}{
			map[string]interface{}{"group": "apps", "resource": "deployments/scale", "verbs": []interface{}{"update", "patch"}},
		}}
		c["rules"] = []interface{}{map[string]interface{}{"apiGroups": []interface{}{"apps"}, "resources": []interface{}{"deployments/scale"}, "verbs": []interface{}{"update", "patch"}}}
	})
	if res := gateValues(t, c); !res.Valid() {
		t.Fatalf("a valid gate must conform, got:\n%s", strings.Join(res.Errors, "\n"))
	}
	// A capability without gate stays valid: the field is optional (an N-1 chart is unchanged).
	if res := gateValues(t, gateCap(func(c map[string]interface{}) { delete(c, "gate") })); !res.Valid() {
		t.Fatalf("no gate must conform, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestGateRefusedVerbs(t *testing.T) {
	for _, v := range []string{"get", "list", "watch", "*", "approve"} {
		t.Run(v, func(t *testing.T) {
			res := gateValues(t, gateCap(func(c map[string]interface{}) { op(c, 0)["verbs"] = []interface{}{v} }))
			wantInvalid(t, res, "/gate/operations/0/verbs/0")
		})
	}
}

func TestGateRefusedLabels(t *testing.T) {
	long := strings.Repeat("a", 161)
	// The contract refuses the union of what the record guard refuses (a quote, ';', a backslash, any control character) and the
	// line separators U+2028 and U+2029, so a chart that passes here is never refused at registration for its label.
	for name, label := range map[string]string{"semicolon": "Deleting; now", "double-quote": `Deleting "now"`, "backslash": `Deleting\now`,
		"newline": "Deleting\nnow", "carriage-return": "Deleting\rnow", "tab": "Deleting\tnow", "nul": "Deleting\x00now", "unit-separator": "Deleting\x1fnow", "delete-char": "Deleting\x7fnow",
		"escape": "Deleting\x1bnow", "line-separator": "Deleting\u2028now", "paragraph-separator": "Deleting\u2029now", "empty": "", "too-long": long} {
		t.Run(name, func(t *testing.T) {
			res := gateValues(t, gateCap(func(c map[string]interface{}) { c["gate"].(map[string]interface{})["label"] = label }))
			wantInvalid(t, res, "/gate/label")
		})
	}
	// 160 characters is the limit and is accepted.
	if res := gateValues(t, gateCap(func(c map[string]interface{}) { c["gate"].(map[string]interface{})["label"] = strings.Repeat("a", 160) })); !res.Valid() {
		t.Fatalf("a 160-character label must conform, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestGateRefusedShapes(t *testing.T) {
	cases := map[string]struct {
		mutate func(c map[string]interface{})
		want   string
	}{
		"missing label":      {func(c map[string]interface{}) { delete(c["gate"].(map[string]interface{}), "label") }, "missing properties: 'label'"},
		"no operations":      {func(c map[string]interface{}) { c["gate"].(map[string]interface{})["operations"] = []interface{}{} }, "/gate/operations"},
		"missing operations": {func(c map[string]interface{}) { delete(c["gate"].(map[string]interface{}), "operations") }, "missing properties: 'operations'"},
		"empty verbs":        {func(c map[string]interface{}) { op(c, 0)["verbs"] = []interface{}{} }, "/gate/operations/0/verbs"},
		"empty resource":     {func(c map[string]interface{}) { op(c, 0)["resource"] = "" }, "/gate/operations/0/resource"},
	}
	// The platform writes the condition, mode, policy name and level: none can be set here.
	for _, k := range []string{"condition", "mode", "policyName", "level", "requiresAcr"} {
		k := k
		cases["extra key "+k] = struct {
			mutate func(c map[string]interface{})
			want   string
		}{func(c map[string]interface{}) { c["gate"].(map[string]interface{})[k] = "x" }, "additionalProperties '" + k + "' not allowed"}
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			wantInvalid(t, gateValues(t, gateCap(tc.mutate)), tc.want)
		})
	}
}

func TestGateNeedsEnforcementAcrAndRequiresAcr(t *testing.T) {
	for _, enf := range []string{"rbac", "abac", "cross-org"} {
		t.Run(enf, func(t *testing.T) {
			res := gateValues(t, gateCap(func(c map[string]interface{}) {
				c["enforcement"] = enf
				delete(c, "requiresAcr")
				c["crossOrgRole"] = "r"
				c["abac"] = map[string]interface{}{"celExpression": "true", "match": map[string]interface{}{"kinds": []interface{}{"Sample"}}}
			}))
			wantInvalid(t, res, "has a gate, which needs enforcement: acr")
		})
	}
	res := gateValues(t, gateCap(func(c map[string]interface{}) { delete(c, "requiresAcr") }))
	wantInvalid(t, res, "has a gate but no requiresAcr")
}

func TestGateRefusedPlatformGroupsAndWildcards(t *testing.T) {
	// The capability grants each of these, so the only reason to refuse is the group or the wildcard itself.
	cases := []struct{ name, group, resource, want string }{
		{"core", "", "namespaces", "is the core group"},
		{"rbac", "rbac.authorization.k8s.io", "clusterroles", "rbac.authorization.k8s.io; a gate may not"},
		{"admissionregistration", "admissionregistration.k8s.io", "validatingadmissionpolicies", "admissionregistration.k8s.io; a gate may not"},
		{"apiextensions", "apiextensions.k8s.io", "customresourcedefinitions", "apiextensions.k8s.io; a gate may not"},
		{"wildcard group", "*", "samples", "contains a wildcard; name the group"},
		{"wildcard resource", "composition.krateo.io", "*", "contains a wildcard; name the resource"},
		{"wildcard subresource", "", "pods/*", "contains a wildcard; name the resource"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := gateValues(t, gateCap(func(c map[string]interface{}) {
				op(c, 0)["group"], op(c, 0)["resource"] = tc.group, tc.resource
				c["rules"] = []interface{}{map[string]interface{}{"apiGroups": []interface{}{"*"}, "resources": []interface{}{"*"}, "verbs": []interface{}{"delete"}}}
			}))
			onlyGateError(t, res, tc.want)
			for _, e := range res.Errors {
				if strings.Contains(e, "does not grant") {
					t.Fatalf("the capability grants it; only the group or wildcard may be the reason: %s", e)
				}
			}
		})
	}
}

func TestGateOperationMustBeCoveredByOwnRules(t *testing.T) {
	cases := map[string]func(c map[string]interface{}){
		"other group":    func(c map[string]interface{}) { op(c, 0)["group"] = "apps" },
		"other resource": func(c map[string]interface{}) { op(c, 0)["resource"] = "things" },
		"other verb":     func(c map[string]interface{}) { op(c, 0)["verbs"] = []interface{}{"delete", "create"} },
		"subresource not covered by its parent": func(c map[string]interface{}) {
			op(c, 0)["resource"] = "samples/status"
		},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			res := gateValues(t, gateCap(m))
			wantInvalid(t, res, "does not grant")
			wantInvalid(t, res, "a gate can only restrict what the capability itself grants")
		})
	}
	// Wildcards in the capability's own rules do cover (like RBAC): the capability grants it.
	res := gateValues(t, gateCap(func(c map[string]interface{}) {
		op(c, 0)["resource"] = "samples/status"
		c["rules"] = []interface{}{map[string]interface{}{"apiGroups": []interface{}{"composition.krateo.io"}, "resources": []interface{}{"samples/*"}, "verbs": []interface{}{"*"}}}
	}))
	if !res.Valid() {
		t.Fatalf("rules with wildcards that grant the operation must cover it, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}

func TestGateNotAllowedInLegacyV1(t *testing.T) {
	// v1 is read-only and has no gate: the field is refused there, as any unknown key.
	doc, err := loadYAML(legacyV1 + "/values.yaml")
	if err != nil {
		t.Fatal(err)
	}
	caps := doc["serviceContract"].(map[string]interface{})["capabilities"].([]interface{})
	caps[0].(map[string]interface{})["gate"] = map[string]interface{}{"label": "x", "operations": []interface{}{}}
	wantInvalid(t, ValidateValues(doc), "gate")
}

// ---- the record guard's other limits: the contract never allows what the guard refuses ----

func TestGateAtMostFiftyOperations(t *testing.T) {
	ops := func(n int) []interface{} {
		out := make([]interface{}, 0, n)
		for i := 0; i < n; i++ {
			out = append(out, map[string]interface{}{"group": "composition.krateo.io", "resource": fmt.Sprintf("kind%d", i), "verbs": []interface{}{"delete"}})
		}
		return out
	}
	mk := func(n int) map[string]interface{} {
		return gateCap(func(c map[string]interface{}) {
			c["gate"].(map[string]interface{})["operations"] = ops(n)
			c["rules"] = []interface{}{map[string]interface{}{"apiGroups": []interface{}{"composition.krateo.io"}, "resources": []interface{}{"*"}, "verbs": []interface{}{"delete"}}}
		})
	}
	if res := gateValues(t, mk(50)); !res.Valid() {
		t.Fatalf("50 operations must conform, got:\n%s", strings.Join(res.Errors, "\n"))
	}
	wantInvalid(t, gateValues(t, mk(51)), "/gate/operations")
}

func TestGateAtMostFiftyGatedCapabilities(t *testing.T) {
	mk := func(n int) []map[string]interface{} {
		var out []map[string]interface{}
		for i := 0; i < n; i++ {
			name := fmt.Sprintf("cap-%d", i)
			out = append(out, gateCap(func(c map[string]interface{}) { c["name"] = name }))
		}
		return out
	}
	if res := gateValuesMany(t, mk(50)...); !res.Valid() {
		t.Fatalf("50 gated capabilities must conform, got:\n%s", strings.Join(res.Errors, "\n"))
	}
	wantInvalid(t, gateValuesMany(t, mk(51)...), "51 capabilities have a gate; at most 50 may")
}

func TestGateOneOperationPerGroupAndResource(t *testing.T) {
	res := gateValues(t, gateCap(func(c map[string]interface{}) {
		g := c["gate"].(map[string]interface{})
		g["operations"] = append(g["operations"].([]interface{}), map[string]interface{}{"group": "composition.krateo.io", "resource": "samples", "verbs": []interface{}{"delete"}})
	}))
	onlyGateError(t, res, "names composition.krateo.io/samples twice")
}

func TestGateGroupAndResourceCharacterSets(t *testing.T) {
	for name, tc := range map[string]struct{ group, resource string }{
		"uppercase group":    {"Composition.krateo.io", "samples"},
		"underscore group":   {"composition_krateo.io", "samples"},
		"uppercase resource": {"composition.krateo.io", "Samples"},
		"dot in resource":    {"composition.krateo.io", "samples.v1"},
		"space in resource":  {"composition.krateo.io", "sam ples"},
	} {
		t.Run(name, func(t *testing.T) {
			res := gateValues(t, gateCap(func(c map[string]interface{}) {
				op(c, 0)["group"], op(c, 0)["resource"] = tc.group, tc.resource
				c["rules"] = []interface{}{map[string]interface{}{"apiGroups": []interface{}{"*"}, "resources": []interface{}{"*"}, "verbs": []interface{}{"delete"}}}
			}))
			wantInvalid(t, res, "/gate/operations/0/")
		})
	}
}

func TestGateRequiresAcrCharacterSet(t *testing.T) {
	res := gateValues(t, gateCap(func(c map[string]interface{}) { c["requiresAcr"] = "urn:krateo:loa 2" }))
	onlyGateError(t, res, "has a character outside A-Z a-z 0-9 : . _ -")
}

func TestGateCapabilityRuleCharactersAndCount(t *testing.T) {
	// The capability's rules become the guard's "covers": a gated capability may use only the characters it accepts.
	res := gateValues(t, gateCap(func(c map[string]interface{}) {
		c["rules"] = []interface{}{map[string]interface{}{"apiGroups": []interface{}{"composition.krateo.io"}, "resources": []interface{}{"*", "Samples"}, "verbs": []interface{}{"delete"}}}
	}))
	onlyGateError(t, res, `rules/0 resources entry "Samples" may use only the characters`)
	many := make([]interface{}, 101)
	for i := range many {
		many[i] = map[string]interface{}{"apiGroups": []interface{}{"composition.krateo.io"}, "resources": []interface{}{"samples"}, "verbs": []interface{}{"delete"}}
	}
	onlyGateError(t, gateValues(t, gateCap(func(c map[string]interface{}) { c["rules"] = many })), "has 101 rules; a capability with a gate may have at most 100")
	// A capability without a gate keeps its freedom: the limits are the gate's.
	if res := gateValues(t, gateCap(func(c map[string]interface{}) {
		delete(c, "gate")
		c["rules"] = []interface{}{map[string]interface{}{"apiGroups": []interface{}{"composition.krateo.io"}, "resources": []interface{}{"Samples"}, "verbs": []interface{}{"delete"}}}
	})); !res.Valid() {
		t.Fatalf("a capability without a gate is not held to the gate's limits, got:\n%s", strings.Join(res.Errors, "\n"))
	}
}
