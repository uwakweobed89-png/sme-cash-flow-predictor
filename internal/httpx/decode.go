package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const maxBodyBytes = 1 << 20

var errInvalidBody = errors.New("invalid json body")

// DecodeJSON reads one JSON object, rejecting unknown fields, trailing data, a null body, and bodies over 1 MiB.
// Pass the returned error to WriteDecodeError; never echo it to the client.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		return err
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errInvalidBody
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errInvalidBody
	}
	return nil
}

// WriteDecodeError maps a DecodeJSON error to a fixed-message envelope: 413 for oversized bodies, 400 otherwise.
func WriteDecodeError(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		WriteError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body is too large.")
		return
	}
	WriteError(w, r, http.StatusBadRequest, "invalid_request", "Request body is not valid.")
}
