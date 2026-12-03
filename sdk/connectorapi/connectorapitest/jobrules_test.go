package connectorapitest

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// TestWatchJobPaths_newIDBesideAFreeBed is the rule a host reads a new id by:
// an id that only ever stood beside IDLE or READY opens no print, and one that
// a state saying the print is on the bed follows does.
func TestWatchJobPaths_newIDBesideAFreeBed(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		patches []connectorapi.StatePatch
		want    []string
	}{
		{
			name: "a new id on an idle machine and no other state after it",
			patches: []connectorapi.StatePatch{
				{Path: "/state", Value: []byte(`"IDLE"`)},
				{Path: connectorapi.JobIDPath, Value: []byte(`547`)},
				{Path: "/temperature/bed", Value: []byte(`25`)},
			},
			want: []string{"547"},
		},
		{
			name: "the 0 a machine reports between prints",
			patches: []connectorapi.StatePatch{
				{Path: "/state", Value: []byte(`"IDLE"`)},
				{Path: connectorapi.JobIDPath, Value: []byte(`0`)},
				{Path: "/temperature/bed", Value: []byte(`25`)},
			},
		},
		{
			name: "a new id, then the state that says the print runs",
			patches: []connectorapi.StatePatch{
				{Path: "/state", Value: []byte(`"IDLE"`)},
				{Path: connectorapi.JobIDPath, Value: []byte(`547`)},
				{Path: "/state", Value: []byte(`"PRINTING"`)},
			},
		},
		{
			name: "a new id on a machine that already prints",
			patches: []connectorapi.StatePatch{
				{Path: "/state", Value: []byte(`"PRINTING"`)},
				{Path: connectorapi.JobIDPath, Value: []byte(`547`)},
			},
		},
		{
			name: "a new id before the machine said any state",
			patches: []connectorapi.StatePatch{
				{Path: connectorapi.JobIDPath, Value: []byte(`547`)},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			patches := make(chan connectorapi.StatePatch, len(c.patches))
			for _, patch := range c.patches {
				patches <- patch
			}

			close(patches)

			_, _, idleOnly := watchJobPaths(patches)
			if !slices.Equal(idleOnly, c.want) {
				t.Fatalf("the ids that stood only beside a free bed are %v, want %v", idleOnly, c.want)
			}
		})
	}
}

// TestWatchJobPaths_stateAfterTheWindow is a new id that is the last patch of
// the window. The case reads on for stateGrace: a state that arrives then
// clears the id, and silence keeps it.
func TestWatchJobPaths_stateAfterTheWindow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		state []byte
		want  []string
	}{
		{name: "PRINTING arrives in the grace", state: []byte(`"PRINTING"`)},
		{name: "nothing arrives", want: []string{"547"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				patches := make(chan connectorapi.StatePatch, 4)

				go func() {
					time.Sleep(jobWatchWindow - time.Millisecond)
					patches <- connectorapi.StatePatch{Path: "/state", Value: []byte(`"IDLE"`)}
					patches <- connectorapi.StatePatch{Path: connectorapi.JobIDPath, Value: []byte(`547`)}

					if c.state != nil {
						time.Sleep(stateGrace / 2)
						patches <- connectorapi.StatePatch{Path: "/state", Value: c.state}
					}
				}()

				_, _, idleOnly := watchJobPaths(patches)
				if !slices.Equal(idleOnly, c.want) {
					t.Fatalf("the ids that stood only beside a free bed are %v, want %v", idleOnly, c.want)
				}
			})
		})
	}
}
