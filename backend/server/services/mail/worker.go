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
	cryptorand "crypto/rand"
	"encoding/hex"
	goerrors "errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/models"
)

const (
	defaultPollInterval = 30 * time.Second // picks up rows left by a restart or a missed wake-up
	defaultBatchSize    = 20               // rows sent per wake-up before the worker checks again
	setupSlots          = 3                // SMTP_TIMEOUTs a send gets for the dial, the connection setup and QUIT
	copySlots           = 2                // SMTP_TIMEOUTs a send gets for each recipient's copy
	backoffBase         = time.Minute      // wait before the first retry
	backoffCap          = 30 * time.Minute // longest wait between retries
	backoffJitter       = 0.2              // ±20% so retries don't line up with the poll ticks
	maxErrorMessageLen  = 2000             // keeps a provider's long reply from bloating the row
	claimLeaseMargin    = time.Minute      // a claim outlives the send timeout by this much
	claimTokenBytes     = 16
	outcomeSaveTries    = 3               // tries to record a send's outcome before giving up
	outcomeSaveWait     = 2 * time.Second // wait between those tries
)

// queueStore is what the worker needs from the history table.
type queueStore interface {
	DueQueued(now time.Time, limit int) ([]*models.EmailHistory, errors.Error)
	Claim(row *models.EmailHistory, token string, now, leaseUntil time.Time) (bool, errors.Error)
	Save(row *models.EmailHistory) errors.Error
}

// ClaimTokens returns a new token for each claim a worker makes. Two claims must never get the same token.
type ClaimTokens func() (string, error)

// RandomClaimTokens returns a random hex token from crypto/rand, the default ClaimTokens.
func RandomClaimTokens() (string, error) {
	b := make([]byte, claimTokenBytes)
	if _, err := cryptorand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Backoff returns how long to wait after the given failed attempt (1 for the first).
type Backoff func(attempt int) time.Duration

// ExponentialBackoff doubles backoffBase per attempt up to backoffCap, with ±20% jitter from rnd,
// which returns a value in [0, 1).
func ExponentialBackoff(rnd func() float64) Backoff {
	return func(attempt int) time.Duration {
		wait := backoffBase
		for i := 1; i < attempt && wait < backoffCap; i++ {
			wait *= 2
		}
		if wait > backoffCap {
			wait = backoffCap
		}
		factor := 1 + backoffJitter*(2*rnd()-1)
		return time.Duration(float64(wait) * factor)
	}
}

// Worker sends QUEUED rows one at a time and records the outcome. The row is the retry state:
// attempts, next_attempt_at and status live in the database, so a restart resumes where it stopped.
// Several workers may share a database: each claims a row before sending it, so only one sends it.
type Worker struct {
	store        queueStore
	mailer       Mailer
	logger       log.Logger
	fromName     string
	replyTo      string
	maxAttempts  int
	smtpTimeout  time.Duration
	now          func() time.Time
	backoff      Backoff
	ready        func() bool
	claimTokens  ClaimTokens
	pollInterval time.Duration
	batchSize    int
	wake         chan struct{}
	sleep        func(time.Duration)
}

var _ notifier = (*Worker)(nil)

// WorkerOption changes a Worker.
type WorkerOption func(*Worker)

// WithWorkerClock replaces the clock; tests pass a fixed time.
func WithWorkerClock(now func() time.Time) WorkerOption { return func(w *Worker) { w.now = now } }

// WithBackoff replaces the retry wait (Strategy, GOF-B1).
func WithBackoff(b Backoff) WorkerOption { return func(w *Worker) { w.backoff = b } }

// WithReadiness makes the worker wait until ready returns true, for example until migrations ran.
func WithReadiness(ready func() bool) WorkerOption { return func(w *Worker) { w.ready = ready } }

// WithSleep replaces the wait between tries to save a send's outcome; tests pass a no-op.
func WithSleep(sleep func(time.Duration)) WorkerOption { return func(w *Worker) { w.sleep = sleep } }

// WithClaimTokens replaces how claim tokens are made; tests pass fixed tokens.
func WithClaimTokens(tokens ClaimTokens) WorkerOption {
	return func(w *Worker) { w.claimTokens = tokens }
}

// WithPollInterval changes how often the worker looks for due rows without being woken.
func WithPollInterval(d time.Duration) WorkerOption { return func(w *Worker) { w.pollInterval = d } }

// NewWorker returns a worker that sends through mailer with cfg's sender details and retry limit.
// store, mailer and logger must not be nil. It starts nothing; call Run.
func NewWorker(store queueStore, mailer Mailer, cfg Config, logger log.Logger, opts ...WorkerOption) (*Worker, errors.Error) {
	if store == nil || mailer == nil || logger == nil {
		return nil, errors.Default.New("mail worker: nil dependency")
	}
	w := &Worker{
		store:        store,
		mailer:       mailer,
		logger:       logger,
		fromName:     cfg.FromName,
		replyTo:      cfg.ReplyTo,
		maxAttempts:  cfg.MaxRetries + 1,
		smtpTimeout:  cfg.SMTP.Timeout,
		now:          time.Now,
		backoff:      ExponentialBackoff(rand.Float64), // jitter only; not security sensitive
		ready:        func() bool { return true },
		claimTokens:  RandomClaimTokens,
		pollInterval: defaultPollInterval,
		batchSize:    defaultBatchSize,
		wake:         make(chan struct{}, 1),
		sleep:        time.Sleep,
	}
	for _, opt := range opts {
		opt(w)
	}
	if w.smtpTimeout <= 0 {
		w.smtpTimeout = defaultTimeout
	}
	return w, nil
}

// Notify wakes the worker without blocking. Wake-ups while it is busy collapse into one.
func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run sends due rows until ctx is cancelled. It blocks, so start it in a goroutine owned by the
// caller, which stops it by cancelling ctx. Rows QUEUED before a restart are sent on the first pass.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()
	w.logger.Info("mail worker started maxAttempts=%d", w.maxAttempts)
	for {
		if w.ready() && w.drain(ctx) {
			w.Notify() // a full batch: there may be more due rows
		}
		select {
		case <-ctx.Done():
			w.logger.Info("mail worker stopped")
			return
		case <-ticker.C:
		case <-w.wake:
		}
	}
}

// drain sends one batch of due rows. It reports whether the batch was full and every row was
// recorded, which means more rows may be due now.
func (w *Worker) drain(ctx context.Context) bool {
	rows, err := w.store.DueQueued(w.now().UTC(), w.batchSize)
	if err != nil {
		w.logger.Warn(err, "mail worker: list queued emails")
		return false
	}
	recorded := 0
	for _, row := range rows {
		if ctx.Err() != nil {
			return false
		}
		if err := w.process(ctx, row); err != nil {
			w.logger.Error(err, "mail worker: record email outcome id=%d", row.ID)
			continue
		}
		recorded++
	}
	return len(rows) == w.batchSize && recorded == len(rows)
}

// sendBudget is how long one send to this many recipients may take. The driver limits the dial, the
// setup and each copy to SMTP_TIMEOUT, so the budget is above what a send that keeps making progress
// can use. It has no upper limit, because a limit would cut off a long recipient list part way.
func (w *Worker) sendBudget(recipients int) time.Duration {
	return w.smtpTimeout * time.Duration(setupSlots+copySlots*recipients)
}

// process makes one attempt to send row and saves the outcome. It first claims the row, which counts
// the attempt and holds the row until the send has timed out, so no other worker sends it meanwhile.
// A row whose attempts are already used up is failed without sending, so a crash mid-send can't make
// the worker retry forever, and a lowered MAIL_MAX_RETRIES takes effect on rows already waiting.
func (w *Worker) process(ctx context.Context, row *models.EmailHistory) errors.Error {
	if row.Attempts >= w.maxAttempts {
		return w.failAttemptsUsed(row)
	}
	token, tokenErr := w.claimTokens()
	if tokenErr != nil {
		// without a token the claim can't be told apart from another worker's, so the row waits for the next pass
		return errors.Default.Wrap(tokenErr, fmt.Sprintf("make a claim token for email id=%d", row.ID))
	}
	msg := w.message(row)
	budget := w.sendBudget(len(msg.To))
	now := w.now().UTC()
	claimed, err := w.store.Claim(row, token, now, now.Add(budget+claimLeaseMargin))
	if err != nil {
		return err
	}
	if !claimed {
		w.logger.Debug("mail worker: another worker claimed email id=%d", row.ID)
		return nil
	}
	// A send that times out or loses its connection after the message's last line was written is
	// retried like any temporary error, although the server may have accepted the message: the driver
	// can't tell, and retrying can send the email twice. Delivery is at least once, never at most once.
	sendCtx, cancel := context.WithTimeout(ctx, budget)
	messageID, sendErr := w.mailer.Send(sendCtx, msg)
	// a shutdown cancels ctx, so only the budget running out counts as a timeout
	budgetSpent := ctx.Err() == nil && goerrors.Is(sendCtx.Err(), context.DeadlineExceeded)
	cancel()
	if sendErr != nil && !IsPartial(sendErr) && ctx.Err() != nil {
		// shutting down: leave the row QUEUED for the next start, without spending an attempt
		row.Attempts--
	}
	o := decide(row.Attempts, w.maxAttempts, sendErr, ctx.Err() != nil, w.now().UTC(), w.backoff)
	if budgetSpent && sendErr != nil {
		o.errorMessage = timeoutText(sendErr, budget)
	}
	apply(row, o, messageID)
	if err := w.saveOutcome(row); err != nil {
		return err
	}
	w.logOutcome(row, sendErr)
	return nil
}

// saveOutcome records a send's result, trying a few times so a short database outage doesn't lose it.
// The claim's lease keeps the row from being sent again while these tries run. If every try fails,
// the row stays QUEUED and is sent again once the lease ends, within the attempt limit, even when
// this send succeeded. So a database outage longer than these tries can send an email twice without
// the process stopping, the same as a crash between the send and the save.
func (w *Worker) saveOutcome(row *models.EmailHistory) errors.Error {
	var err errors.Error
	for try := 1; try <= outcomeSaveTries; try++ {
		if err = w.store.Save(row); err == nil {
			return nil
		}
		if try < outcomeSaveTries {
			w.logger.Warn(err, "mail worker: save email outcome id=%d try=%d; trying again", row.ID, try)
			w.sleep(outcomeSaveWait)
		}
	}
	return err
}

// attemptsUsedMessage is the reason kept on a QUEUED row that has no attempts left. Either its last attempt was
// interrupted before the result was saved, or MAIL_MAX_RETRIES was lowered while it waited for a retry. The row
// doesn't say which, so the message names both. In the first case the email may have been delivered, and the
// message says so, because the row is marked FAILED either way.
const attemptsUsedMessage = "no attempts left (MAIL_MAX_RETRIES): the last attempt was interrupted before its result " +
	"was saved, so the email may have been delivered, or the retry limit was lowered; not sent again"

// failAttemptsUsed marks a row FAILED without sending. It is reached when the process stopped during the
// last allowed attempt, or its outcome couldn't be saved, so the email may or may not have been delivered,
// or when MAIL_MAX_RETRIES was lowered below the attempts a waiting row already made. Nothing on the row
// records whether the server accepted the email, so FAILED here means "not confirmed", not "not delivered".
func (w *Worker) failAttemptsUsed(row *models.EmailHistory) errors.Error {
	msg := attemptsUsedMessage
	row.Status = models.EmailStatusFailed
	row.NextAttemptAt = nil
	row.ErrorMessage = &msg
	row.UpdatedAt = w.now().UTC()
	if err := w.store.Save(row); err != nil {
		return err
	}
	w.logger.Error(nil, "mail failed id=%d template=%s attempts=%d maxAttempts=%d: no attempts left", row.ID, row.Template, row.Attempts, w.maxAttempts)
	return nil
}

func (w *Worker) message(row *models.EmailHistory) *Message {
	return &Message{
		FromAddress: row.Sender,
		FromName:    w.fromName,
		ReplyTo:     w.replyTo,
		To:          strings.Split(row.Recipients, ","),
		Subject:     row.Subject,
		HTMLBody:    row.Content,
		TextBody:    row.TextContent,
	}
}

func (w *Worker) logOutcome(row *models.EmailHistory, sendErr error) {
	switch row.Status {
	case models.EmailStatusSent:
		if sendErr != nil {
			w.logger.Warn(sendErr, "mail sent to some recipients only id=%d template=%s attempts=%d", row.ID, row.Template, row.Attempts)
			return
		}
		w.logger.Info("mail sent id=%d template=%s attempts=%d", row.ID, row.Template, row.Attempts)
	case models.EmailStatusFailed:
		w.logger.Error(sendErr, "mail failed id=%d template=%s attempts=%d", row.ID, row.Template, row.Attempts)
	default:
		if sendErr != nil {
			w.logger.Warn(sendErr, "mail send will be retried id=%d attempts=%d", row.ID, row.Attempts)
		}
	}
}

// outcome is what to record after one attempt.
type outcome struct {
	status        string
	sentOn        *time.Time
	nextAttemptAt *time.Time
	errorMessage  *string
}

// decide turns one attempt's result into the row's next state. It does no I/O.
//   - success: SENT now;
//   - delivered to some recipients only: SENT now, with the error naming the others;
//   - shutting down: stays QUEUED, due again at once;
//   - permanent error, or attempts used up: FAILED with the error;
//   - otherwise: stays QUEUED until now + backoff(attempts), with the error kept for the screen.
func decide(attempts, maxAttempts int, sendErr error, shuttingDown bool, now time.Time, backoff Backoff) outcome {
	if sendErr == nil {
		return outcome{status: models.EmailStatusSent, sentOn: &now}
	}
	msg := errorText(sendErr)
	if IsPartial(sendErr) {
		// some recipients got it: sending again would duplicate theirs, so keep the reason for the rest
		return outcome{status: models.EmailStatusSent, sentOn: &now, errorMessage: msg}
	}
	if shuttingDown {
		return outcome{status: models.EmailStatusQueued, errorMessage: msg}
	}
	if IsPermanent(sendErr) || attempts >= maxAttempts {
		return outcome{status: models.EmailStatusFailed, errorMessage: msg}
	}
	next := now.Add(backoff(attempts))
	return outcome{status: models.EmailStatusQueued, nextAttemptAt: &next, errorMessage: msg}
}

func apply(row *models.EmailHistory, o outcome, messageID string) {
	row.Status = o.status
	row.SentOn = o.sentOn
	row.NextAttemptAt = o.nextAttemptAt
	row.ErrorMessage = o.errorMessage
	if o.status == models.EmailStatusSent {
		row.ProviderMessageId = optional(messageID)
	}
	if o.sentOn != nil {
		row.UpdatedAt = *o.sentOn
	}
}

// timeoutText is errorText for a send that used up its budget: it says how long the send had, after the
// driver's "timed out" when there is one.
func timeoutText(err error, budget time.Duration) *string {
	after := ": " + timedOutReason + " after " + budget.String()
	msg := fullErrorText(err)
	if strings.Contains(msg, ": "+timedOutReason) {
		msg = strings.Replace(msg, ": "+timedOutReason, after, 1)
	} else {
		msg += after
	}
	return truncateErrorText(msg)
}

// errorText is the readable reason kept on the row.
func errorText(err error) *string {
	return truncateErrorText(fullErrorText(err))
}

// fullErrorText is the project error's own messages, without the debug chain that Error() renders for
// logs.
func fullErrorText(err error) string {
	msg := err.Error()
	if lakeErr := errors.AsLakeErrorType(err); lakeErr != nil {
		if formatted := lakeErr.Messages().Format(); formatted != "" {
			msg = formatted
		}
	}
	return msg
}

func truncateErrorText(msg string) *string {
	if runes := []rune(msg); len(runes) > maxErrorMessageLen {
		msg = string(runes[:maxErrorMessageLen])
	}
	return &msg
}
