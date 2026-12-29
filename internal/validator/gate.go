package validator

import (
	"fmt"
	"regexp"
	"strings"
)

// The limits below are the ones the blueprint record guard enforces on what the registrar writes from a chart
// (blueprint-rollout, record-policy.yaml). The contract must never allow what the guard refuses, so a gated
// capability is held to them here.
const (
	maxGatedCapabilities = 50  // capabilities with a gate in one chart
	maxGateRules         = 100 // rules of a capability with a gate (the guard's "covers")
)

var (
	acrCharset       = regexp.MustCompile(`^[A-Za-z0-9:._-]+$`)
	ruleGroupCharset = regexp.MustCompile(`^[a-z0-9.*-]*$`)
	ruleResCharset   = regexp.MustCompile(`^[a-z0-9*/.-]+$`)
	ruleVerbCharset  = regexp.MustCompile(`^[a-z*]+$`)
)

// forbiddenGateGroups are API groups a capability's gate may never name: gating them would let a blueprint
// put a refusal on the platform's own objects (namespaces, secrets, pods and nodes live in the core group).
var forbiddenGateGroups = map[string]string{
	"":                             "the core group (namespaces, secrets, pods, nodes)",
	"rbac.authorization.k8s.io":    "rbac.authorization.k8s.io",
	"admissionregistration.k8s.io": "admissionregistration.k8s.io",
	"apiextensions.k8s.io":         "apiextensions.k8s.io",
}

// checkGates applies the rules of capabilities[].gate that a JSON Schema cannot express readably: the level
// comes from requiresAcr alone (so enforcement must be acr and requiresAcr set), no operation may name a
// platform-owned group or a wildcard, and every operation must be granted by the capability's own rules.
// The shape (label, verbs, unknown keys) is the schema's. It never panics on a malformed document: what it
// cannot read is left to the schema's own errors.
func checkGates(stanza map[string]interface{}) []string {
	caps, _ := stanza["capabilities"].([]interface{})
	var errs []string
	gated := 0
	for _, c := range caps {
		if cm, ok := c.(map[string]interface{}); ok {
			if _, has := cm["gate"]; has {
				gated++
			}
		}
	}
	if gated > maxGatedCapabilities {
		errs = append(errs, fmt.Sprintf("/blueprintContract/capabilities: %d capabilities have a gate; at most %d may", gated, maxGatedCapabilities))
	}
	for i, c := range caps {
		cm, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		g, has := cm["gate"]
		if !has {
			continue
		}
		at := fmt.Sprintf("/%s/capabilities/%d/gate", "blueprintContract", i)
		name, _ := cm["name"].(string)
		if enf, _ := cm["enforcement"].(string); enf != "acr" {
			errs = append(errs, fmt.Sprintf("%s: capability %q has a gate, which needs enforcement: acr (it is %q); the gate's level is requiresAcr and nothing else", at, name, enf))
		}
		if acr, _ := cm["requiresAcr"].(string); acr == "" {
			errs = append(errs, fmt.Sprintf("%s: capability %q has a gate but no requiresAcr; requiresAcr is the only source of the gate's level", at, name))
		}
		if acr, _ := cm["requiresAcr"].(string); acr != "" && !acrCharset.MatchString(acr) {
			errs = append(errs, fmt.Sprintf("%s: requiresAcr %q of capability %q has a character outside A-Z a-z 0-9 : . _ - that a gated capability may use", at, acr, name))
		}
		if rl, _ := cm["rules"].([]interface{}); len(rl) > maxGateRules {
			errs = append(errs, fmt.Sprintf("%s: capability %q has %d rules; a capability with a gate may have at most %d", at, name, len(rl), maxGateRules))
		}
		errs = append(errs, checkGateRuleCharsets(at, name, cm["rules"])...)
		gm, ok := g.(map[string]interface{})
		if !ok {
			continue
		}
		ops, _ := gm["operations"].([]interface{})
		rules, _ := cm["rules"].([]interface{})
		seen := map[string]int{}
		for j, o := range ops {
			om, ok := o.(map[string]interface{})
			if !ok {
				continue
			}
			if g, r := om["group"], om["resource"]; g != nil && r != nil {
				key := fmt.Sprintf("%v/%v", g, r)
				if first, dup := seen[key]; dup {
					errs = append(errs, fmt.Sprintf("%s/operations/%d: the gate names %s/%v twice (also operations/%d); name each group and resource once and list all its verbs", at, j, groupLabel(fmt.Sprint(g)), r, first))
				}
				seen[key] = j
			}
			group, gok := om["group"].(string)
			resource, rok := om["resource"].(string)
			if !gok || !rok {
				continue
			}
			opAt := fmt.Sprintf("%s/operations/%d", at, j)
			if why, bad := forbiddenGateGroups[group]; bad {
				errs = append(errs, fmt.Sprintf("%s: the group %q is %s; a gate may not refuse operations on the platform's own objects", opAt, group, why))
			}
			if strings.Contains(group, "*") {
				errs = append(errs, fmt.Sprintf("%s: the group %q contains a wildcard; name the group", opAt, group))
			}
			if strings.Contains(resource, "*") {
				errs = append(errs, fmt.Sprintf("%s: the resource %q contains a wildcard; name the resource (a subresource in full, like pods/exec)", opAt, resource))
			}
			verbs, _ := om["verbs"].([]interface{})
			for _, v := range verbs {
				verb, ok := v.(string)
				if !ok {
					continue
				}
				if !ruleCovers(rules, group, resource, verb) {
					errs = append(errs, fmt.Sprintf("%s: capability %q does not grant %s on %s/%s in its own rules; a gate can only restrict what the capability itself grants", opAt, name, verb, groupLabel(group), resource))
				}
			}
		}
	}
	return errs
}

func groupLabel(g string) string {
	if g == "" {
		return "core"
	}
	return g
}

// ruleCovers reports whether any rule grants verb on group/resource, like Kubernetes RBAC: "*" matches
// anything, and "<resource>/*" matches every subresource of that resource.
func ruleCovers(rules []interface{}, group, resource, verb string) bool {
	for _, r := range rules {
		rm, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		if listHas(rm["apiGroups"], func(s string) bool { return s == "*" || s == group }) &&
			listHas(rm["resources"], func(s string) bool {
				return s == "*" || s == resource || (strings.HasSuffix(s, "/*") && strings.HasPrefix(resource, strings.TrimSuffix(s, "*")))
			}) &&
			listHas(rm["verbs"], func(s string) bool { return s == "*" || s == verb }) {
			return true
		}
	}
	return false
}

func listHas(v interface{}, match func(string) bool) bool {
	l, _ := v.([]interface{})
	for _, e := range l {
		if s, ok := e.(string); ok && match(s) {
			return true
		}
	}
	return false
}

// checkGateRuleCharsets holds the rules of a capability with a gate to the character sets the record guard
// accepts for them: the rules become the guard's "covers".
func checkGateRuleCharsets(at, name string, rules interface{}) []string {
	var errs []string
	rl, _ := rules.([]interface{})
	for i, r := range rl {
		rm, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		for _, f := range []struct {
			key string
			re  *regexp.Regexp
			set string
		}{
			{"apiGroups", ruleGroupCharset, "a-z 0-9 . * -"},
			{"resources", ruleResCharset, "a-z 0-9 * / . -"},
			{"verbs", ruleVerbCharset, "a-z *"},
		} {
			items, _ := rm[f.key].([]interface{})
			for _, it := range items {
				if str, ok := it.(string); ok && !f.re.MatchString(str) {
					errs = append(errs, fmt.Sprintf("%s: capability %q has a gate, so rules/%d %s entry %q may use only the characters %s", at, name, i, f.key, str, f.set))
				}
			}
		}
	}
	return errs
}
