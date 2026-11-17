package vendortest

import (
	"encoding/base64"
	"io"
	"net"
	"net/textproto"
	"strings"
)

type smtpSession struct {
	m       *Mail
	conn    net.Conn
	text    *textproto.Conn
	secure  bool
	script  MailScript
	from    string
	to      []string
	stopped bool
}

type smtpVerb func(s *smtpSession, rest string)

func smtpVerbs() map[string]smtpVerb {
	return map[string]smtpVerb{
		"EHLO":     (*smtpSession).ehlo,
		"STARTTLS": (*smtpSession).starttls,
		"AUTH":     (*smtpSession).auth,
		"MAIL":     func(s *smtpSession, rest string) { s.from = rest; s.reply("250 2.1.0 ok") },
		"RCPT":     func(s *smtpSession, rest string) { s.to = append(s.to, rest); s.reply("250 2.1.5 ok") },
		"DATA":     (*smtpSession).data,
		"QUIT":     func(s *smtpSession, _ string) { s.reply("221 2.0.0 bye"); s.stopped = true },
	}
}

func (m *Mail) serveSMTP(conn net.Conn) {
	s := &smtpSession{m: m, conn: conn, script: m.current()}
	if s.script.SMTP == MailImplicit {
		secured, ok := m.secure(conn)
		if !ok {
			return
		}
		s.conn, s.secure = secured, true
	}
	s.text = textproto.NewConn(s.conn)
	s.reply("220 fixture ESMTP ready")
	for !s.stopped {
		line, err := s.text.ReadLine()
		if err != nil {
			return
		}
		verb, rest, _ := strings.Cut(line, " ")
		handle, ok := smtpVerbs()[strings.ToUpper(verb)]
		if !ok {
			s.reply("502 5.5.2 not known")
			continue
		}
		handle(s, rest)
	}
}

func (s *smtpSession) reply(line string) {
	_ = s.text.PrintfLine("%s", line)
}

func (s *smtpSession) ehlo(string) {
	lines := []string{"250-fixture"}
	if !s.secure && s.script.SMTP == MailStartTLS && !s.script.NoStartTLS {
		lines = append(lines, "250-STARTTLS")
	}
	if s.secure {
		lines = append(lines, "250-AUTH PLAIN XOAUTH2")
	}
	lines = append(lines, "250 8BITMIME")
	for _, line := range lines {
		s.reply(line)
	}
}

func (s *smtpSession) starttls(string) {
	if s.script.FailStartTLS {
		s.reply("454 4.7.0 TLS not available")
		return
	}
	s.reply("220 2.0.0 go ahead")
	secured, ok := s.m.secure(s.conn)
	if !ok {
		s.stopped = true
		return
	}
	s.conn, s.secure, s.text = secured, true, textproto.NewConn(secured)
}

func (s *smtpSession) auth(rest string) {
	mechanism, encoded, _ := strings.Cut(rest, " ")
	if strings.EqualFold(mechanism, xoauthMechanism) {
		s.xoauth(encoded)
		return
	}
	decoded, _ := base64.StdEncoding.DecodeString(encoded)
	parts := strings.Split(string(decoded), "\x00")
	auth := Auth{Protocol: "smtp", TLS: s.secure}
	if len(parts) == 3 {
		auth.Username, auth.Password = parts[1], parts[2]
	}
	s.m.record(func(m *Mail) { m.auths = append(m.auths, auth) })
	if s.script.RefuseSignIn {
		s.reply("535 5.7.8 Authentication credentials invalid")
		return
	}
	s.reply("235 2.7.0 Authentication successful")
}

func (s *smtpSession) data(string) {
	s.reply("354 end with a dot")
	body, err := io.ReadAll(s.text.DotReader())
	if err != nil {
		s.stopped = true
		return
	}
	delivery := Delivery{From: s.from, To: s.to, Data: string(body)}
	s.m.record(func(m *Mail) { m.deliveries = append(m.deliveries, delivery) })
	if s.script.LoseData {
		s.stopped = true
		return
	}
	if s.script.DataReply != "" {
		s.reply(s.script.DataReply)
		return
	}
	s.reply("250 2.0.0 queued")
}
