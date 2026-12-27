// Package mailtest is a small SMTP server for tests.
package mailtest

import (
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

	mu       sync.Mutex
	messages []Message
	answers  map[string]string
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
		command, _, _ := strings.Cut(strings.ToUpper(line), " ")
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
