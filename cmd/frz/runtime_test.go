package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultRuntimeAsksThroughTheTerminalOption(t *testing.T) {
	t.Parallel()

	// Arrange
	terminal := &scriptedAsker{interactive: true}

	// Act
	rt := defaultRuntime(withTerminal(terminal))

	// Assert
	assert.Same(t, terminal, rt.asker)
}

func TestDefaultRuntimeWithoutTerminalHasNothingToAskOn(t *testing.T) {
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
