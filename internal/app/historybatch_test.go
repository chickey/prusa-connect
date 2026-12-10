package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/sdk/historyapi"
)

// A sample waits for the long delay, counted from the oldest pending sample and
// not from the newest. Counting from the newest would never write a printer
// that reports more often than the delay.
func TestASampleIsDueOnlyAfterTheOldestHasWaited(t *testing.T) {
	t.Parallel()

	first := time.Unix(1_800_000_000, 0)

	cases := []struct {
		name    string
		samples int
		at      time.Time
		due     bool
	}{
		{name: "nothing pending", samples: 0, at: first.Add(time.Hour), due: false},
		{name: "younger than the delay", samples: 2, at: first.Add(historySampleDelay - time.Second), due: false},
		{name: "as old as the delay", samples: 2, at: first.Add(historySampleDelay), due: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			batch := historyBatch{}

			for i := range c.samples {
				batch.samples = append(batch.samples, historyapi.Sample{})
				// A later window must not move the start of the wait.
				batch.stamp(first.Add(time.Duration(i) * historyFlushInterval))
			}

			require.Equal(t, c.due, batch.samplesDue(c.at, historySampleDelay))
		})
	}
}

// Samples have a row cap of their own, so a busy farm still waits the delay.
// At the facts' cap, three printers would write every 16 s and never reach it.
func TestABatchIsFullAtTheCapOfItsOwnKind(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		samples int
		facts   int
		full    bool
	}{
		{name: "samples at the facts' cap", samples: historyFlushRows, full: false},
		{name: "samples at their own cap", samples: historySampleRows, full: true},
		{name: "facts at their cap", facts: historyFlushRows, full: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			batch := historyBatch{
				samples: make([]historyapi.Sample, c.samples),
				facts:   make([]historyapi.Fact, c.facts),
			}

			require.Equal(t, c.full, batch.full())
		})
	}
}
