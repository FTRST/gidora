package server

import (
	"testing"
)

const emailPath = "/rest/gidora/1/email"

func TestCommentTextSetting(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	ada, mei := s.signIn("ada@example.com"), s.signIn("mei@example.com")
	const on = `{"commentText":true}`
	// Off at first, and there without a mail server.
	usual := ada.want(200, "GET", emailPath, "")
	equal(t, "server", usual.at("server"), "")
	equal(t, "at first", usual.at("commentText"), false)

	s.anonymous().want(401, "PUT", emailPath, on)
	mei.want(403, "GET", emailPath, "")
	mei.want(403, "PUT", emailPath, on)
	token := ada.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
	s.withToken("ada@example.com", token).want(403, "PUT", emailPath, on)
	for _, body := range []string{``, `null`, `{}`, `[]`, `true`, `{"commentText":null}`, `{"commentText":"yes"}`, `{"commentText":1}`, on + `{}`, `{"commentText":`} {
		ada.want(400, "PUT", emailPath, body)
	}
	equal(t, "still off", ada.want(200, "GET", emailPath, "").at("commentText"), false)

	ada.want(204, "PUT", emailPath, on)
	equal(t, "on", ada.want(200, "GET", emailPath, "").at("commentText"), true)
	smtp, _ := withMail(s)
	shown := ada.want(200, "GET", emailPath, "")
	equal(t, "server", shown.at("server"), smtp.Addr)
	equal(t, "with a mail server", shown.at("commentText"), true)
	ada.want(204, "PUT", emailPath, `{"commentText":false}`)
	equal(t, "off again", ada.want(200, "GET", emailPath, "").at("commentText"), false)
}
