package server

import "testing"

func TestFieldUsage(t *testing.T) {
	t.Parallel()
	_, ada, mei, noam, _ := newIssueSite(t)
	id := addField(ada, "multiselect")
	field := fieldPath + "/" + id
	usage := "/rest/gidora/1/field/" + id + "/usage"
	trash := fieldPath + "/search/trashed"
	for _, c := range []*client{mei, noam} {
		c.want(403, "GET", usage, "")
		c.want(403, "GET", trash, "")
	}
	ada.want(404, "GET", "/rest/gidora/1/field/summary/usage", "")
	equal(t, "empty", ada.want(200, "GET", usage, "").at("count"), float64(0))
	ada.want(200, "POST", field+"/context/10001/option", `{"options":[{"value":"A"},{"value":"B"}]}`)
	mei.want(201, "POST", issuePath, newIssueBody("Example"))
	mei.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"`+id+`":[{"value":"A"},{"value":"B"}]}}`)
	equal(t, "two choices", ada.want(200, "GET", usage, "").at("count"), float64(1))
	ada.want(200, "POST", field+"/trash", "")
	equal(t, "trashed", ada.want(200, "GET", usage, "").at("count"), float64(1))
	equal(t, "trash", ada.want(200, "GET", trash, "").at("values", 0, "id"), id)
	equal(t, "active", ada.want(200, "GET", fieldPath+"/search?type=custom", "").at("total"), float64(0))
	ada.want(204, "DELETE", "/rest/api/3/project/DEMO", "")
	equal(t, "hidden", ada.want(200, "GET", usage, "").at("count"), float64(0))
	ada.want(303, "DELETE", field, "")
	ada.want(404, "GET", usage, "")
}
