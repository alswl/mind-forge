package upgrade

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	MaxArchive   = 256 << 20
	MaxChecksums = 64 << 10
	maxExpanded  = 512 << 20
)

type Asset struct {
	URL    string
	Name   string
	Digest string
	Size   int64
}

type Bundle struct {
	Directory string
	MF        string
	Report    string
}

func (b Bundle) Close() error { return os.RemoveAll(b.Directory) }

func FetchBundle(ctx context.Context, archive, checksums Asset, suffix string, transport http.RoundTripper) (Bundle, error) {
	dir, err := os.MkdirTemp("", "mf-upgrade-")
	if err != nil {
		return Bundle{}, err
	}
	bundle, err := fetchBundle(ctx, dir, archive, checksums, suffix, transport)
	if err != nil {
		return Bundle{}, errors.Join(err, os.RemoveAll(dir))
	}
	return bundle, nil
}

type VerificationError struct{ Cause error }

func (err *VerificationError) Error() string { return err.Cause.Error() }
func (err *VerificationError) Unwrap() error { return err.Cause }

func fetchBundle(ctx context.Context, dir string, archive, checksums Asset, suffix string, transport http.RoundTripper) (Bundle, error) {
	var manifest bytes.Buffer
	if err := download(ctx, checksums, &manifest, MaxChecksums, transport); err != nil {
		return Bundle{}, err
	}
	count := 0
	for row := range strings.SplitSeq(manifest.String(), "\n") {
		fields := strings.Fields(row)
		if len(fields) == 2 && fields[1] == archive.Name {
			if "sha256:"+fields[0] != archive.Digest {
				return Bundle{}, &VerificationError{fmt.Errorf("archive digest differs from checksums.txt")}
			}
			count++
		}
	}
	if count != 1 {
		return Bundle{}, &VerificationError{fmt.Errorf("expected one checksum for %s", archive.Name)}
	}
	file, err := os.Create(filepath.Join(dir, "archive.tgz"))
	if err != nil {
		return Bundle{}, err
	}
	defer file.Close()
	if err := download(ctx, archive, file, MaxArchive, transport); err != nil {
		return Bundle{}, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Bundle{}, err
	}
	compressed := bufio.NewReader(file)
	gzipReader, err := gzip.NewReader(compressed)
	if err != nil {
		return Bundle{}, &VerificationError{err}
	}
	defer gzipReader.Close()
	gzipReader.Multistream(false)
	bundle, err := unpack(ctx, gzipReader, dir, suffix)
	if err != nil {
		return Bundle{}, &VerificationError{err}
	}
	if _, err := compressed.Peek(1); !errors.Is(err, io.EOF) {
		return Bundle{}, &VerificationError{fmt.Errorf("unexpected compressed data after release archive")}
	}
	return bundle, nil
}

func download(ctx context.Context, asset Asset, dst io.Writer, limit int64, transport http.RoundTripper) error {
	if asset.Size <= 0 || asset.Size > limit {
		return &VerificationError{fmt.Errorf("invalid declared size for %s", asset.Name)}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	client := http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		host := req.URL.Host
		if len(via) > 4 || req.URL.Scheme != "https" || req.URL.User != nil || (host != "github.com" && host != "release-assets.githubusercontent.com") {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("downloading %s: %s", asset.Name, networkCause(err))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: HTTP %d", asset.Name, res.StatusCode)
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(res.Body, asset.Size+1))
	if err != nil {
		return fmt.Errorf("reading %s: %s", asset.Name, networkCause(err))
	}
	if n != asset.Size || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != asset.Digest {
		return &VerificationError{fmt.Errorf("size or SHA-256 mismatch for %s", asset.Name)}
	}
	return nil
}

func networkCause(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "incomplete response"
	default:
		return "connection failed"
	}
}

func unpack(ctx context.Context, reader io.Reader, dir, suffix string) (Bundle, error) {
	limited := &io.LimitedReader{R: reader, N: maxExpanded + 1}
	tarReader := tar.NewReader(limited)
	bundle := Bundle{Directory: dir}
	var memberPadding int64
	for {
		if err := ctx.Err(); err != nil {
			return Bundle{}, err
		}
		remaining := limited.N
		entry, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			if remaining-limited.N != memberPadding+1024 {
				return Bundle{}, fmt.Errorf("missing archive end marker")
			}
			break
		}
		if err != nil {
			return Bundle{}, err
		}
		var output *string
		var name string
		switch entry.Name {
		case "mf-" + suffix:
			output, name = &bundle.MF, "mf"
		case "mf-report-" + suffix:
			output, name = &bundle.Report, "mf-report"
		default:
			return Bundle{}, fmt.Errorf("unexpected release archive member")
		}
		if *output != "" || entry.Typeflag != tar.TypeReg || entry.Size <= 0 || entry.Size > MaxArchive || len(entry.PAXRecords) > 0 {
			return Bundle{}, fmt.Errorf("archive member %s is duplicated or invalid", name)
		}
		memberPadding = (512 - entry.Size%512) % 512
		*output = filepath.Join(dir, name)
		file, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
		if err != nil {
			return Bundle{}, err
		}
		_, copyErr := io.Copy(file, &contextReader{ctx, tarReader})
		if err := errors.Join(copyErr, file.Close()); err != nil {
			return Bundle{}, err
		}
	}
	_, err := io.Copy(zeroPadding{}, &contextReader{ctx, limited})
	if err != nil {
		return Bundle{}, err
	}
	if bundle.MF == "" || limited.N == 0 {
		return Bundle{}, fmt.Errorf("invalid archive boundary or missing mf")
	}
	return bundle, nil
}

type contextReader struct {
	context context.Context
	reader  io.Reader
}

func (r *contextReader) Read(buf []byte) (int, error) {
	if err := r.context.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buf)
}

type zeroPadding struct{}

func (zeroPadding) Write(p []byte) (int, error) {
	for i, b := range p {
		if b != 0 {
			return i, fmt.Errorf("unexpected data after archive members")
		}
	}
	return len(p), nil
}
