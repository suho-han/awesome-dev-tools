package analyticsserver

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func testLogZip(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("logs/oct-run.log")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"command":"oct agent-update","exit_code":1}` + "\n"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type reportPart struct {
	name, filename string
	data           []byte
}

func reportBody(t *testing.T, parts ...reportPart) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, p := range parts {
		h := make(textproto.MIMEHeader)
		disposition := `form-data; name="` + p.name + `"`
		if p.filename != "" {
			disposition += `; filename="` + p.filename + `"`
			h.Set("Content-Type", "application/zip")
		}
		h.Set("Content-Disposition", disposition)
		w, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(p.data)
	}
	_ = mw.Close()
	return buf.Bytes(), mw.FormDataContentType()
}

func reportPost(s *Service, body []byte, contentType string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/feedback/report", bytes.NewReader(body))
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("User-Agent", "metadata-sentinel")
	w := httptest.NewRecorder()
	s.IngestHandler().ServeHTTP(w, r)
	return w
}

func TestFeedbackReportStoresMessageAndLogs(t *testing.T) {
	s, _ := newService(t)
	logs := testLogZip(t)
	body, ct := reportBody(t, reportPart{name: "message", data: []byte("한글 피드백\nagent-update 실패")}, reportPart{name: "logs", filename: "oct-feedback.zip", data: logs})
	if w := reportPost(s, body, ct); w.Code != 202 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var id int64
	var message string
	var stored []byte
	if err := s.db.QueryRow("SELECT f.id, f.message, a.data FROM feedback f JOIN feedback_attachments a ON a.feedback_id = f.id").Scan(&id, &message, &stored); err != nil {
		t.Fatal(err)
	}
	if message != "한글 피드백\nagent-update 실패" || !bytes.Equal(stored, logs) {
		t.Fatalf("stored %q / %d bytes", message, len(stored))
	}
}

func TestFeedbackReportValidation(t *testing.T) {
	s, _ := newService(t)
	logs := testLogZip(t)
	msg := reportPart{name: "message", data: []byte("hi")}
	zipPart := reportPart{name: "logs", filename: "a.zip", data: logs}
	cases := map[string][]reportPart{
		"missing logs":     {msg},
		"missing message":  {zipPart},
		"reversed":         {zipPart, msg},
		"blank message":    {{name: "message", data: []byte(" \n")}, zipPart},
		"long message":     {{name: "message", data: []byte(strings.Repeat("a", maxFeedbackBytes+1))}, zipPart},
		"message as file":  {{name: "message", filename: "m.txt", data: []byte("hi")}, zipPart},
		"logs not file":    {msg, {name: "logs", data: logs}},
		"not a zip":        {msg, {name: "logs", filename: "a.zip", data: []byte("PK\x03\x04garbage")}},
		"extra part":       {msg, zipPart, {name: "ip", data: []byte("sentinel")}},
		"oversize logs":    {msg, {name: "logs", filename: "a.zip", data: append(append([]byte{}, logs...), make([]byte, maxReportLogBytes)...)}},
		"invalid utf8 msg": {{name: "message", data: []byte{0xff}}, zipPart},
	}
	for name, parts := range cases {
		t.Run(name, func(t *testing.T) {
			s.reportRate.count = 0 // isolate each case from the upload quota
			body, ct := reportBody(t, parts...)
			w := reportPost(s, body, ct)
			if w.Code != 400 && w.Code != 413 {
				t.Fatalf("%d %q", w.Code, w.Body.String())
			}
		})
	}
	if w := reportPost(s, []byte("x"), "application/json"); w.Code != 400 {
		t.Fatalf("json content type: %d", w.Code)
	}
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM feedback").Scan(&count); err != nil || count != 0 {
		t.Fatalf("stored %d rows: %v", count, err)
	}
}

func TestFeedbackReportRejectsLargeBodyAndRateLimits(t *testing.T) {
	s, _ := newService(t)
	r := httptest.NewRequest("POST", "/v1/feedback/report", bytes.NewReader(make([]byte, maxReportBodyBytes+1)))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	w := httptest.NewRecorder()
	s.IngestHandler().ServeHTTP(w, r)
	if w.Code != 413 {
		t.Fatalf("large body: %d", w.Code)
	}
	body, ct := reportBody(t, reportPart{name: "message", data: []byte("hi")}, reportPart{name: "logs", filename: "a.zip", data: testLogZip(t)})
	accepted := 1 // the oversized request above consumed one slot
	for i := 0; i < maxReportsPerMinute+2; i++ {
		if reportPost(s, body, ct).Code == 202 {
			accepted++
		}
	}
	if accepted != maxReportsPerMinute {
		t.Fatalf("accepted %d within a minute", accepted)
	}
	if w := feedbackPost(s, feedbackBody("text quota is separate")); w.Code != 202 {
		t.Fatalf("text feedback blocked by report quota: %d", w.Code)
	}
}

func TestPruneRemovesOldFeedbackAttachments(t *testing.T) {
	s, _ := newService(t)
	old := time.Now().UTC().Add(-91 * 24 * time.Hour).Format(time.RFC3339)
	if err := s.storeFeedbackReport(old, "old", testLogZip(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.storeFeedbackReport(time.Now().UTC().Format(time.RFC3339), "new", testLogZip(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(); err != nil {
		t.Fatal(err)
	}
	var feedbackRows, attachmentRows int
	_ = s.db.QueryRow("SELECT count(*) FROM feedback").Scan(&feedbackRows)
	_ = s.db.QueryRow("SELECT count(*) FROM feedback_attachments").Scan(&attachmentRows)
	if feedbackRows != 1 || attachmentRows != 1 {
		t.Fatalf("feedback=%d attachments=%d", feedbackRows, attachmentRows)
	}
}
