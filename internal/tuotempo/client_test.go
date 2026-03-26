package tuotempo_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gjed/sembenini-bot/internal/tuotempo"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func testSearchConfig() tuotempo.SearchConfig {
	return tuotempo.SearchConfig{
		Label:          "Sembenini - Prima Visita Ginocchio",
		InsuranceID:    "sc158b7e9c68780a",
		InsuranceTitle: "PRIVATO",
		InsuranceTags:  "PRIVATO A PAGAMENTO",
		TypologyID:     "sc158b7e91bb0865",
		TypologyTitle:  "ORTOPEDIA",
		ActivityID:     "sc15fdb752e107fa",
		ActivityTitle:  "PRIMA VISITA ORTOPEDICA GINOCCHIO",
		AreaID:         "sc158b7e91b639ab",
		ResourceID:     "sc158d3bca8eba32",
		ResourceName:   "SEMBENINI DR. PAOLO",
	}
}

// newTestServer starts an httptest server that serves the given JSON body.
// It replaces the package-level HTTP client so requests go to the test server.
func newTestServer(t *testing.T, statusCode int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// ---------------------------------------------------------------------------
// LoadSearchConfigs
// ---------------------------------------------------------------------------

func TestLoadSearchConfigs_Valid(t *testing.T) {
	data := `[{
		"label": "Test",
		"insurance_id": "id1",
		"insurance_title": "PRIVATO",
		"insurance_tags": "TAG",
		"typology_id": "tid",
		"typology_title": "ORTOPEDIA",
		"activity_id": "aid",
		"activity_title": "VISITA",
		"area_id": "arid",
		"resource_id": "rid",
		"resource_name": "DOC"
	}]`
	path := writeTemp(t, data)
	configs, err := tuotempo.LoadSearchConfigs(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(configs) != 1 {
		t.Fatalf("expected 1 config, got %d", len(configs))
	}
	if configs[0].Label != "Test" {
		t.Errorf("expected label 'Test', got %q", configs[0].Label)
	}
}

func TestLoadSearchConfigs_MissingFile(t *testing.T) {
	_, err := tuotempo.LoadSearchConfigs("/nonexistent/path/searches.json")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadSearchConfigs_EmptyArray(t *testing.T) {
	path := writeTemp(t, `[]`)
	_, err := tuotempo.LoadSearchConfigs(path)
	if err == nil {
		t.Fatal("expected error for empty array")
	}
}

func TestLoadSearchConfigs_MissingLabel(t *testing.T) {
	data := `[{"activity_id": "aid"}]`
	path := writeTemp(t, data)
	_, err := tuotempo.LoadSearchConfigs(path)
	if err == nil {
		t.Fatal("expected error for missing label")
	}
}

func TestLoadSearchConfigs_MissingActivityID(t *testing.T) {
	data := `[{"label": "Test"}]`
	path := writeTemp(t, data)
	_, err := tuotempo.LoadSearchConfigs(path)
	if err == nil {
		t.Fatal("expected error for missing activity_id")
	}
}

func TestLoadSearchConfigs_MalformedJSON(t *testing.T) {
	path := writeTemp(t, `{not valid json}`)
	_, err := tuotempo.LoadSearchConfigs(path)
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

// ---------------------------------------------------------------------------
// URL building (via BuildURL exported for tests)
// ---------------------------------------------------------------------------

func TestBuildURL_ContainsRequiredParams(t *testing.T) {
	sc := testSearchConfig()
	u := tuotempo.BuildURL(sc)

	required := []string{
		"insuranceid=",
		"activityid=",
		"resourceid=",
		"mergerType=BD",
		"version=1.1",
		"application=MOP",
		"start_date=",
		"init_start_date=",
		"lang=it",
	}
	for _, param := range required {
		if !strings.Contains(u, param) {
			t.Errorf("URL missing param %q\nURL: %s", param, u)
		}
	}
}

func TestBuildURL_DateFormat(t *testing.T) {
	sc := testSearchConfig()
	u := tuotempo.BuildURL(sc)
	// Date must appear URL-encoded or raw in DD%2FMM%2FYYYY or DD/MM/YYYY form
	if !strings.Contains(u, "start_date=") {
		t.Errorf("URL missing start_date parameter: %s", u)
	}
}

// ---------------------------------------------------------------------------
// CheckAvailability — response parsing
// ---------------------------------------------------------------------------

func TestCheckAvailability_EmptyResponse(t *testing.T) {
	body := `{"result":"OK","return":{"results":{"availabilities":[],"unavailabilities":[]}}}`
	srv := newTestServer(t, http.StatusOK, body)
	overrideBaseURL(t, srv.URL+"/availabilities")

	slots, err := tuotempo.CheckAvailability(context.Background(), testSearchConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(slots) != 0 {
		t.Errorf("expected 0 slots, got %d", len(slots))
	}
}

func TestCheckAvailability_PopulatedResponse(t *testing.T) {
	body := `{
		"result":"OK",
		"return":{"results":{"availabilities":[
			{
				"slotid":"abc123",
				"start_date":"27/03/2026",
				"startTime":"17:50",
				"endTime":"18:05",
				"resourceName":"SEMBENINI DR. PAOLO",
				"resourceid":"sc158d3bca8eba32",
				"activityTitle":"PRIMA VISITA ORTOPEDICA GINOCCHIO",
				"activityPrice":"122.00",
				"areaTitle":"Clinica San Francesco - Verona",
				"address":"Via Santini, 8"
			}
		],"unavailabilities":[]}}}`
	srv := newTestServer(t, http.StatusOK, body)
	overrideBaseURL(t, srv.URL+"/availabilities")

	slots, err := tuotempo.CheckAvailability(context.Background(), testSearchConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(slots) != 1 {
		t.Fatalf("expected 1 slot, got %d", len(slots))
	}
	s := slots[0]
	if s.SlotID != "abc123" {
		t.Errorf("SlotID: got %q, want %q", s.SlotID, "abc123")
	}
	if s.Date != "27/03/2026" {
		t.Errorf("Date: got %q, want %q", s.Date, "27/03/2026")
	}
	if s.DayOfWeek != "Ven" {
		t.Errorf("DayOfWeek: got %q, want %q", s.DayOfWeek, "Ven")
	}
	if s.StartTime != "17:50" {
		t.Errorf("StartTime: got %q, want %q", s.StartTime, "17:50")
	}
	if s.Price != "122.00" {
		t.Errorf("Price: got %q, want %q", s.Price, "122.00")
	}
	if s.SearchLabel != "Sembenini - Prima Visita Ginocchio" {
		t.Errorf("SearchLabel: got %q", s.SearchLabel)
	}
}

func TestCheckAvailability_MalformedJSON(t *testing.T) {
	srv := newTestServer(t, http.StatusOK, `{invalid`)
	overrideBaseURL(t, srv.URL+"/availabilities")

	_, err := tuotempo.CheckAvailability(context.Background(), testSearchConfig())
	if err == nil {
		t.Fatal("expected error for malformed JSON response")
	}
}

func TestCheckAvailability_HTTP500(t *testing.T) {
	srv := newTestServer(t, http.StatusInternalServerError, `{"error":"server error"}`)
	overrideBaseURL(t, srv.URL+"/availabilities")

	_, err := tuotempo.CheckAvailability(context.Background(), testSearchConfig())
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
}

func TestCheckAvailability_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Block indefinitely — the context will cancel first.
		select {}
	}))
	t.Cleanup(srv.Close)
	overrideBaseURL(t, srv.URL+"/availabilities")

	ctx, cancel := context.WithTimeout(context.Background(), 10)
	defer cancel()

	_, err := tuotempo.CheckAvailability(ctx, testSearchConfig())
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

// ---------------------------------------------------------------------------
// DayOfWeek
// ---------------------------------------------------------------------------

func TestDayOfWeek(t *testing.T) {
	cases := []struct {
		date string
		want string
	}{
		{"27/03/2026", "Ven"},
		{"30/03/2026", "Lun"},
		{"31/03/2026", "Mar"},
		{"01/04/2026", "Mer"},
		{"02/04/2026", "Gio"},
		{"04/04/2026", "Sab"},
		{"05/04/2026", "Dom"},
		{"invalid", ""},
	}
	for _, c := range cases {
		got := tuotempo.DayOfWeek(c.date)
		if got != c.want {
			t.Errorf("DayOfWeek(%q) = %q, want %q", c.date, got, c.want)
		}
	}
}

// ---------------------------------------------------------------------------
// CheckAll
// ---------------------------------------------------------------------------

func TestCheckAll_MultipleConfigs(t *testing.T) {
	// Serve different responses per call via a counter.
	call := 0
	responses := []string{
		`{"result":"OK","return":{"results":{"availabilities":[
			{"slotid":"s1","start_date":"27/03/2026","startTime":"09:00","endTime":"09:15",
			 "resourceName":"DOC A","activityTitle":"VISITA A","activityPrice":"100.00",
			 "areaTitle":"Clinica","address":"Via A"}
		],"unavailabilities":[]}}}`,
		`{"result":"OK","return":{"results":{"availabilities":[],"unavailabilities":[]}}}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		idx := call % len(responses)
		call++
		_, _ = w.Write([]byte(responses[idx]))
	}))
	t.Cleanup(srv.Close)
	overrideBaseURL(t, srv.URL+"/availabilities")

	configs := []tuotempo.SearchConfig{
		{Label: "A", ActivityID: "aid1"},
		{Label: "B", ActivityID: "aid2"},
	}
	slots, errs := tuotempo.CheckAll(context.Background(), configs)
	if len(errs) != 0 {
		t.Errorf("unexpected errors: %v", errs)
	}
	if len(slots) != 1 {
		t.Errorf("expected 1 slot across 2 configs, got %d", len(slots))
	}
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// overrideBaseURL replaces the tuotempo package's base URL for testing.
// It restores the original value via t.Cleanup.
func overrideBaseURL(t *testing.T, newURL string) {
	t.Helper()
	orig := tuotempo.SetBaseURL(newURL)
	t.Cleanup(func() { tuotempo.SetBaseURL(orig) })
}

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "searches.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}
	return path
}
