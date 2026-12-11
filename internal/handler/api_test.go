package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"study-blocks/internal/model"
	"study-blocks/internal/service"
	"study-blocks/internal/store"
)

func newTestAPIHandler(t *testing.T) *APIHandler {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ingest := service.NewIngestService(db, []model.Subject{{Name: "math", Color: "#111"}, {Name: "physics", Color: "#222"}})
	entry1, err := ingest.CreateEntry("2026-04-21", "math", 45, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	_, err = ingest.CreateEntry("2026-04-22", "physics", 20, time.Unix(200, 0))
	if err != nil {
		t.Fatal(err)
	}
	_ = entry1
	return NewAPIHandler(ingest, true)
}

func TestEntriesGET(t *testing.T) {
	h := newTestAPIHandler(t)
	mux := http.NewServeMux()
	h.Register(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/entries?from=2026-04-22&to=2026-04-22", nil)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.Code)
	}
	var entries []map[string]any
	if err := json.NewDecoder(res.Body).Decode(&entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d, want 1", len(entries))
	}
}

func TestEntriesGETEmptyRangeReturnsJSONArray(t *testing.T) {
	h := newTestAPIHandler(t)
	mux := http.NewServeMux()
	h.Register(mux)

	req := httptest.NewRequest(http.MethodGet, "/api/entries?from=2026-04-23&to=2026-05-22", nil)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusOK || strings.TrimSpace(res.Body.String()) != "[]" {
		t.Fatalf("status = %d, body = %q; want 200 with []", res.Code, res.Body.String())
	}
}

func TestClearLocalTestingRoute(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ingest := service.NewIngestService(db, []model.Subject{{Name: "math", Color: "#111"}})
	if _, err := ingest.CreateEntry("2026-04-22", "math", 30, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	h := NewAPIHandler(ingest, true)
	mux := http.NewServeMux()
	h.Register(mux)

	req := httptest.NewRequest(http.MethodPost, "/api/testing/clear", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", res.Code, res.Body.String())
	}

	entries, err := ingest.ListEntries("2026-04-01", "2026-04-30")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("len(entries) = %d, want 0", len(entries))
	}
}

func TestEntriesPOST(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ingest := service.NewIngestService(db, []model.Subject{{Name: "math", Color: "#111"}})
	h := NewAPIHandler(ingest, true)
	mux := http.NewServeMux()
	h.Register(mux)

	body := strings.NewReader(`{"date":"2026-04-22","subject":"math","minutes":30}`)
	req := httptest.NewRequest(http.MethodPost, "/api/entries", body)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 body=%s", res.Code, res.Body.String())
	}
}

func TestSubjectsPOST(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ingest := service.NewIngestService(db, []model.Subject{{Name: "math", Color: "#111"}})
	h := NewAPIHandler(ingest, true)
	mux := http.NewServeMux()
	h.Register(mux)

	req := httptest.NewRequest(http.MethodPost, "/api/subjects", strings.NewReader(`{"name":"physics"}`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 body=%s", res.Code, res.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/subjects", nil)
	listRes := httptest.NewRecorder()
	mux.ServeHTTP(listRes, listReq)
	if listRes.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", listRes.Code, listRes.Body.String())
	}
	var subjects []model.Subject
	if err := json.NewDecoder(listRes.Body).Decode(&subjects); err != nil {
		t.Fatal(err)
	}
	if len(subjects) != 2 || subjects[1].Name != "physics" {
		t.Fatalf("subjects = %#v, want physics appended", subjects)
	}
}

func TestTopicRenameRemoveAndRestore(t *testing.T) {
	h := newTestAPIHandler(t)
	mux := http.NewServeMux()
	h.Register(mux)
	request := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequest(method, path, strings.NewReader(body)))
		if res.Code != status {
			t.Fatalf("%s %s: got %d (%s), want %d", method, path, res.Code, res.Body, status)
		}
		return res
	}
	entries := func() []model.Entry {
		t.Helper()
		var all []model.Entry
		res := request(http.MethodGet, "/api/entries?from=2026-04-01&to=2026-04-30", "", http.StatusOK)
		if err := json.NewDecoder(res.Body).Decode(&all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	before := entries()
	request(http.MethodPatch, "/api/subjects/math", `{"name":"physics"}`, http.StatusBadRequest)
	request(http.MethodPatch, "/api/subjects/math", `{"name":"  "}`, http.StatusBadRequest)
	renamed := request(http.MethodPatch, "/api/subjects/math", `{"name":"  Algebra  "}`, http.StatusOK)
	var subject model.Subject
	if err := json.NewDecoder(renamed.Body).Decode(&subject); err != nil || subject.Name != "algebra" || subject.Color != "#111" {
		t.Fatalf("renamed subject = %#v, error = %v", subject, err)
	}
	before[0].Subject = "algebra"
	checkEntries := func() {
		t.Helper()
		if got := entries(); len(got) != 2 || got[0] != before[0] || got[1] != before[1] {
			t.Fatalf("entries changed: got %#v, want %#v", got, before)
		}
	}
	checkEntries()
	request(http.MethodDelete, "/api/subjects/math", "", http.StatusNotFound)
	request(http.MethodDelete, "/api/subjects/algebra", "", http.StatusNoContent)
	checkEntries()
	var subjects []model.Subject
	res := request(http.MethodGet, "/api/subjects", "", http.StatusOK)
	if err := json.NewDecoder(res.Body).Decode(&subjects); err != nil || len(subjects) != 2 || !subjects[0].Archived {
		t.Fatalf("archived list = %#v, error = %v", subjects, err)
	}
	entry := `{"date":"2026-04-23","subject":"algebra","minutes":30}`
	request(http.MethodPost, "/api/entries", entry, http.StatusBadRequest)
	request(http.MethodPost, "/api/subjects", `{"name":"algebra"}`, http.StatusCreated)
	checkEntries()
	request(http.MethodPost, "/api/entries", entry, http.StatusCreated)
}

func TestSubjectColorPATCH(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ingest := service.NewIngestService(db, []model.Subject{{Name: "math", Color: "#111"}})
	h := NewAPIHandler(ingest, true)
	mux := http.NewServeMux()
	h.Register(mux)

	req := httptest.NewRequest(http.MethodPatch, "/api/subjects/math", strings.NewReader(`{"color":"#abcdef"}`))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", res.Code, res.Body.String())
	}
	var subject model.Subject
	if err := json.NewDecoder(res.Body).Decode(&subject); err != nil {
		t.Fatal(err)
	}
	if subject.Color != "#abcdef" {
		t.Fatalf("color = %q, want #abcdef", subject.Color)
	}
}
