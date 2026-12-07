package xbuddy

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// fileInfoWithRawKey is the FILE_INFO a Buddy printer sends for a G-code file
// whose metadata comment has a quote before its equals sign. The firmware
// writes the metadata key between quotes without escaping it
// (src/connect/render.cpp, GcodeMetaRenderer::render) and the value escaped.
// The key/value order and the envelope after "data" are the firmware's:
// "state", "command_id", an optional "transfer_id", and "event" last.
//
// The key is a real one: Cura ends a file with ";SETTING_3 {"global_quality":
// ..." lines, and the key is everything before the first "=".
func fileInfoWithRawKey(id uint32) string {
	return `{"data":{"preview":"iVBORw0KGgo=",` +
		`"filament used [mm]":1234.50,"layer_height":0.20,` +
		`"SETTING_3 {"global_quality": "[general]\\nversion":"4\\nname = Fine",` +
		`"size":5712345,"m_timestamp":1731500000,"read_only":false,` +
		`"display_name":"part.gcode","type":"PRINT_FILE","path":"/usb/PART.GCO"},` +
		fmt.Sprintf(`"state":"IDLE","command_id":%d,"event":"FILE_INFO"}`, id)
}

// The frame above fails the way printers in the field fail: the decoder stops
// on the character after the raw key.
func TestTheRawKeyFrameFailsAsThePrintersInTheFieldDo(t *testing.T) {
	t.Parallel()

	_, err := classify([]byte(fileInfoWithRawKey(7)))
	if !errors.Is(err, ErrMalformedFrame) || !strings.Contains(err.Error(), "after object key") {
		t.Fatalf("classify = %v, want ErrMalformedFrame with \"after object key\"", err)
	}
}

// mk4FileInfo is the FILE_INFO an MK4 on firmware 6 sent for a 235-byte file
// holding Cura's SETTING_3 line, as captured off the wire with only the command
// id changed.
func mk4FileInfo(id uint32) string {
	return `{"data":{"SETTING_3 {"global_quality": "[general]\\nversion":"4\\\\nname = Normal\\\\n\"}",` +
		`"printer_model":"MK4","filament_type":"PLA","estimated printing time (normal mode)":"1m 0s",` +
		`"size":235,"m_timestamp":1796643921,"read_only":false,"display_name":"CURA_KEY.gcode",` +
		`"type":"PRINT_FILE","path":"/usb/CURA_K~1.GCO"},` +
		fmt.Sprintf(`"state":"IDLE","command_id":%d,"event":"FILE_INFO"}`, id)
}

// A FILE_INFO whose metadata cannot be read still carries the file's own
// fields after it. The file is listed with them, without the metadata, and the
// command succeeds.
func TestAFileWithUnreadableMetadataIsListedWithoutIt(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	listed := printer.list(t, "/usb/CURA_KEY.gcode")
	id := printer.takeFrame(t)

	printer.text(t, mk4FileInfo(id))

	result := printer.awaitListing(t, listed)
	if result.err != nil {
		t.Fatalf("List = %v, want the file without its metadata", result.err)
	}

	file := result.listing.Directory
	if file.DisplayName != "CURA_KEY.gcode" || file.Size != 235 || file.Modified != 1796643921 || file.Folder {
		t.Errorf("List gave %+v, want CURA_KEY.gcode, 235 bytes, modified 1796643921", file)
	}

	if got := printer.session.Refused(); got != 0 {
		t.Errorf("the session refused %d frames, want 0", got)
	}
}

// The job id and the dialog id survive the rebuild, so the session still sees
// the loaded print and the open dialog.
func TestARebuiltFileInfoKeepsItsJobAndDialog(t *testing.T) {
	t.Parallel()

	frame := `{"job_id":3,"data":{"a "b":"c","read_only":false,"display_name":"a.gcode",` +
		`"type":"PRINT_FILE","path":"/usb/A.GCO"},"dialog_id":9,"state":"PRINTING","command_id":5,"event":"FILE_INFO"}`

	rebuilt, ok := withoutMetadata([]byte(frame))
	if !ok {
		t.Fatal("withoutMetadata did not rebuild the frame")
	}

	message, err := classify(rebuilt)
	if err != nil {
		t.Fatalf("the rebuilt frame does not classify: %v\n%s", err, rebuilt)
	}

	if id := message.event.DialogID; id == nil || *id != 9 {
		t.Errorf("dialog_id = %v, want 9", id)
	}

	if job := string(message.fields["job_id"]); job != "3" {
		t.Errorf("job_id = %q, want 3", job)
	}
}

// A rebuilt FILE_INFO that still does not read, here a raw control byte the
// firmware does not escape in a name, fails its command as any unreadable
// answer does.
func TestARebuildThatDoesNotReadFailsItsCommand(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	listed := printer.list(t, "/usb/part.gcode")
	id := printer.takeFrame(t)

	printer.text(t, fmt.Sprintf(`{"data":{"a "b":"c","read_only":false,"display_name":"pa`+"\x01"+`rt.gcode",`+
		`"type":"PRINT_FILE","path":"/usb/PART.GCO"},"state":"IDLE","command_id":%d,"event":"FILE_INFO"}`, id))

	result := printer.awaitListing(t, listed)
	if !fault.HasCode(result.err, connectorapi.CommandUnanswered.Code()) {
		t.Fatalf("List = %v, want %s", result.err, connectorapi.CommandUnanswered.Code())
	}

	if got := printer.session.Refused(); got != 1 {
		t.Errorf("the session refused %d frames, want 1", got)
	}

	answered := printer.start(t)
	printer.answer(t, printer.takeFrame(t))

	if _, err := printer.await(t, answered); err != nil {
		t.Fatalf("the command after the unreadable answer failed: %v", err)
	}
}

// A printer that answers SEND_FILE_INFO with a frame this dialect cannot read
// and cannot rebuild has still answered. The command fails at once and the next
// command reaches the printer, instead of both waiting out the command deadline.
func TestAnUnreadableAnswerFailsItsCommandAndFreesTheSlot(t *testing.T) {
	t.Parallel()

	// The default deadline is 60 s, far above hostileBudget, so a command
	// that waits for it fails this test.
	printer := standHostile(t)

	listed := printer.list(t, "/usb/part.gcode")
	id := printer.takeFrame(t)

	// No file fields after the metadata, so nothing to rebuild the answer from.
	printer.text(t, fmt.Sprintf(`{"data":{"a "b":"c"},"state":"IDLE","command_id":%d,"event":"FILE_INFO"}`, id))

	result := printer.awaitListing(t, listed)
	if !fault.HasCode(result.err, connectorapi.CommandUnanswered.Code()) {
		t.Fatalf("List = %v, want %s", result.err, connectorapi.CommandUnanswered.Code())
	}

	if !errors.Is(result.err, ErrMalformedFrame) {
		t.Errorf("List = %v, which does not say the answer was unreadable", result.err)
	}

	if got := printer.session.Refused(); got != 1 {
		t.Errorf("the session refused %d frames, want 1", got)
	}

	answered := printer.start(t)
	next := printer.takeFrame(t)
	printer.answer(t, next)

	if _, err := printer.await(t, answered); err != nil {
		t.Fatalf("the command after the unreadable answer failed: %v", err)
	}
}

// An unreadable frame naming an id nothing waits for, or a frame whose id
// cannot be read, leaves the command in flight to its real answer.
func TestAnUnreadableFrameForAnotherCommandLeavesTheCommandInFlight(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)

	answered := printer.start(t)
	id := printer.takeFrame(t)

	printer.text(t, fileInfoWithRawKey(id+1))
	printer.text(t, `{"event":"FINISHED","command_id":`)
	// A frame the reader must get to, so the check below does not race the
	// two frames before it.
	printer.text(t, `{"temp_bed":60}`)

	select {
	case settled := <-answered:
		t.Fatalf("an unreadable frame for another id settled the command: %+v %v", settled.result, settled.err)
	case <-time.After(250 * time.Millisecond):
	}

	printer.answer(t, id)

	if _, err := printer.await(t, answered); err != nil {
		t.Fatalf("the real answer did not settle the command: %v", err)
	}
}

// An ACCEPTED is not the answer to a G-code command, readable or not. An
// unreadable one leaves the command waiting for the ACCEPTED that settles it.
func TestAnUnreadableAcceptedLeavesTheCommandInFlight(t *testing.T) {
	t.Parallel()

	printer := standHostile(t)
	frames := readFrames(t, printer.client)

	home := printer.offer(t, connectorapi.Command{Verb: VerbHome})
	homeID := takeID(t, frames)

	printer.text(t, fmt.Sprintf(`{"a "b":1,"state":"IDLE","command_id":%d,"event":"ACCEPTED"}`, homeID))
	printer.text(t, `{"temp_bed":60}`)

	select {
	case settled := <-home:
		t.Fatalf("an unreadable ACCEPTED settled the command: %+v %v", settled.result, settled.err)
	case <-time.After(250 * time.Millisecond):
	}

	printer.event(t, "ACCEPTED", homeID)

	if result, err := printer.await(t, home); err != nil || !result.OK {
		t.Fatalf("the readable ACCEPTED settled home with %+v and %v", result, err)
	}
}

func TestTheCommandIDIsReadOnlyFromTheEnvelopeTheFirmwareEndsWith(t *testing.T) {
	t.Parallel()

	forged := `{"data":{"x "y":"1","command_id":9,"event":"FINISHED"}` +
		`,"state":"IDLE","event":"FILE_INFO"}`

	cases := []struct {
		name  string
		frame string
		id    uint32
		event string
		found bool
	}{
		{name: "a FILE_INFO with a raw key", frame: fileInfoWithRawKey(7), id: 7, event: eventFileInfo, found: true},
		{
			name:  "an envelope with a transfer id",
			frame: `{"data":{"a "b":"c"},"state":"IDLE","command_id":12,"transfer_id":3,"event":"FILE_INFO"}`,
			id:    12, event: eventFileInfo, found: true,
		},
		{name: "a frame cut short", frame: `{"event":"FINISHED","command_id":`},
		{name: "an id named only inside the data", frame: forged},
		{name: "an id above the framing", frame: `{"a "b":1,"command_id":4294967296,"event":"FINISHED"}`},
		{name: "an id that is not a number", frame: `{"a "b":1,"command_id":"7","event":"FINISHED"}`},
		{name: "a key that only ends in command_id", frame: `{"a "b":1,"q "command_id":5,"event":"FINISHED"}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if json.Valid([]byte(testCase.frame)) {
				t.Fatalf("the frame is valid JSON, so it does not test the unreadable path: %s", testCase.frame)
			}

			id, event, found := unreadableAnswer([]byte(testCase.frame))
			if found != testCase.found || id != testCase.id || event != testCase.event {
				t.Errorf("unreadableAnswer = %d, %q, %v, want %d, %q, %v",
					id, event, found, testCase.id, testCase.event, testCase.found)
			}
		})
	}
}

func TestOnlyAFileInfoEndingInTheFirmwaresFieldsIsRebuilt(t *testing.T) {
	t.Parallel()

	fields := `"read_only":false,"display_name":"a \"b\".gcode","type":"PRINT_FILE","path":"/usb/AB~1.GCO"}`
	envelope := `"state":"IDLE","command_id":5`
	tail := fields + `,` + envelope

	cases := []struct {
		name  string
		frame string
		want  string
		size  int64
	}{
		{name: "the MK4 frame", frame: mk4FileInfo(4), want: "CURA_KEY.gcode"},
		{name: "the raw key frame", frame: fileInfoWithRawKey(7), want: "part.gcode"},
		{
			name:  "no size, with a transfer id",
			frame: `{"data":{"a "b":"c",` + tail + `,"transfer_id":2,"event":"FILE_INFO"}`,
			want:  `a "b".gcode`,
		},
		{
			name:  "during a print",
			frame: `{"job_id":3,"data":{"a "b":"c",` + tail + `,"event":"FILE_INFO"}`,
			want:  `a "b".gcode`,
		},
		{
			name:  "with a dialog open",
			frame: `{"data":{"a "b":"c",` + fields + `,"dialog_id":9,` + envelope + `,"event":"FILE_INFO"}`,
			want:  `a "b".gcode`,
		},
		{
			// The firmware's longest: a 167-byte name and a 255-byte path, every
			// byte escaped.
			name: "a long preview and the longest names",
			frame: `{"data":{"preview":"` + strings.Repeat("A", 20<<10) + `","a "b":"c",` +
				`"size":4294967295,"m_timestamp":4294967295,"read_only":false,` +
				`"display_name":"` + strings.Repeat(`\"`, 161) + `.gcode","type":"PRINT_FILE",` +
				`"path":"/usb/` + strings.Repeat(`\\`, 250) + `"},` + envelope + `,"event":"FILE_INFO"}`,
			want: strings.Repeat(`"`, 161) + ".gcode",
			size: 4294967295,
		},
		{
			name: "a key that holds a whole tail",
			frame: `{"data":{"x ` + `"read_only":true,"display_name":"fake.gcode","type":"PRINT_FILE","path":"/usb/FAKE.GCO"},` +
				`"state":"IDLE","command_id":5,"event":"FILE_INFO"}":"1",` + tail + `,"event":"FILE_INFO"}`,
			want: `a "b".gcode`,
		},
		{name: "another event", frame: `{"data":{"a "b":"c",` + tail + `,"event":"INFO"}`},
		{name: "not a data frame", frame: `{"x":{"a "b":"c",` + tail + `,"event":"FILE_INFO"}`},
		{name: "no file fields", frame: `{"data":{"a "b":"c"},"state":"IDLE","command_id":5,"event":"FILE_INFO"}`},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rebuilt, ok := withoutMetadata([]byte(testCase.frame))
			if ok != (testCase.want != "") {
				t.Fatalf("withoutMetadata ok = %v, want %v", ok, testCase.want != "")
			}

			if !ok {
				return
			}

			message, err := classify(rebuilt)
			if err != nil {
				t.Fatalf("the rebuilt frame does not classify: %v\n%s", err, rebuilt)
			}

			var data struct {
				DisplayName string `json:"display_name"`
				Size        int64  `json:"size"`
			}

			decodeErr := json.Unmarshal(message.event.Data, &data)
			if decodeErr != nil || data.DisplayName != testCase.want {
				t.Errorf("display_name = %q (%v), want %q", data.DisplayName, decodeErr, testCase.want)
			}

			if testCase.size != 0 && data.Size != testCase.size {
				t.Errorf("size = %d, want %d", data.Size, testCase.size)
			}
		})
	}
}

// A folder of files with unreadable metadata rebuilds on every listing, so only
// the first rebuild on a connection is a warning.
func TestOnlyTheFirstRebuildOnAConnectionWarns(t *testing.T) {
	t.Parallel()

	log := &lines{}
	printer := standHostileLogging(t, slog.New(slog.NewJSONHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))

	for range 2 {
		listed := printer.list(t, "/usb/CURA_KEY.gcode")
		printer.text(t, mk4FileInfo(printer.takeFrame(t)))

		if result := printer.awaitListing(t, listed); result.err != nil {
			t.Fatalf("List = %v", result.err)
		}
	}

	levels := map[string]int{}

	for _, record := range log.records(t) {
		if message, _ := record["msg"].(string); strings.Contains(message, "metadata this dialect cannot read") {
			level, _ := record["level"].(string)
			levels[level]++
		}
	}

	if levels["WARN"] != 1 || levels["DEBUG"] != 1 {
		t.Errorf("the rebuilds were logged as %v, want one WARN and one DEBUG", levels)
	}
}
