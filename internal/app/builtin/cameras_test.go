package builtin_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/internal/app/builtin"
	"github.com/prusa3d/prusa-connect/internal/kernel/ref"
)

func TestACameraTurnsItsPictureOnlyByAQuarterTurn(t *testing.T) {
	t.Parallel()

	instance, refErr := ref.New(ref.KindCamera, "bed")
	require.NoError(t, refErr)

	for config, want := range map[string]int{`{}`: 0, `{"rotation":0}`: 0, `{"rotation":90}`: 90, `{"rotation":270}`: 270} {
		got, err := builtin.CameraRotation(instance, json.RawMessage(config))
		require.NoError(t, err, config)
		require.Equal(t, want, got, config)
	}

	for _, config := range []string{`{"rotation":45}`, `{"rotation":360}`, `{"rotation":-90}`, `{"rotation":"90"}`} {
		_, err := builtin.CameraRotation(instance, json.RawMessage(config))
		require.ErrorIs(t, err, builtin.ErrAdapterConfig, config)
	}
}
