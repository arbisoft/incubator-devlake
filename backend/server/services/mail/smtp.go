/*
Licensed to the Apache Software Foundation (ASF) under one or more
contributor license agreements.  See the NOTICE file distributed with
this work for additional information regarding copyright ownership.
The ASF licenses this file to You under the Apache License, Version 2.0
(the "License"); you may not use this file except in compliance with
the License.  You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package mail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	goerrors "errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	gomail "github.com/wneessen/go-mail"

	"github.com/apache/incubator-devlake/core/errors"
)

// smtpPermanentCode is the first SMTP reply code that means "don't retry" (RFC 5321 §4.2.1).
const smtpPermanentCode = 500

// timedOutReason is the reason kept for a session or a copy that ran out of time. The connection's own
// error then says things like "use of closed network connection", which hides why. The worker adds
// how long the send had.
const timedOutReason = "timed out"

// authNotSupported are go-mail's errors for a server that doesn't offer the SMTP_AUTH mechanism.
var authNotSupported = []error{
	gomail.ErrPlainAuthNotSupported,
	gomail.ErrLoginAuthNotSupported,
	gomail.ErrCramMD5AuthNotSupported,
	gomail.ErrXOauth2AuthNotSupported,
	gomail.ErrSCRAMSHA1AuthNotSupported,
	gomail.ErrSCRAMSHA1PLUSAuthNotSupported,
	gomail.ErrSCRAMSHA256AuthNotSupported,
	gomail.ErrSCRAMSHA256PLUSAuthNotSupported,
	gomail.ErrNoSupportedAuthDiscovered,
}

// go-mail has no sentinel errors for these two, so their whole texts are matched: a server that offers
// no AUTH at all while SMTP_AUTH is set, and one that doesn't offer STARTTLS while SMTP_SECURITY is
// starttls, whose text has the TLS policy between the prefix and the suffix.
const (
	authNotOffered    = "server does not support SMTP AUTH"
	startTLSErrPrefix = "STARTTLS mode set to: "
	startTLSErrSuffix = "but target host does not support STARTTLS"
)

// smtpAuthTypes maps SMTP_AUTH values to go-mail's auth types. AuthNone sends no AUTH command.
var smtpAuthTypes = map[string]gomail.SMTPAuthType{
	AuthPlain:   gomail.SMTPAuthPlain,
	AuthLogin:   gomail.SMTPAuthLogin,
	AuthCramMD5: gomail.SMTPAuthCramMD5,
	AuthNone:    gomail.SMTPAuthNoAuth,
}

// SMTPMailer sends email through an SMTP server with go-mail (Adapter, GOF-S1). It works with any
// provider that offers SMTP: Gmail, SendGrid, SES, Mailgun, Brevo or Office 365.
type SMTPMailer struct {
	options []gomail.Option
	host    string
	port    int
	timeout time.Duration
	dial    gomail.DialContextFunc
}

var _ Mailer = (*SMTPMailer)(nil)

// SMTPOption changes an SMTPMailer.
type SMTPOption func(*smtpSettings)

type smtpSettings struct {
	tlsConfig *tls.Config
}

// WithTLSConfig replaces the TLS settings, for example to trust a test server's certificate.
func WithTLSConfig(c *tls.Config) SMTPOption {
	return func(s *smtpSettings) { s.tlsConfig = c }
}

// NewSMTPMailer returns a driver for cfg, which ParseConfig has already validated. It does no I/O;
// each Send opens and closes its own connection.
func NewSMTPMailer(cfg SMTPConfig, opts ...SMTPOption) (*SMTPMailer, errors.Error) {
	if cfg.Host == "" {
		return nil, errors.BadInput.New("smtp mailer: host is required")
	}
	authType, ok := smtpAuthTypes[cfg.Auth]
	if !ok {
		return nil, errors.BadInput.New("smtp mailer: unknown auth type " + cfg.Auth)
	}
	settings := smtpSettings{tlsConfig: &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}}
	for _, opt := range opts {
		opt(&settings)
	}
	options := []gomail.Option{
		gomail.WithPort(cfg.Port),
		gomail.WithTimeout(cfg.Timeout),
		gomail.WithTLSConfig(settings.tlsConfig),
		gomail.WithSMTPAuth(authType),
	}
	switch cfg.Security {
	case SecurityTLS:
		options = append(options, gomail.WithSSL())
	case SecurityNone:
		options = append(options, gomail.WithTLSPolicy(gomail.NoTLS))
	default:
		options = append(options, gomail.WithTLSPolicy(gomail.TLSMandatory))
	}
	if cfg.Auth != AuthNone {
		options = append(options, gomail.WithUsername(cfg.Username), gomail.WithPassword(cfg.Password.Reveal()))
	}
	// build one client now so option errors surface at startup, not on the first send
	if _, err := gomail.NewClient(cfg.Host, options...); err != nil {
		return nil, errors.BadInput.Wrap(err, "smtp mailer: invalid settings")
	}
	// go-mail uses its own dialer only when none is given, so implicit TLS is dialed here too
	netDialer := &net.Dialer{}
	dial := netDialer.DialContext
	if cfg.Security == SecurityTLS {
		dial = (&tls.Dialer{NetDialer: netDialer, Config: settings.tlsConfig}).DialContext
	}
	return &SMTPMailer{options: options, host: cfg.Host, port: cfg.Port, timeout: cfg.Timeout, dial: dial}, nil
}

// Send delivers msg in one SMTP session and returns its Message-ID. Each recipient gets their own
// copy, addressed only to them and sharing one Message-ID, so a server that rejects one address
// doesn't stop the others: go-mail drops the whole transaction when any RCPT TO fails. When some
// copies are delivered and others aren't, Send returns the Message-ID with a Partial error that
// names the failed recipients. The connection setup as a whole and each copy as a whole are limited to
// SMTP_TIMEOUT. The whole session ends when ctx is done, with a temporary error for the copies the
// server hadn't accepted.
func (m *SMTPMailer) Send(ctx context.Context, msg *Message) (string, errors.Error) {
	copies := make([]*gomail.Msg, 0, len(msg.To))
	messageID := ""
	for _, to := range msg.To {
		gm, err := buildMsg(msg, to)
		if err != nil {
			return "", errors.Default.Wrap(Permanent(err), "build message: "+err.Error())
		}
		if messageID == "" {
			messageID = firstHeader(gm, gomail.HeaderMessageID)
		} else {
			gm.SetGenHeader(gomail.HeaderMessageID, messageID)
		}
		copies = append(copies, gm)
	}
	if len(copies) == 0 {
		return "", errors.Default.Wrap(Permanent(goerrors.New("no recipients")), "build message: no recipients")
	}
	// go-mail uses ctx for the dial only, and reads the greeting, EHLO, STARTTLS and AUTH with no deadline.
	// It sets its own deadline only in its connection check before each copy. So the deadline set at dial
	// time below covers the whole setup, and go-mail replaces it for the copies. The whole send is capped
	// by closing the connection when ctx is done, which ends whatever read or write is blocked.
	stop := make(chan struct{})
	defer close(stop)
	// a client per send keeps Send safe for concurrent use; go-mail clients hold connection state
	var conn net.Conn
	var setupDeadline time.Time
	dial := func(dialCtx context.Context, network, _ string) (net.Conn, error) {
		// go-mail joins host and port with "%s:%d", which can't be dialed for an IPv6 address
		c, err := m.dial(dialCtx, network, net.JoinHostPort(m.host, strconv.Itoa(m.port)))
		if err == nil {
			conn = c
			// a server that never greets or stalls during the setup must not hold the send until ctx ends
			setupDeadline = time.Now().Add(m.timeout)
			_ = c.SetDeadline(setupDeadline) // if it can't be set, ctx still caps the send
			// ctx, not dialCtx: go-mail cancels dialCtx as soon as the session is set up
			go closeWhenDone(ctx, c, stop)
		}
		return c, err
	}
	client, err := gomail.NewClient(m.host, append(m.options, gomail.WithDialContextFunc(dial))...)
	if err != nil {
		return "", errors.Default.Wrap(Permanent(err), "create smtp client: "+err.Error())
	}
	session, err := client.DialToSMTPClientWithContext(ctx)
	if err != nil {
		stage := "could not connect"
		// go-mail doesn't close the connection when EHLO, STARTTLS or AUTH fails, so it is closed here
		if conn != nil {
			_ = conn.Close()
			stage = "SMTP session setup failed"
		}
		return "", errors.Default.Wrap(classify(ctx, err), "send through "+m.host+": "+stage+": "+failureReason(ctx, err))
	}
	sendErr := client.SendWithSMTPClient(session, copies...)
	// QUIT is sent on its own, after the copies. Once the server has accepted every copy, a failed QUIT
	// can't undo the delivery, so its error is dropped: counting it would fail the email or send it again.
	_ = client.CloseWithSMTPClient(session)
	// go-mail's Quit leaves the connection open when QUIT fails or times out. Closing it twice is harmless.
	if conn != nil {
		_ = conn.Close()
	}
	if sendErr == nil {
		return messageID, nil
	}
	// go-mail sends RSET after each accepted copy and records a failed RSET as that copy's error, so a
	// copy counts as failed only when the server didn't accept it. Sending an accepted copy again would
	// duplicate it.
	var failed, reasons, timedOut []string
	delivered := 0
	allPermanent := true
	for i, gm := range copies {
		if gm.IsDelivered() {
			delivered++
			continue
		}
		if !gm.HasSendError() {
			continue
		}
		copyErr := gm.SendError()
		failed = append(failed, msg.To[i])
		if why := failureReason(ctx, copyErr); why == timedOutReason {
			timedOut = append(timedOut, msg.To[i])
		} else {
			reasons = append(reasons, why)
		}
		allPermanent = allPermanent && IsPermanent(classify(ctx, copyErr))
	}
	if len(timedOut) > 0 {
		// one entry for all of them, first so the history table shows it
		reasons = append([]string{timedOutReason + ", affected recipient(s): " + strings.Join(timedOut, ", ")}, reasons...)
	}
	switch {
	case delivered == len(copies):
		return messageID, nil
	case len(failed) == 0:
		// the session failed before any copy was tried: the connection check after dialing, which still
		// runs under the setup's deadline and doesn't say when that is what ended it
		why := failureReason(ctx, sendErr)
		if !time.Now().Before(setupDeadline) {
			why = timedOutReason
		}
		return "", errors.Default.Wrap(classify(ctx, sendErr), "send through "+m.host+": "+why)
	case delivered > 0:
		return messageID, errors.Default.Wrap(Partial(sendErr), fmt.Sprintf("not delivered to %d of %d recipients through %s: %s",
			len(failed), len(copies), m.host, strings.Join(reasons, "; ")))
	case allPermanent:
		return "", errors.Default.Wrap(Permanent(sendErr), "send through "+m.host+": "+strings.Join(reasons, "; "))
	default:
		return "", errors.Default.Wrap(sendErr, "send through "+m.host+": "+strings.Join(reasons, "; "))
	}
}

// failureReason is the text kept for err. A server's reply is its own reason. Without one, running out
// of time is reported as that, whether ctx's deadline closed the connection or the connection's own
// deadline passed.
func failureReason(ctx context.Context, err error) string {
	if replyCode(err) > 0 {
		return err.Error()
	}
	var netErr net.Error
	if goerrors.Is(ctx.Err(), context.DeadlineExceeded) || (goerrors.As(err, &netErr) && netErr.Timeout()) {
		return timedOutReason
	}
	return err.Error()
}

// replyCode is the SMTP reply code in err, or 0 when err isn't a server's reply.
func replyCode(err error) int {
	var sendErr *gomail.SendError
	if goerrors.As(err, &sendErr) && sendErr.ErrorCode() > 0 {
		return sendErr.ErrorCode()
	}
	var protoErr *textproto.Error
	if goerrors.As(err, &protoErr) {
		return protoErr.Code
	}
	return 0
}

// closeWhenDone closes conn if ctx is done before stop is closed. (context.AfterFunc needs Go 1.21.)
func closeWhenDone(ctx context.Context, conn io.Closer, stop <-chan struct{}) {
	select {
	case <-ctx.Done():
		_ = conn.Close() // the blocked call reports the error
	case <-stop:
	}
}

// buildMsg maps a Message to go-mail's message for one recipient: plain text first, HTML as the
// preferred alternative.
func buildMsg(msg *Message, to string) (*gomail.Msg, error) {
	gm := gomail.NewMsg()
	if err := gm.FromFormat(msg.FromName, msg.FromAddress); err != nil {
		return nil, err
	}
	if err := gm.To(to); err != nil {
		return nil, err
	}
	if msg.ReplyTo != "" {
		if err := gm.ReplyTo(msg.ReplyTo); err != nil {
			return nil, err
		}
	}
	gm.Subject(msg.Subject)
	gm.SetMessageID()
	gm.SetDate()
	gm.SetBodyString(gomail.TypeTextPlain, msg.TextBody)
	gm.AddAlternativeString(gomail.TypeTextHTML, msg.HTMLBody)
	return gm, nil
}

// classify marks errors that retrying can't fix. Cancellation, timeouts, network errors and 4xx
// replies stay temporary. 5xx replies (including failed authentication, 535) are permanent. A server's
// reply is judged by its code only, whatever its text says. Without a reply, so are permanent the
// settings the server can't meet: an SMTP_AUTH mechanism it doesn't offer, STARTTLS it doesn't offer,
// implicit TLS on a plain port, or a certificate that doesn't verify.
func classify(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	// go-mail's IsTemp is false for network failures too, so only a 5xx reply code counts as permanent
	if code := replyCode(err); code > 0 {
		if code >= smtpPermanentCode {
			return Permanent(err)
		}
		return err
	}
	for _, notSupported := range authNotSupported {
		if goerrors.Is(err, notSupported) {
			return Permanent(err)
		}
	}
	if lacksAuthOrStartTLS(err) {
		return Permanent(err)
	}
	var recordErr tls.RecordHeaderError
	var verifyErr *tls.CertificateVerificationError
	var authorityErr x509.UnknownAuthorityError
	var hostnameErr x509.HostnameError
	var invalidErr x509.CertificateInvalidError
	if goerrors.As(err, &recordErr) || goerrors.As(err, &verifyErr) || goerrors.As(err, &authorityErr) ||
		goerrors.As(err, &hostnameErr) || goerrors.As(err, &invalidErr) {
		return Permanent(err)
	}
	return err
}

// lacksAuthOrStartTLS reports whether err, or anything it wraps or joins, is go-mail's own error for a
// server that offers no AUTH or no STARTTLS. Each error's text must be that error, not just contain it.
func lacksAuthOrStartTLS(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	if text == authNotOffered || (strings.HasPrefix(text, startTLSErrPrefix) && strings.HasSuffix(text, startTLSErrSuffix)) {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, one := range joined.Unwrap() {
			if lacksAuthOrStartTLS(one) {
				return true
			}
		}
		return false
	}
	return lacksAuthOrStartTLS(goerrors.Unwrap(err))
}

func firstHeader(gm *gomail.Msg, h gomail.Header) string {
	if values := gm.GetGenHeader(h); len(values) > 0 {
		return values[0]
	}
	return ""
}
