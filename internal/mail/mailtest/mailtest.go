// Package mailtest is a small SMTP server for tests.
package mailtest

import (
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Message is what the server got.
type Message struct{ From, To, Data string }

// Server accepts every message until Answer says otherwise.
type Server struct {
	Addr string

	mu        sync.Mutex
	messages  []Message
	answers   map[string]string
	authUser  string
	authCodes []string
}

// OAuth makes the server offer OAUTHBEARER and accept these access tokens for
// one mailbox, as RFC 7628 describes.
func (s *Server) OAuth(user string, tokens ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authUser, s.authCodes = user, tokens
}

func (s *Server) oauth() (user string, tokens []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authUser, s.authCodes
}

// New starts a server that ends with the test.
func New(t *testing.T) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Addr: ln.Addr().String(), answers: map[string]string{}}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

// Messages returns what arrived so far.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.messages)
}

// Read returns a message's header and its text and HTML.
func Read(t *testing.T, raw string) (header mail.Header, text, page string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	parts, bodies := multipart.NewReader(m.Body, params["boundary"]), []string{}
	for {
		p, err := parts.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(quotedprintable.NewReader(p))
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, strings.ReplaceAll(string(body), "\r\n", "\n"))
	}
	if len(bodies) != 2 {
		t.Fatalf("%d parts, want text and HTML", len(bodies))
	}
	return m.Header, bodies[0], bodies[1]
}

// Answer changes the answer to a command, such as RCPT, or to the end of a
// message, which is a dot. An empty answer hangs up, and "ok" is the usual one.
func (s *Server) Answer(command, answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if answer == "ok" {
		delete(s.answers, command)
	} else {
		s.answers[command] = answer
	}
}

// auth answers AUTH OAUTHBEARER with the token that OAuth named. A wrong
// token gets RFC 7628's error challenge first, then the refusal.
func (s *Server) auth(args string, conn *textproto.Conn) bool {
	user, tokens := s.oauth()
	mech, given, _ := strings.Cut(strings.TrimSpace(args), " ")
	if !strings.EqualFold(mech, "OAUTHBEARER") {
		return conn.PrintfLine("504 5.5.4 Unrecognized authentication type") == nil
	}
	if strings.TrimSpace(given) == "" {
		if conn.PrintfLine("334 ") != nil {
			return false
		}
		line, err := conn.ReadLine()
		if err != nil {
			return false
		}
		given = line
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(given))
	if err == nil && accepts(raw, user, tokens) {
		return conn.PrintfLine("235 2.7.0 Authentication successful") == nil
	}
	challenge := base64.StdEncoding.EncodeToString([]byte("invalid_token\x01"))
	if conn.PrintfLine("334 %s", challenge) != nil {
		return false
	}
	// The client's answer to the challenge: a single \x01 (RFC 7628, 3.2.2).
	if _, err := conn.ReadLine(); err != nil {
		return false
	}
	return conn.PrintfLine("535 5.7.8 Authentication failed") == nil
}

// accepts checks the client's first message: a gs2 header naming the mailbox,
// then kvpairs, one of which must be a token the server accepts.
func accepts(raw []byte, user string, tokens []string) bool {
	header, rest, ok := strings.Cut(string(raw), "\x01")
	if !ok || header != "n,a="+user+"," {
		return false
	}
	for _, pair := range strings.Split(rest, "\x01") {
		if token, found := strings.CutPrefix(pair, "auth=Bearer "); found && slices.Contains(tokens, token) {
			return true
		}
	}
	return false
}

func (s *Server) serve(raw net.Conn) {
	conn := textproto.NewConn(raw)
	defer func() { _ = conn.Close() }()
	var m Message
	reply := func(command, usual string) bool {
		s.mu.Lock()
		answer, changed := s.answers[command]
		if !changed {
			answer = usual
		}
		if command == "." && answer != "" && answer[0] == '2' {
			s.messages = append(s.messages, m)
		}
		s.mu.Unlock()
		return answer != "" && conn.PrintfLine("%s", answer) == nil
	}
	address := func(line string) string {
		_, rest, _ := strings.Cut(line, "<")
		inside, _, _ := strings.Cut(rest, ">")
		return inside
	}
	if !reply("connect", "220 ready") {
		return
	}
	for {
		line, err := conn.ReadLine()
		if err != nil {
			return
		}
		command, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		command = strings.ToUpper(command)
		if command == "AUTH" {
			if !s.auth(rest, conn) {
				return
			}
			continue
		}
		usual := "250 ok"
		switch command {
		case "MAIL":
			m = Message{From: address(line)}
		case "RCPT":
			m.To = address(line)
		case "DATA":
			usual = "354 go on"
		case "QUIT":
			usual = "221 bye"
		case "EHLO":
			if user, _ := s.oauth(); user != "" {
				usual = "250-localhost\r\n250 AUTH OAUTHBEARER"
			}
		}
		if !reply(command, usual) || command == "QUIT" {
			return
		}
		s.mu.Lock()
		_, refused := s.answers[command]
		s.mu.Unlock()
		if command == "DATA" && !refused {
			lines, err := conn.ReadDotLines()
			if err != nil {
				return
			}
			m.Data = strings.Join(lines, "\r\n") + "\r\n"
			if !reply(".", "250 taken") {
				return
			}
		}
	}
}
