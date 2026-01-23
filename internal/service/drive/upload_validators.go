package drive

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

// validateMimeType validates the actual MIME type of the file
// against the provided one.
//
// The MIME type is determined using at most the first 512 bytes.
// Intended as a lightweight sanity check, not a security guarantee.
func validateMimeType(file io.Reader, expectedType string) error {
	buf := make([]byte, 512) //nolint:mnd

	n, err := file.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}

	mimeType := http.DetectContentType(buf[:n])

	if mimeType != expectedType {
		return fmt.Errorf(
			"%w: expected %s mime type, actual is %s",
			ErrUploadContractBroken, expectedType, mimeType,
		)
	}

	return nil
}
