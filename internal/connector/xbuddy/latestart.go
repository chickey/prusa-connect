package xbuddy

import (
	"context"
	"log/slog"
	"time"
)

// A verb the firmware answers late: START_PRINT is answered once the printer
// has taken the start, and the firmware's connection loop sends nothing until
// then, so such a verb waits for the start deadline and the connection is not
// ended for the silence while it does. See verb.answersLate.

// DefaultStartPrintDeadline bounds how long a verb marked answersLate waits for
// its answer, START_PRINT among them. While it waits the connection is not ended
// for silence, because the firmware sends nothing, telemetry and pongs
// included, until the printer has taken the start. A Buddy printer was measured
// to take up to 94s.
const DefaultStartPrintDeadline = 120 * time.Second

// startDeadlineOf is the start deadline a session runs on. An operator who
// raised the command deadline past the start deadline gets the longer one for
// a start too.
func startDeadlineOf(configured, command time.Duration) time.Duration {
	if configured <= 0 {
		configured = DefaultStartPrintDeadline
	}

	return max(configured, command)
}

// deadlineFor is how long one command waits for its answer once it is written.
func (s *Session) deadlineFor(pending *call) time.Duration {
	if wireTable[pending.verb].answersLate {
		return s.startDeadline
	}

	return s.commandDeadline
}

// quietLength is how long a quiet window lasts: the start deadline, and the
// ordinary silence after it. The pump's own timer then always ends the wait
// first, so a printer that answers nothing is recorded as a start that was
// not answered in time, and not as a printer that went away.
func (s *Session) quietLength() time.Duration {
	return s.startDeadline + s.live.ReadDeadline
}

// openQuiet keeps the connection through silence while a verb marked
// answersLate waits for its answer. It runs before the write, so a frame the
// printer sends right after it cannot arm the read deadline back to the
// ordinary silence.
func (s *Session) openQuiet(pending *call, current *link) {
	if !wireTable[pending.verb].answersLate {
		return
	}

	if err := current.holdQuiet(time.Now().Add(s.quietLength())); err != nil {
		s.logWarn(context.Background(), "the printer's connection would not take a longer read deadline, "+
			"so it may end while the printer starts", slog.String("error", err.Error()))
	}
}

// closeQuiet ends the window openQuiet opened. A connection that is already
// gone has no deadline left to set.
func (s *Session) closeQuiet(pending *call, current *link) {
	if !wireTable[pending.verb].answersLate {
		return
	}

	select {
	case <-current.gone:
		return
	default:
	}

	s.noteLateAnswer(pending, current.quietSince(s.quietLength()))

	if err := current.endQuiet(s.live.ReadDeadline); err != nil {
		s.logWarn(context.Background(), "the printer's connection would not take its read deadline back",
			slog.String("error", err.Error()))
	}
}

// noteLateAnswer logs a verb marked answersLate that was answered after the
// command deadline every other verb gets, so an operator can see how close
// the printers come to the start deadline.
func (s *Session) noteLateAnswer(pending *call, written time.Time) {
	select {
	case <-pending.heard:
	default:
		return
	}

	if took := time.Since(written); took > s.commandDeadline {
		s.logInfo(context.Background(), "the printer answered a start late",
			slog.String("verb", pending.verb.String()),
			slog.Duration("took", took),
			slog.Duration("deadline", s.startDeadline))
	}
}
