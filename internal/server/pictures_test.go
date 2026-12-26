package server

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
)

const thumbnailPath = filePath + "thumbnail/"

func pngFile(t *testing.T, w, h int) string {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// addFile adds a file to an issue and returns its ID.
func (c *client) addFile(issue, name, content string) string {
	c.site.t.Helper()
	return c.want(200, "POST", issuePath+"/"+issue+"/attachments", form(name, "image/png", content)).at(0, "id").(string)
}

// thumb asks for a preview. The config is empty unless the answer is a picture.
func (c *client) thumb(rest string, header ...string) (*http.Response, image.Config) {
	t := c.site.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", c.site.url+thumbnailPath+rest, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(header) == 2 {
		req.Header.Set(header[0], header[1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	config := image.Config{}
	if res.StatusCode == 200 {
		if config, err = jpeg.DecodeConfig(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
	}
	return res, config
}

func withPicture(attrs string) string {
	return `{"type":"doc","version":1,"content":[{"type":"mediaSingle","attrs":{"layout":"center"},"content":[{"type":"media","attrs":{` + attrs + `}}]}]}`
}

func ownPicture(id, alt string) string {
	return withPicture(fmt.Sprintf(`"type":"file","id":%q,"collection":"","alt":%q`, id, alt))
}

func describing(document string) string { return `{"fields":{"description":` + document + `}}` }

func TestThumbnails(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	added := mei.want(200, "POST", filesPath, form("a.png", "text/html", pngFile(t, 2000, 1000)))
	id := added.at(0, "id").(string)
	equal(t, "address", added.at(0, "thumbnail"), s.url+thumbnailPath+id)
	equal(t, "address of one", mei.want(200, "GET", filePath+id, "").at("thumbnail"), s.url+thumbnailPath+id)
	equal(t, "nothing yet", s.count("SELECT count(*) FROM attachment_previews"), 0)

	for query, want := range map[string]image.Point{
		"": image.Pt(256, 128), "?width=1024&height=1024": image.Pt(1024, 512), "?width=5000": image.Pt(1024, 512),
		"?width=100": image.Pt(100, 50), "?height=100&width=700": image.Pt(200, 100), "?redirect=false&fallbackToDefault=false": image.Pt(256, 128),
	} {
		res, config := ada.thumb(id + query)
		equal(t, "status of "+query, res.StatusCode, 200)
		equal(t, "size of "+query, image.Pt(config.Width, config.Height), want)
	}
	equal(t, "stored once", s.count("SELECT count(*) FROM attachment_previews"), 1)

	res, _ := ada.thumb(id)
	equal(t, "type", res.Header.Get("Content-Type"), "image/jpeg")
	equal(t, "sniffing", res.Header.Get("X-Content-Type-Options"), "nosniff")
	equal(t, "caching", res.Header.Get("Cache-Control"), "private, no-cache")
	equal(t, "policy", strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox"), true)
	again, _ := ada.thumb(id, "If-None-Match", res.Header.Get("ETag"))
	equal(t, "unchanged", again.StatusCode, 304)
	for _, query := range []string{"?width=0", "?height=-1", "?width=x", "?width=", "?width=99999999999"} {
		ada.want(400, "GET", thumbnailPath+id+query, "")
	}

	// Someone outside the project learns nothing, also from a cached address.
	s.anonymous().want(401, "GET", thumbnailPath+id, "")
	hidden, _ := noam.thumb(id, "If-None-Match", res.Header.Get("ETag"))
	equal(t, "outsider", hidden.StatusCode, 404)
	equal(t, "same answer", fmt.Sprint(noam.want(404, "GET", thumbnailPath+id, "").body), fmt.Sprint(noam.want(404, "GET", thumbnailPath+"999999", "").body))

	mei.want(204, "DELETE", filePath+id, "")
	ada.want(404, "GET", thumbnailPath+id, "")
	equal(t, "deleted with the file", s.count("SELECT count(*) FROM attachment_previews"), 0)
}

func TestNoThumbnails(t *testing.T) {
	t.Parallel()
	s, ada, _, _, _ := newIssueSite(t)
	ada.want(201, "POST", issuePath, newIssueBody("Broken"))
	whole := pngFile(t, 300, 300)
	for name, c := range map[string]struct {
		content string
		listed  bool
	}{
		"half.png": {whole[:len(whole)/2], true},
		"fake.png": {"<html><script>x</script>", false},
		"a.svg":    {`<svg onload="alert(1)"/>`, false},
		"a.webp":   {"RIFF\x24\x00\x00\x00WEBPVP8 and more than that", false},
	} {
		id := ada.addFile("DEMO-1", name, c.content)
		_, listed := ada.want(200, "GET", filePath+id, "").body.(map[string]any)["thumbnail"]
		equal(t, name+": listed", listed, c.listed)
		// The second time it is known without decoding.
		for range 2 {
			ada.want(404, "GET", thumbnailPath+id, "")
		}
	}
	equal(t, "remembered", s.count("SELECT count(*) FROM attachment_previews WHERE small IS NULL"), 1)
}

func TestThumbnailOfSecuredIssue(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, noamID := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("Hidden"))
	id := mei.addFile("DEMO-1", "a.png", pngFile(t, 300, 300))
	seen, _ := mei.thumb(id)
	equal(t, "before", seen.StatusCode, 200)
	_, level := secureDemo(ada, `{"name":"Secret","members":[{"type":"user","parameter":"`+noamID+`"}]}`)
	ada.want(204, "PUT", issuePath+"/DEMO-1", `{"fields":{"security":{"id":"`+level+`"}}}`)
	now, _ := mei.thumb(id, "If-None-Match", seen.Header.Get("ETag"))
	equal(t, "after", now.StatusCode, 404)
	still, _ := ada.thumb(id)
	equal(t, "administrator", still.StatusCode, 200)
}

func TestPicturesInTexts(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	field := addField(ada, "textarea")
	for range 2 {
		mei.want(201, "POST", issuePath, newIssueBody("Broken"))
	}
	const one, two = issuePath + "/DEMO-1", issuePath + "/DEMO-2"
	id, log := mei.addFile("DEMO-1", "a.png", pngFile(t, 30, 30)), mei.addFile("DEMO-1", "a.log", "log")

	custom := func(document string) string { return `{"fields":{"` + field + `":` + document + `}}` }
	comment := func(document string) string { return `{"body":` + document + `}` }
	own := ownPicture(id, "The button")
	mei.want(204, "PUT", one, describing(own))
	mei.want(204, "PUT", one, custom(own))
	mei.want(201, "POST", one+"/comment", comment(own))
	mei.want(204, "POST", one+"/transitions", moveWith("2", addingComment(own)))
	equal(t, "kept as sent", mei.want(200, "GET", one, "").at("fields", "description", "content", 0, "content", 0, "attrs", "alt"), "The button")

	// All refusals look the same, so none says which files exist.
	const refusal = "A picture must be a PNG, JPEG or GIF file of this issue. Add the file to the issue first."
	note := addComment(mei, "DEMO-2", "Text")
	for name, document := range map[string]string{
		"other issue": own, "missing": ownPicture("999999", ""), "no picture": ownPicture(log, ""),
		"padded": ownPicture("0"+id, ""), "signed": ownPicture("+"+id, ""), "words": ownPicture("a-b-c", ""),
		"number":    withPicture(`"type":"file","id":` + id),
		"outside":   withPicture(`"type":"external","url":"https://example.com/a.png"`),
		"no type":   withPicture(`"id":"` + id + `"`),
		"nothing":   withPicture(``),
		"two names": withPicture(`"type":"file","id":"999999","ID":"` + id + `"`),
		"in a table": `{"type":"doc","version":1,"content":[{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableCell","content":[
			{"type":"mediaGroup","content":[{"type":"media","attrs":{"type":"file","id":"` + id + `"}}]}]}]}]}]}`,
		"in a line": `{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"mediaInline","attrs":{"type":"file","id":"` + id + `"}}]}]}`,
	} {
		equal(t, name+": description", mei.want(400, "PUT", two, describing(document)).at("errors", "description"), refusal)
		equal(t, name+": field", mei.want(400, "PUT", two, custom(document)).at("errors", field), refusal)
		equal(t, name+": comment", mei.want(400, "POST", two+"/comment", comment(document)).at("errors", "body"), refusal)
		equal(t, name+": edited comment", mei.want(400, "PUT", two+"/comment/"+note, comment(document)).at("errors", "body"), refusal)
		equal(t, name+": move", mei.want(400, "POST", two+"/transitions", moveWith("2", addingComment(document))).at("errors", "comment"), refusal)
		equal(t, name+": new issue", mei.want(400, "POST", issuePath, strings.Replace(newIssueBody("New"), `"summary"`, `"description":`+document+`,"summary"`, 1)).at("errors", "description"), refusal)
	}
	equal(t, "status", mei.want(200, "GET", two, "").at("fields", "status", "id"), "1")
	mei.want(404, "GET", issuePath+"/DEMO-3", "")

	// Version 2 only replaces texts.
	mei.want(204, "PUT", "/rest/api/2/issue/DEMO-1", `{"fields":{"description":"Words"}}`)
	equal(t, "text", mei.want(200, "GET", one, "").at("fields", "description", "content", 0, "type"), "paragraph")
}

func TestDeletedPicture(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("Broken"))
	const one = issuePath + "/DEMO-1"
	id := mei.addFile("DEMO-1", "a.png", pngFile(t, 30, 30))
	mei.want(204, "PUT", one, describing(ownPicture(id, "The button")))
	note := mei.want(201, "POST", one+"/comment", `{"body":`+ownPicture(id, "")+`}`).at("id").(string)
	mei.want(204, "DELETE", filePath+id, "")

	equal(t, "stays", mei.want(200, "GET", one, "").at("fields", "description", "content", 0, "content", 0, "attrs", "id"), id)
	mei.want(204, "PUT", one, describing(ownPicture(id, "The old button")))
	mei.want(200, "PUT", one+"/comment/"+note, `{"body":`+ownPicture(id, "Gone")+`}`)
	mei.want(400, "POST", one+"/comment", `{"body":`+ownPicture(id, "")+`}`)
	// Taking it out ends the exception.
	mei.want(204, "PUT", one, describing(`null`))
	mei.want(400, "PUT", one, describing(ownPicture(id, "The old button")))

	// What a client wrote before there was a check.
	old := withPicture(`"type":"external","url":"https://example.com/a.png"`)
	if _, err := s.db.Exec(t.Context(), "UPDATE issues SET description = $1", old); err != nil {
		t.Fatal(err)
	}
	mei.want(204, "PUT", one, describing(strings.Replace(old, `"url"`, `"alt":"Old","url"`, 1)))
	mei.want(400, "PUT", one, describing(strings.Replace(old, "a.png", "b.png", 1)))

	// Someone who can't add files keeps the pictures that are there.
	id = mei.addFile("DEMO-1", "b.png", pngFile(t, 30, 30))
	mei.want(204, "PUT", one, describing(ownPicture(id, "")))
	role := fmt.Sprint(ada.want(200, "POST", restPath+"/role", `{"name":"Writer"}`).at("id"))
	allow(ada, role, "BROWSE_PROJECTS", "EDIT_ISSUES")
	ada.want(204, "PUT", demoMembers+"/"+s.mei+"?role=Writer", "")
	mei.want(403, "POST", filesPath, form("c.png", "image/png", pngFile(t, 3, 3)))
	mei.want(204, "PUT", one, describing(ownPicture(id, "Described later")))
}

func TestPictureFillsRequiredField(t *testing.T) {
	t.Parallel()
	_, ada, mei, _, _ := newIssueSite(t)
	mei.want(201, "POST", issuePath, newIssueBody("Broken"))
	move := moveScreen(ada, moveField("description", true)+","+moveField("comment", true))
	picture := ownPicture(mei.addFile("DEMO-1", "a.png", pngFile(t, 30, 30)), "")
	const moves = issuePath + "/DEMO-1/transitions"
	mei.want(400, "POST", moves, moveWith(move, ""))
	mei.want(204, "POST", moves, moveWith(move, `,"fields":{"description":`+picture+`}`+addingComment(picture)))
}
