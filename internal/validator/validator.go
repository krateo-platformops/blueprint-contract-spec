// Package validator validates Helm chart values against the Krateo blueprint
// contract (schemas/<version>/values.schema.json).
package validator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v5"
	"sigs.k8s.io/yaml"

	"github.com/krateo-platformops/blueprint-contract-spec/schemas"
)

// Result is the outcome of validating one subject (chart or values file).
type Result struct {
	Subject    string
	Version    string
	Deprecated bool
	// Key is the values key the contract was declared under
	// (blueprintContract for v2, serviceContract for legacy v1/v1alpha1).
	Key string
	// Warnings carries non-fatal findings, e.g. the legacy-version deprecation.
	Warnings []string
	Errors   []string
}

// Valid reports whether the subject conforms to the contract.
func (r *Result) Valid() bool { return len(r.Errors) == 0 }

// ValidateChart validates a Helm chart directory's values against the
// contract. Extra values files are deep-merged over the chart's values.yaml
// (later files win), mirroring `helm install -f`.
func ValidateChart(chartDir string, extraValues []string) (*Result, error) {
	if _, err := os.Stat(filepath.Join(chartDir, "Chart.yaml")); err != nil {
		return nil, fmt.Errorf("%s is not a Helm chart (missing Chart.yaml)", chartDir)
	}
	return validateFiles(chartDir, append([]string{filepath.Join(chartDir, "values.yaml")}, extraValues...))
}

// ValidateValuesFile validates a standalone values file (plus optional
// overrides) against the contract.
func ValidateValuesFile(path string, extraValues []string) (*Result, error) {
	return validateFiles(path, append([]string{path}, extraValues...))
}

func validateFiles(subject string, files []string) (*Result, error) {
	var values map[string]interface{}
	for i, f := range files {
		doc, err := loadYAML(f)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			values = doc // the base is taken as written; only overrides delete
			continue
		}
		values = mergeMaps(values, doc)
	}
	res := ValidateValues(values)
	res.Subject = subject
	return res, nil
}

// ValidateValues validates an already-merged values document against the
// contract version it declares. Version selection is explicit and keyed:
//
//   - blueprintContract carries the current contract (v2);
//   - serviceContract carries the legacy contract (v1, v1alpha1), accepted
//     read-only with a deprecation warning;
//   - declaring both is an error (the document would be ambiguous);
//   - a version is only valid under its own key (v2 under serviceContract, or
//     v1 under blueprintContract, is rejected).
func ValidateValues(values map[string]interface{}) *Result {
	res := &Result{}

	_, hasNew := values[schemas.Key]
	_, hasOld := values[schemas.LegacyKey]
	switch {
	case hasNew && hasOld:
		res.Errors = []string{fmt.Sprintf(
			"/: both %s (blueprint contract v2) and %s (legacy service contract v1) are present; "+
				"declare exactly one - remove %s once migrated (see README, \"Migrating from v1\")",
			schemas.Key, schemas.LegacyKey, schemas.LegacyKey)}
		return res
	case !hasNew && !hasOld:
		res.Errors = []string{fmt.Sprintf(
			"/%s: required stanza is missing (legacy v1 charts declare %s)", schemas.Key, schemas.LegacyKey)}
		return res
	}
	key := schemas.Key
	if hasOld {
		key = schemas.LegacyKey
	}
	res.Key = key

	stanza, ok := values[key].(map[string]interface{})
	if !ok {
		res.Errors = []string{fmt.Sprintf("/%s: required stanza is missing", key)}
		return res
	}
	version, ok := stanza["version"].(string)
	if !ok || version == "" {
		res.Errors = []string{fmt.Sprintf("/%s/version: required field is missing", key)}
		return res
	}
	res.Version = version
	info, ok := schemas.Supported[version]
	if !ok || info.Key != key {
		res.Errors = []string{fmt.Sprintf(
			"/%s/version: unsupported contract version %q under %s (supported under %s: %s)",
			key, version, key, key, strings.Join(supportedVersions(key), ", "))}
		return res
	}
	res.Deprecated = info.Deprecated
	if info.Deprecated {
		res.Warnings = append(res.Warnings, fmt.Sprintf(
			"%s (contract %s) is deprecated and read-only: migrate to %s (contract %s); see README, \"Migrating from v1\"",
			schemas.LegacyKey, version, schemas.Key, schemas.Current))
	}

	sch, err := compile(version)
	if err != nil {
		res.Errors = []string{fmt.Sprintf("internal: cannot compile schema %s: %v", version, err)}
		return res
	}
	if err := sch.Validate(values); err != nil {
		res.Errors = flatten(err)
	}
	if key == schemas.Key {
		// capabilities[].gate: the rules a schema cannot say readably (v2 only; v1 has no gate).
		res.Errors = append(res.Errors, checkGates(stanza)...)
		// sso.requiresAcr: what it asks of the sign-in client it applies to.
		res.Errors = append(res.Errors, checkConsoleLevel(stanza)...)
		sort.Strings(res.Errors)
	}
	return res
}

func supportedVersions(key string) []string {
	var vs []string
	for v, info := range schemas.Supported {
		if info.Key == key {
			vs = append(vs, v)
		}
	}
	sort.Strings(vs)
	return vs
}

func compile(version string) (*jsonschema.Schema, error) {
	name := version + "/values.schema.json"
	f, err := schemas.FS.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c := jsonschema.NewCompiler()
	c.Draft = jsonschema.Draft7
	if err := c.AddResource(name, f); err != nil {
		return nil, err
	}
	return c.Compile(name)
}

func flatten(err error) []string {
	ve, ok := err.(*jsonschema.ValidationError)
	if !ok {
		return []string{err.Error()}
	}
	var out []string
	for _, be := range ve.BasicOutput().Errors {
		// Skip structural noise ("doesn't validate with ...") and keep leaves.
		if be.Error == "" || strings.HasPrefix(be.Error, "doesn't validate with") {
			continue
		}
		loc := be.InstanceLocation
		if loc == "" {
			loc = "/"
		}
		out = append(out, fmt.Sprintf("%s: %s", loc, be.Error))
	}
	if len(out) == 0 {
		out = []string{ve.Error()}
	}
	sort.Strings(out)
	return out
}

func loadYAML(path string) (map[string]interface{}, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- the validator reads the chart and values files its user names
	if err != nil {
		return nil, err
	}
	jsonRaw, err := yaml.YAMLToJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var doc map[string]interface{}
	if err := json.Unmarshal(jsonRaw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if doc == nil {
		doc = map[string]interface{}{}
	}
	return doc, nil
}

// mergeMaps deep-merges src over dst the way `helm install -f` coalesces
// values: maps merge recursively, lists and scalars replace, and a null in src
// deletes the key. Helm also drops a null that sits inside a map dst did not
// have, so no null survives from an override. dst and src are not modified;
// the result is a fresh copy.
func mergeMaps(dst, src map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(dst))
	for k, v := range dst {
		out[k] = v
	}
	for k, v := range src {
		if v == nil {
			delete(out, k)
			continue
		}
		sm, isMap := v.(map[string]interface{})
		if !isMap {
			out[k] = v
			continue
		}
		dm, _ := out[k].(map[string]interface{})
		out[k] = mergeMaps(dm, sm)
	}
	return out
}
