package store

import (
	"context"
	"errors"
	"io"
	"os"
)

// ReadFileContext checks cancellation between reads of a regular file.
func ReadFileContext(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(contextReader{ctx, file})
	return raw, errors.Join(readErr, file.Close(), ctx.Err())
}

type contextReader struct {
	ctx   context.Context
	input io.Reader
}

func (reader contextReader) Read(buffer []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.input.Read(buffer)
}
