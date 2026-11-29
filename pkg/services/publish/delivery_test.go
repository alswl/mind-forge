package publish

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/stretchr/testify/require"
)

func TestDeliveryRestoresDestinationAndApprovalOnReceiptFailure(t *testing.T) {
	fault := errors.New("injected receipt directory sync failure")
	for _, force := range []bool{false, true} {
		name := "new"
		if force {
			name = "replace"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			destination := filepath.Join(root, "channel/post.md")
			path := filepath.Join(root, "evidence/ready.json")
			payload := "# Approved Markdown\n"
			approval := model.PublicationEvidence{ApprovedAt: "confirmed", Destination: destination, PayloadDigest: markdown.Digest(payload)}
			require.NoError(t, writeEvidence(path, approval))
			if force {
				putPublish(t, root, "channel/post.md", "prior destination")
			}
			record := approval
			record.PublishedAt = "delivered"
			fail := func(path string, record model.PublicationEvidence) (bool, error) {
				return persistReceiptWithSync(path, record, func(string) error { return fault })
			}
			_, err := deliverLocal(path, record, payload, force, fail)
			require.ErrorContains(t, err, fault.Error())
			after, err := readEvidence(path)
			require.NoError(t, err)
			require.Equal(t, approval, after)
			if force {
				raw, err := os.ReadFile(destination)
				require.NoError(t, err)
				require.Equal(t, "prior destination", string(raw))
			} else {
				require.NoFileExists(t, destination)
			}
			_, err = deliverLocal(path, record, payload, force, persistReceipt)
			require.NoError(t, err)
			require.True(t, verifiedDestination(record))
			after, err = readEvidence(path)
			require.NoError(t, err)
			require.Equal(t, record, after)
		})
	}
}

func TestDeliveryReportsDurableReceiptDespiteCleanupFailure(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "receipt.json")
	record := model.PublicationEvidence{Destination: filepath.Join(root, "post.md"), PublishedAt: "delivered", PayloadDigest: markdown.Digest("actual")}
	warning, err := deliverLocal(path, record, "actual", false, func(path string, record model.PublicationEvidence) (bool, error) {
		durable, err := persistReceipt(path, record)
		return durable, errors.Join(err, errors.New("injected cleanup failure"))
	})
	require.NoError(t, err)
	require.Contains(t, warning, "destination and receipt were committed")
	require.True(t, verifiedDestination(record))
	receipt, err := readEvidence(path)
	require.NoError(t, err)
	require.Equal(t, record, receipt)
}

func TestDeliveryNoForceContendersAndUnprovenMatchingFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "receipt.json")
	record := model.PublicationEvidence{Destination: filepath.Join(root, "post.md"), PublishedAt: "delivered", PayloadDigest: markdown.Digest("same bytes")}
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		_, err := deliverLocal(path, record, "same bytes", false, func(path string, record model.PublicationEvidence) (bool, error) {
			close(entered)
			<-release
			return false, errors.New("first transaction failed")
		})
		done <- err
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("first transaction never entered the receipt callback: %v", err)
	}
	_, contenderErr := deliverLocal(path, record, "same bytes", false, persistReceipt)
	close(release)
	require.Error(t, contenderErr)
	require.ErrorContains(t, <-done, "first transaction failed")
	require.NoFileExists(t, record.Destination)
	require.NoFileExists(t, path)
	putPublish(t, root, "post.md", "same bytes")
	_, err := deliverLocal(path, record, "same bytes", false, persistReceipt)
	require.ErrorContains(t, err, "file already exists")
	require.NoFileExists(t, path)
	require.True(t, verifiedDestination(record))
}
