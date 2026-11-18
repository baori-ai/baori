package vendortest

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
)

type imapSession struct {
	m       *Mail
	conn    net.Conn
	reader  *bufio.Reader
	secure  bool
	script  MailScript
	stopped bool
}

type imapVerb func(s *imapSession, tag, rest string)

func imapVerbs() map[string]imapVerb {
	return map[string]imapVerb{
		"CAPABILITY":   (*imapSession).capability,
		"STARTTLS":     (*imapSession).starttls,
		"LOGIN":        (*imapSession).login,
		"AUTHENTICATE": (*imapSession).authenticate,
		"EXAMINE":      func(s *imapSession, tag, _ string) { s.write("* 2 EXISTS", tag+" OK [READ-ONLY] examined") },
		"UID":          (*imapSession).uid,
		"LOGOUT":       func(s *imapSession, tag, _ string) { s.write("* BYE", tag+" OK bye"); s.stopped = true },
	}
}

func (m *Mail) serveIMAP(conn net.Conn) {
	s := &imapSession{m: m, conn: conn, script: m.current()}
	if s.script.IMAP == MailImplicit {
		secured, ok := m.secure(conn)
		if !ok {
			return
		}
		s.conn, s.secure = secured, true
	}
	s.reader = bufio.NewReader(s.conn)
	s.write("* OK fixture IMAP4rev1 ready")
	for !s.stopped {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return
		}
		tag, command, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
		verb, rest, _ := strings.Cut(command, " ")
		verb = strings.ToUpper(verb)
		if verb != "LOGIN" && verb != "AUTHENTICATE" {
			s.m.record(func(m *Mail) { m.commands = append(m.commands, command) })
		}
		handle, ok := imapVerbs()[verb]
		if !ok {
			s.flag(verb, "*")
			s.write(tag + " OK done")
			continue
		}
		handle(s, tag, rest)
	}
}

func (s *imapSession) write(lines ...string) {
	for _, line := range lines {
		_, _ = io.WriteString(s.conn, line+"\r\n")
	}
}

func (s *imapSession) flag(verb, uid string) {
	if verb == "STORE" || verb == "SELECT" || verb == "FETCH" {
		s.m.record(func(m *Mail) { m.flagged = append(m.flagged, uid) })
	}
}

func (s *imapSession) capability(tag, _ string) {
	words := "* CAPABILITY IMAP4rev1 AUTH=PLAIN AUTH=XOAUTH2 SASL-IR"
	if !s.secure && s.script.IMAP == MailStartTLS && !s.script.NoStartTLS {
		words += " STARTTLS LOGINDISABLED"
	}
	s.write(words, tag+" OK listed")
}

func (s *imapSession) starttls(tag, _ string) {
	if s.script.FailStartTLS {
		s.write(tag + " NO TLS not available")
		return
	}
	s.write(tag + " OK begin TLS")
	secured, ok := s.m.secure(s.conn)
	if !ok {
		s.stopped = true
		return
	}
	s.conn, s.secure, s.reader = secured, true, bufio.NewReader(secured)
}

func (s *imapSession) login(tag, rest string) {
	fields := strings.Split(rest, `"`)
	auth := Auth{Protocol: "imap", TLS: s.secure}
	if len(fields) >= 4 {
		auth.Username, auth.Password = fields[1], fields[3]
	}
	s.m.record(func(m *Mail) { m.auths = append(m.auths, auth) })
	if s.script.RefuseSignIn {
		s.write(tag + " NO [AUTHENTICATIONFAILED] invalid credentials")
		return
	}
	s.write(tag + " OK signed in")
}

func (s *imapSession) uid(tag, rest string) {
	verb, args, _ := strings.Cut(rest, " ")
	s.m.mu.Lock()
	stored := append([][2]string(nil), s.m.mailbox...)
	s.m.mu.Unlock()
	if strings.EqualFold(verb, "SEARCH") {
		uids := make([]string, 0, len(stored))
		for _, message := range stored {
			uids = append(uids, message[0])
		}
		if s.script.SearchAnswer != "" {
			uids = []string{s.script.SearchAnswer}
		}
		s.write(strings.TrimSpace("* SEARCH "+strings.Join(uids, " ")), tag+" OK searched")
		return
	}
	set, items, _ := strings.Cut(args, " ")
	wanted := strings.Split(set, ",")
	for at, message := range stored {
		if !slices.Contains(wanted, message[0]) {
			continue
		}
		if !strings.Contains(strings.ToUpper(items), "BODY.PEEK[]") {
			s.flag("FETCH", message[0])
		}
		_, _ = fmt.Fprintf(s.conn, "* %d FETCH (UID %s BODY[] {%d}\r\n%s)\r\n", at+1, message[0], len(message[1]),
			message[1])
	}
	s.write(tag + " OK fetched")
}
