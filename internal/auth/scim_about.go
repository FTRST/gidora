package auth

import "net/http"

// What the provider can ask about this server: RFC 7643, sections 5 to 7.

func scimConfig(w http.ResponseWriter, _ *http.Request, c *scimCaller) error {
	yes, no := map[string]any{"supported": true}, map[string]any{"supported": false}
	scimJSON(w, http.StatusOK, map[string]any{
		"schemas":        []string{scimSchemas + "ServiceProviderConfig"},
		"patch":          yes,
		"bulk":           map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":         map[string]any{"supported": true, "maxResults": maxScimUsers},
		"changePassword": no,
		"sort":           no,
		"etag":           no,
		"authenticationSchemes": []any{map[string]any{
			"type": "oauthbearertoken", "name": "Access token", "primary": true,
			"description": "A token that a server administrator of Gidora makes for this provider.",
		}},
		"meta": map[string]any{"resourceType": "ServiceProviderConfig", "location": c.base + "/ServiceProviderConfig"},
	})
	return nil
}

// scimDescriptions answers with all of them, or with the one in the address.
func scimDescriptions(all func(*scimCaller) []map[string]any) func(http.ResponseWriter, *http.Request, *scimCaller) error {
	return func(w http.ResponseWriter, r *http.Request, c *scimCaller) error {
		if r.URL.Query().Has("filter") {
			return &scimError{status: http.StatusForbidden, detail: "This list can't be filtered."}
		}
		found := all(c)
		id := r.PathValue("id")
		if id == "" {
			scimList(w, r, 1, len(found), found)
			return nil
		}
		for _, one := range found {
			if one["id"] == id {
				scimJSON(w, http.StatusOK, one)
				return nil
			}
		}
		return errScimMissing
	}
}

func resourceTypes(c *scimCaller) []map[string]any {
	all := []map[string]any{}
	for _, name := range []string{"User", "Group"} {
		all = append(all, map[string]any{
			"schemas": []string{scimSchemas + "ResourceType"}, "id": name, "name": name,
			"endpoint": "/" + name + "s", "schema": scimSchemas + name,
			"meta": map[string]any{"resourceType": "ResourceType", "location": c.base + "/ResourceTypes/" + name},
		})
	}
	return all
}

type attribute = map[string]any

// describe says how an attribute behaves. more overrides what most have in common.
func describe(name, kind, description string, more attribute) attribute {
	a := attribute{
		"name": name, "type": kind, "description": description, "multiValued": false, "required": false,
		"mutability": "readWrite", "returned": "default",
	}
	if kind == "string" || kind == "reference" {
		a["caseExact"], a["uniqueness"] = false, "none"
	}
	for key, value := range more {
		a[key] = value
	}
	return a
}

func schemas(c *scimCaller) []map[string]any {
	schema := func(name, description string, attributes ...attribute) map[string]any {
		return map[string]any{
			"schemas": []string{scimSchemas + "Schema"}, "id": scimSchemas + name, "name": name,
			"description": description, "attributes": attributes,
			"meta": map[string]any{"resourceType": "Schema", "location": c.base + "/Schemas/" + scimSchemas + name},
		}
	}
	list := func(parts ...attribute) attribute { return attribute{"multiValued": true, "subAttributes": parts} }
	return []map[string]any{
		schema("User", "Someone with an account",
			describe("userName", "string", "The provider's name for the person. It is the address if there are no emails.", attribute{"required": true, "uniqueness": "server"}),
			describe("name", "complex", "The parts of the name, used if there is no displayName", attribute{"subAttributes": []attribute{
				describe("formatted", "string", "The whole name", nil),
				describe("givenName", "string", "The given name", nil),
				describe("familyName", "string", "The family name", nil),
			}}),
			describe("displayName", "string", "The name that others see", nil),
			describe("emails", "complex", "One address is kept: the primary one, else the one for work, else the first.", list(
				describe("value", "string", "The address", nil),
				describe("type", "string", "Such as work", nil),
				describe("primary", "boolean", "Whether it is the main one", nil),
			)),
			describe("active", "boolean", "False ends sessions and API tokens at once.", nil),
		),
		schema("Group", "People who belong together at the provider",
			describe("displayName", "string", "The name, which an administrator can give a group in Gidora", attribute{"required": true, "caseExact": true, "uniqueness": "server"}),
			describe("members", "complex", "The people in the group", list(
				describe("value", "string", "The id of a User of this provider", attribute{"caseExact": true, "mutability": "immutable"}),
				describe("$ref", "reference", "The address of the User", attribute{"caseExact": true, "mutability": "readOnly", "referenceTypes": []string{"User"}}),
				describe("display", "string", "The person's name", attribute{"mutability": "readOnly"}),
				describe("type", "string", "Always User", attribute{"mutability": "readOnly", "canonicalValues": []string{"User"}}),
			)),
		),
	}
}
