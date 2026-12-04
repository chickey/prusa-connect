package xbuddy_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prusa3d/prusa-connect/internal/connector/xbuddy"
	"github.com/prusa3d/prusa-connect/internal/printer/capability"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// slowStart is how long the simulated firmware takes to answer START_PRINT in
// these cases. It is past the 60s every other command waits and past the 60s
// of silence that ends a connection, and inside what a Buddy printer was measured
// to take: 9s to 94s.
const slowStart = 75 * time.Second

// startPrint asks for a print of a file the simulated printer's default tree
// holds.
func startPrint(ctx context.Context, session *capability.Session) (connectorapi.Result, error) {
	return session.Do(ctx, connectorapi.Command{
		Verb: xbuddy.VerbStartPrint, Args: map[string]string{"path": "tangle.bgcode"},
	})
}

// startConnected starts a rig whose printer has a receive buffer, as a real
// one does, and waits until the storage request every new connection makes
// has been answered, so the pump is free.
func startConnected(t *testing.T, opts ...rigOption) (*rig, *capability.Session) {
	t.Helper()

	rig := start(t, "COREONE", withAutoRegistration, append([]rigOption{withReceiveBuffer}, opts...)...)
	session := rig.connect(t)

	time.Sleep(2 * time.Second)
	synctest.Wait()

	return rig, session
}

// Buddy firmware answers START_PRINT only once it has taken the start, and its
// connection loop sends nothing while it waits: no telemetry, and no answer to
// a ping. The start is still a success, the answer is the printer's own, and
// the connection the printer dialled is the one that carries it.
//
// Nothing at all follows the command on the wire here, so the read that was
// already waiting keeps its old deadline unless the driver moves it.
func TestAStartPrintTheFirmwareAnswersLateSucceeds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t)
		defer rig.stop(t)

		rig.printer.SetStartStall(slowStart, false)

		started := time.Now()

		result, err := startPrint(rig.ctx, session)
		if err != nil {
			t.Fatalf("a start the printer answered after %v failed: %v", slowStart, err)
		}

		waited := time.Since(started)

		t.Logf("observed: answered after %v, ok=%v", waited, result.OK)

		if !result.OK {
			t.Errorf("the printer refused the start: %s", result.Raw)
		}

		if waited < slowStart {
			t.Errorf("the start was answered after %v, before the printer said anything", waited)
		}

		if got, want := rig.printer.State(), "PRINTING"; got != want {
			t.Errorf("the printer is %q after the start, want %q", got, want)
		}

		if got := rig.printer.Sessions(); got != 1 {
			t.Errorf("the printer opened %d websocket sessions, so the silence ended its connection", got)
		}
	})
}

// A frame can still reach the host just after the start command, and every
// frame re-arms the read deadline. That re-arm must not shorten the wait.
func TestAFrameAfterTheStartDoesNotShortenTheWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t)
		defer rig.stop(t)

		rig.printer.SetStartStall(slowStart, true)

		result, err := startPrint(rig.ctx, session)
		if err != nil {
			t.Fatalf("a start the printer answered after %v failed: %v", slowStart, err)
		}

		if !result.OK {
			t.Errorf("the printer refused the start: %s", result.Raw)
		}

		if got := rig.printer.Sessions(); got != 1 {
			t.Errorf("the printer opened %d websocket sessions, so the frame cut the wait short", got)
		}
	})
}

// A late answer can be a refusal. The simulated printer refuses a second start
// after its stall; on real firmware a late refusal is one the print preview
// gives. The caller reads the printer's own no, and not a command that was
// never answered.
func TestALateRefusalOfAStartReachesTheCaller(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t)
		defer rig.stop(t)

		if result, err := startPrint(rig.ctx, session); err != nil || !result.OK {
			t.Fatalf("the first start: ok=%v err=%v", result.OK, err)
		}

		rig.printer.SetStartStall(slowStart, false)

		result, err := startPrint(rig.ctx, session)
		if err != nil {
			t.Fatalf("a refusal that arrived after %v reached the caller as %v", slowStart, err)
		}

		t.Logf("observed: ok=%v fault=%s reason=%q", result.OK, result.FaultCode, result.MachineReason)

		if result.OK {
			t.Error("a second start on a printing machine was reported carried out")
		}
	})
}

// A start the printer never answers still ends. The wait is longer than the
// one every other command gets, it is bounded, and it ends on its own deadline
// and not because the connection went.
func TestAStartThePrinterNeverAnswersEndsAtItsOwnDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t)
		defer rig.stop(t)

		rig.printer.SetStartStall(time.Hour, false)

		started := time.Now()

		_, err := startPrint(rig.ctx, session)
		if err == nil {
			t.Fatal("a start the printer answered nothing to for an hour was reported carried out")
		}

		waited := time.Since(started)

		t.Logf("observed: the start ended after %v with %v", waited, err)

		if want := xbuddy.DefaultStartPrintDeadline; waited < want || waited > want+settleAllowance {
			t.Errorf("the start waited %v, want about %v", waited, want)
		}

		assertUnansweredInTime(t, err)
	})
}

// The same case on the real clock, where the read deadline and the start
// deadline cannot fall in the same instant. The connection is still open when
// the start deadline ends the wait, so the outcome is a start not answered in
// time every time, and never a printer that went away.
func TestAStartDeadlineEndsTheWaitBeforeTheConnection(t *testing.T) {
	t.Parallel()

	const runs = 16

	for run := range runs {
		t.Run("run "+strconv.Itoa(run), func(t *testing.T) {
			t.Parallel()

			rig := start(t, "COREONE", withAutoRegistration, withReceiveBuffer,
				withCommandDeadlineOf(300*time.Millisecond),
				withStartPrintDeadline(600*time.Millisecond),
				withLiveness(xbuddy.Liveness{
					ReadDeadline: 400 * time.Millisecond,
					PingInterval: 300 * time.Millisecond,
				}))
			defer rig.stop(t)

			session := rig.connect(t)

			// The storage request a new connection makes goes first.
			time.Sleep(time.Second)

			rig.printer.SetStartStall(time.Hour, false)

			_, err := startPrint(rig.ctx, session)
			if err == nil {
				t.Fatal("a start the printer answered nothing to was reported carried out")
			}

			assertUnansweredInTime(t, err)
		})
	}
}

func assertUnansweredInTime(t *testing.T, err error) {
	t.Helper()

	if !errors.Is(err, xbuddy.ErrCommandDeadline) {
		t.Errorf("the failure is %v, want the command deadline", err)
	}

	var refusal *fault.Fault
	if !errors.As(err, &refusal) {
		t.Fatalf("the failure is %v, and a caller reads a code", err)
	}

	if got, want := refusal.Code().String(), connectorapi.CommandUnanswered.Code().String(); got != want {
		t.Errorf("the failure carries %s, want %s", got, want)
	}
}

// Only the start waits longer. Every other command keeps the command deadline,
// so a printer that answers nothing to them is noticed as soon as before.
func TestOtherCommandsKeepTheCommandDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t)
		defer rig.stop(t)

		rig.printer.SetResponseDelay(time.Hour)

		started := time.Now()

		_, err := session.Do(rig.ctx, connectorapi.Command{Verb: xbuddy.VerbSetPrinterReady})
		if err == nil {
			t.Fatal("a printer that answered nothing for an hour reported the command carried out")
		}

		waited := time.Since(started)

		t.Logf("observed: the command ended after %v with %v", waited, err)

		if want := 60 * time.Second; waited < want || waited > want+settleAllowance {
			t.Errorf("the command waited %v, want the 60s command deadline", waited)
		}
	})
}

// A caller with a shorter budget than the printer's start, such as a command
// route that gives up at 30s, leaves the printer still working on it. The
// driver goes on waiting for the answer, so the connection survives the
// silence and the print the printer started is the one it reports. The stall
// is longer than the caller's 30s and the 60s of silence after it together.
func TestACallerThatLeavesDoesNotEndTheWaitForAStart(t *testing.T) {
	t.Parallel()

	const stall = 100 * time.Second

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t)
		defer rig.stop(t)

		rig.printer.SetStartStall(stall, false)

		short, cancel := context.WithTimeout(rig.ctx, 30*time.Second)
		defer cancel()

		if _, err := startPrint(short, session); err == nil {
			t.Fatal("a caller that gave up at 30s was told the start was carried out")
		}

		time.Sleep(stall)
		synctest.Wait()

		if got, want := rig.printer.State(), "PRINTING"; got != want {
			t.Errorf("the printer is %q, want %q", got, want)
		}

		if got := rig.printer.Sessions(); got != 1 {
			t.Errorf("the printer opened %d websocket sessions, so the silence ended its connection", got)
		}

		// The queue is free again: the next command is answered at once.
		if _, err := session.Do(rig.ctx, connectorapi.Command{Verb: xbuddy.VerbSendStateInfo}); err != nil {
			t.Fatalf("the next command after the start: %v", err)
		}
	})
}

// Once the start is answered the ordinary silence applies again, so a printer
// that goes quiet right after it is noticed within the read deadline, and not
// only when the start's long window would have ended.
func TestAPrinterThatGoesQuietAfterAStartIsNoticedAsUsual(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t)
		defer rig.stop(t)

		rig.printer.SetStartStall(slowStart, false)

		if result, err := startPrint(rig.ctx, session); err != nil || !result.OK {
			t.Fatalf("the start: ok=%v err=%v", result.OK, err)
		}

		rig.printer.SetSilent(true)

		// The read deadline is 60s. The start's window would have run to its
		// 120s deadline and 60s more after the write, which is past this.
		time.Sleep(70 * time.Second)
		synctest.Wait()

		if got := rig.printer.Sessions(); got < 2 {
			t.Errorf("the printer opened %d websocket sessions, so 70s of silence after the start "+
				"did not end its connection", got)
		}
	})
}

// A printer that drops its connection during a start ends the wait at once,
// and the gone connection is not asked for a deadline it can no longer take,
// which would log a warning for an ordinary disconnection.
func TestAConnectionThatGoesDuringAStartLogsNoWarning(t *testing.T) {
	t.Parallel()

	var lines bytes.Buffer

	var mu sync.Mutex

	log := slog.New(slog.NewTextHandler(lockedWriter{mu: &mu, w: &lines}, &slog.HandlerOptions{Level: slog.LevelWarn}))

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t, withLog(log))
		defer rig.stop(t)

		rig.printer.SetStartStall(slowStart, false)

		ended := make(chan error, 1)
		go func() {
			_, err := startPrint(rig.ctx, session)
			ended <- err
		}()

		time.Sleep(5 * time.Second)
		synctest.Wait()

		rig.printer.GoOffline()

		if err := <-ended; err == nil {
			t.Fatal("a start whose connection went was reported carried out")
		}

		synctest.Wait()
	})

	mu.Lock()
	defer mu.Unlock()

	if strings.Contains(lines.String(), "read deadline") {
		t.Errorf("a disconnection during a start logged a deadline warning:\n%s", lines.String())
	}
}

// lockedWriter serialises writes from the driver's goroutines into one buffer.
type lockedWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.w.Write(p) //nolint:wrapcheck // a bytes.Buffer never fails a write.
}

// A start deadline under the command deadline would make a print start the
// verb that waits least, so the longer of the two applies.
func TestAStartNeverWaitsLessThanTheCommandDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rig, session := startConnected(t, withStartPrintDeadline(30*time.Second))
		defer rig.stop(t)

		rig.printer.SetStartStall(time.Hour, false)

		started := time.Now()

		if _, err := startPrint(rig.ctx, session); err == nil {
			t.Fatal("a start the printer answered nothing to for an hour was reported carried out")
		}

		waited := time.Since(started)

		t.Logf("observed: the start ended after %v", waited)

		if want := 60 * time.Second; waited < want || waited > want+settleAllowance {
			t.Errorf("the start waited %v, want the 60s command deadline", waited)
		}
	})
}

// A start deadline the connector cannot run on is refused at startup, and the
// refusal names the key.
func TestAnUnusableStartPrintDeadlineIsRefusedAtStartup(t *testing.T) {
	t.Parallel()

	for _, config := range []string{
		`{"start_print_deadline":"in a bit"}`,
		`{"start_print_deadline":"0s"}`,
		`{"start_print_deadline":"-5s"}`,
	} {
		t.Run(config, func(t *testing.T) {
			t.Parallel()

			_, err := xbuddy.New(connectorapi.Spec{
				Ref: "printer-1", Type: xbuddy.Type, Config: json.RawMessage(config),
			})
			if err == nil {
				t.Fatalf("%s was accepted", config)
			}

			if !strings.Contains(err.Error(), "start_print_deadline") {
				t.Errorf("the refusal is %q and names no key an operator can correct", err)
			}
		})
	}
}

// A block that names the key builds, and so does one that names none.
func TestAStartPrintDeadlineAnOperatorCanWriteIsAccepted(t *testing.T) {
	t.Parallel()

	for _, block := range []string{`{}`, `{"start_print_deadline":"3m"}`} {
		t.Run(block, func(t *testing.T) {
			t.Parallel()

			if _, err := xbuddy.New(connectorapi.Spec{
				Ref: "printer-1", Type: xbuddy.Type, Config: json.RawMessage(block),
			}); err != nil {
				t.Errorf("the config block %s was refused: %v", block, err)
			}
		})
	}
}
