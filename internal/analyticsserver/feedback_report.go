package analyticsserver

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"time"
)

const (
	// maxReportLogBytes is the largest log zip `oct feedback` may upload.
	maxReportLogBytes = 1 << 20
	// maxReportBodyBytes leaves room for the message and multipart framing.
	maxReportBodyBytes = maxReportLogBytes + 16*1024
	// maxReportZipEntries bounds the archive's central directory.
	maxReportZipEntries = 64
	// maxReportsPerMinute keeps log uploads far below the text quota: each
	// can be ~1 MiB.
	maxReportsPerMinute = 10
)

// ingestFeedbackReport stores a feedback message together with the redacted
// log zip produced by `oct feedback`. The request is multipart/form-data with
// exactly two parts in order: "message" (text) and "logs" (application/zip).
// Like plain feedback, only the submitted content is retained, never HTTP
// metadata.
func (s *Service) ingestFeedbackReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.reportRate.allow() {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	invalid := func() { http.Error(w, "invalid feedback", http.StatusBadRequest) }
	if r.ContentLength > maxReportBodyBytes {
		http.Error(w, "feedback too large", http.StatusRequestEntityTooLarge)
		return
	}
	if r.ContentLength == 0 {
		invalid()
		return
	}
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		invalid()
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxReportBodyBytes+1))
	if err != nil {
		invalid()
		return
	}
	if len(body) > maxReportBodyBytes {
		http.Error(w, "feedback too large", http.StatusRequestEntityTooLarge)
		return
	}
	message, logs, err := parseFeedbackReport(body, params["boundary"])
	if err != nil {
		invalid()
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.storeFeedbackReport(now, message, logs); err != nil {
		http.Error(w, "storage unavailable", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func parseFeedbackReport(body []byte, boundary string) (string, []byte, error) {
	errInvalid := errors.New("invalid report")
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	readPart := func(name string, wantFile bool, limit int) ([]byte, error) {
		part, err := mr.NextRawPart()
		if err != nil {
			return nil, errInvalid
		}
		defer part.Close()
		if part.FormName() != name || (part.FileName() != "") != wantFile {
			return nil, errInvalid
		}
		data, err := io.ReadAll(io.LimitReader(part, int64(limit)+1))
		if err != nil || len(data) > limit {
			return nil, errInvalid
		}
		return data, nil
	}
	rawMessage, err := readPart("message", false, maxFeedbackBytes)
	if err != nil {
		return "", nil, err
	}
	message := string(rawMessage)
	if !validFeedbackMessage(message) {
		return "", nil, errInvalid
	}
	logs, err := readPart("logs", true, maxReportLogBytes)
	if err != nil {
		return "", nil, err
	}
	if !validLogZip(logs) {
		return "", nil, errInvalid
	}
	if _, err := mr.NextRawPart(); err != io.EOF {
		return "", nil, errInvalid
	}
	return message, logs, nil
}

// validLogZip checks the archive's structure without extracting it, so a
// compression bomb costs nothing here.
func validLogZip(data []byte) bool {
	if len(data) < 4 || !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return false
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) == 0 || len(zr.File) > maxReportZipEntries {
		return false
	}
	return true
}

func (s *Service) storeFeedbackReport(receivedAt, message string, logs []byte) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec("INSERT INTO feedback(received_at,message) VALUES(?,?)", receivedAt, message)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO feedback_attachments(feedback_id,received_at,data) VALUES(?,?,?)", id, receivedAt, logs); err != nil {
		return err
	}
	return tx.Commit()
}
