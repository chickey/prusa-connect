package xbuddy

import (
	"regexp"
	"strconv"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// envelopeTail is more than the longest answerEnvelope. Only that many bytes at
// the end of a frame are searched for it.
const envelopeTail = 128

// answerEnvelope is how a Buddy event frame ends: the command id, a transfer id
// when there is one, and the event name, after everything else in the frame
// (src/connect/render.cpp). Nothing a printer copies from a file comes after it.
var answerEnvelope = regexp.MustCompile(
	`[{,]"command_id":([0-9]{1,10})(?:,"transfer_id":[0-9]{1,10})?,"event":"([A-Z_]{1,32})"}$`)

// unreadableAnswer reads the command id and event name off the end of a frame
// that is not valid JSON. found is false unless the frame ends with the
// envelope a Buddy printer writes.
func unreadableAnswer(data []byte) (id uint32, event string, found bool) {
	match := answerEnvelope.FindSubmatch(data[max(0, len(data)-envelopeTail):])
	if match == nil {
		return 0, "", false
	}

	parsed, err := strconv.ParseUint(string(match[1]), 10, 32)
	if err != nil {
		return 0, "", false
	}

	return uint32(parsed), string(match[2]), true
}

// answerUnreadable fails the command an unreadable frame answers. The printer
// has answered it, and what it said is lost, so the command ends now rather than
// holding the queue until the command deadline. An ACCEPTED is not the answer,
// so it leaves the command waiting for the event after it.
func (s *Session) answerUnreadable(id uint32, name string, cause error) {
	if name == eventAccepted {
		return
	}

	s.settleAnswer(id, name, func(pending *call) outcome {
		return outcome{err: connectorapi.CommandUnanswered.
			New("the printer answered " + pending.verb.String() + " with a frame this dialect cannot read").
			Wrap(cause).
			With(fault.StringParam("verb", pending.verb.String()))}
	})
}
