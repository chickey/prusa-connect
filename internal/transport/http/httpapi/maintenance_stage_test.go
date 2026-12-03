package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/upgrade"
)

// stagingMaintenance says when a staging by version started, so the write
// deadline can be read at that moment rather than after the response.
type stagingMaintenance struct {
	exampleMaintenance

	onStage func()
}

func (m stagingMaintenance) Stage(ctx context.Context, input MaintenanceStage) (upgrade.Journal, error) {
	m.onStage()

	return m.exampleMaintenance.Stage(ctx, input)
}

// Staging a release by version lifts the write deadline before the download
// starts. The answer is written only once the release is downloaded and
// verified, and the server's write timeout would otherwise cut it.
func TestStagingAReleaseLiftsTheWriteDeadline(t *testing.T) {
	t.Parallel()

	var atStage []time.Time

	writer := &deadlineWriter{}
	server := bundleServer(t, stagingMaintenance{onStage: func() { atStage = writer.writes }}, 1<<20)

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, upgradeStaged,
		strings.NewReader(`{"version":"2.0.0"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	writer.ResponseWriter = recorder
	server.Handler().ServeHTTP(writer, request)

	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	require.True(t, cleared(atStage), "the download started with the server's write deadline still armed")
}
