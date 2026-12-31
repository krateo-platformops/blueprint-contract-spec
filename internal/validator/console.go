package validator

import (
	"fmt"
	"regexp"
)

// consoleClientID is what the platform's blueprint record accepts as the name of a console.
var consoleClientID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// checkConsoleLevel applies what sso.requiresAcr asks of the client it applies to (identity.keycloak.client): a
// clientId the platform's record can hold, and OpenID Connect, whose tokens carry the level. A chart without
// sso.requiresAcr is not looked at, so nothing that validated before is refused. The form of the level is the
// schema's. It never panics on a malformed document: what it cannot read is left to the schema's own errors.
func checkConsoleLevel(stanza map[string]interface{}) []string {
	sso, _ := stanza["sso"].(map[string]interface{})
	if _, has := sso["requiresAcr"]; !has {
		return nil
	}
	identity, _ := stanza["identity"].(map[string]interface{})
	keycloak, _ := identity["keycloak"].(map[string]interface{})
	client, _ := keycloak["client"].(map[string]interface{})
	var errs []string
	if id, ok := client["clientId"].(string); ok && !consoleClientID.MatchString(id) {
		errs = append(errs, fmt.Sprintf("/blueprintContract/sso/requiresAcr: needs a clientId of 1 to 63 letters, digits, '.', '_' or '-' that starts with a letter or digit; identity.keycloak.client.clientId is %q", id))
	}
	if p, _ := client["protocol"].(string); p == "saml" {
		errs = append(errs, "/blueprintContract/sso/requiresAcr: needs identity.keycloak.client.protocol openid-connect; it is \"saml\"")
	}
	return errs
}
