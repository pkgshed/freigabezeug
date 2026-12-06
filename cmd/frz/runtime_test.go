package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultRuntimeAsksThroughTheAskerOption(t *testing.T) {
	t.Parallel()

	// Arrange
	scripted := &scriptedAsker{interactive: true}

	// Act
	rt := defaultRuntime(withAsker(scripted))

	// Assert
	assert.Same(t, scripted, rt.asker)
}

func TestDefaultRuntimeWithoutAskerHasNothingToAskOn(t *testing.T) {
	t.Parallel()

	// Act
	rt := defaultRuntime()
	_, choiceErr := rt.asker.Choice(t.Context(), "Which engine?", []string{"wlz"})
	_, textErr := rt.asker.Text(t.Context(), "Which command?", "wlz", nil)

	// Assert
	assert.False(t, rt.asker.Interactive())
	assert.Equal(t, &noTerminalError{}, choiceErr)
	assert.Equal(t, &noTerminalError{}, textErr)
}
