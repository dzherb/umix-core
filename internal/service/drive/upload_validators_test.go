package drive_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"umix/internal/service/drive"
)

func TestMimeTypeValidator_OK(t *testing.T) {
	t.Parallel()

	data := []byte("%PDF-1.4 some pdf content")

	err := drive.ValidateMimeType(
		bytes.NewReader(data),
		"application/pdf",
	)

	require.NoError(t, err)
}

func TestMimeTypeValidator_Mismatch(t *testing.T) {
	t.Parallel()

	data := []byte("<html><body>hello</body></html>")

	err := drive.ValidateMimeType(
		bytes.NewReader(data),
		"application/pdf",
	)

	require.Error(t, err)
	require.ErrorIs(t, err, drive.ErrUploadContractBroken)
}

func TestMimeTypeValidator_EmptyFile(t *testing.T) {
	t.Parallel()

	err := drive.ValidateMimeType(
		bytes.NewReader(nil),
		"text/plain; charset=utf-8",
	)

	require.NoError(t, err)
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

func TestMimeTypeValidator_ReadError(t *testing.T) {
	t.Parallel()

	err := drive.ValidateMimeType(errorReader{}, "application/octet-stream")

	require.Error(t, err)
}
