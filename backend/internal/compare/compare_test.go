package compare

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeDeltaZeroDenominatorSafety(t *testing.T) {
	dZero := ComputeDelta(0, 250)
	assert.Equal(t, int64(0), dZero.Baseline)
	assert.Equal(t, int64(250), dZero.Value)
	assert.Equal(t, int64(250), dZero.AbsoluteDiff)
	assert.False(t, dZero.PercentageDefined)
	assert.Nil(t, dZero.PercentageDiff)

	// Must serialize cleanly to JSON without NaN or Infinity errors
	raw, err := json.Marshal(dZero)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"percentage_diff":null`)

	dBothZero := ComputeDelta(0, 0)
	assert.False(t, dBothZero.PercentageDefined)
	assert.Nil(t, dBothZero.PercentageDiff)

	dDefined := ComputeDelta(200, 250)
	assert.True(t, dDefined.PercentageDefined)
	require.NotNil(t, dDefined.PercentageDiff)
	assert.False(t, math.IsNaN(*dDefined.PercentageDiff))
	assert.False(t, math.IsInf(*dDefined.PercentageDiff, 0))
	assert.Equal(t, 25.0, *dDefined.PercentageDiff)
}
