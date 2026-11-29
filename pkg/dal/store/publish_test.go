package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPublishNewFileCompetingInstallDoesNotReplace(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "post.md")
	installed, finish, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- PublishNewFile(destination, []byte("first"), 0644, func() (bool, error) {
			close(installed)
			<-finish
			return true, nil
		})
	}()
	select {
	case <-installed:
	case err := <-done:
		t.Fatalf("first publication never installed: %v", err)
	}
	competing := PublishNewFile(destination, []byte("second"), 0644, func() (bool, error) {
		return false, errors.New("competing writer unexpectedly reached commit")
	})
	close(finish)
	require.ErrorIs(t, competing, os.ErrExist)
	require.NoError(t, <-done)
	raw, err := os.ReadFile(destination)
	require.NoError(t, err)
	require.Equal(t, "first", string(raw))
}
