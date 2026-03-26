package tuotempo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

const (
	defaultBaseURL = "https://app.tuotempo.com/api/v3/tt_afea_san_francesco/availabilities"
	timeout        = 30 * time.Second
)

// baseURL is the TuoTempo endpoint. Overridable via SetBaseURL for tests.
var baseURL = defaultBaseURL

// SetBaseURL overrides the base URL used for HTTP requests and returns the
// previous value. Intended for testing only.
func SetBaseURL(u string) string {
	prev := baseURL
	baseURL = u
	return prev
}

// SearchConfig defines one availability search to perform.
type SearchConfig struct {
	Label          string `json:"label"`
	InsuranceID    string `json:"insurance_id"`
	InsuranceTitle string `json:"insurance_title"`
	InsuranceTags  string `json:"insurance_tags"`
	TypologyID     string `json:"typology_id"`
	TypologyTitle  string `json:"typology_title"`
	ActivityID     string `json:"activity_id"`
	ActivityTitle  string `json:"activity_title"`
	AreaID         string `json:"area_id"`
	ResourceID     string `json:"resource_id"`
	ResourceName   string `json:"resource_name"`
}

// Slot is a single available appointment slot.
type Slot struct {
	SlotID        string
	SearchLabel   string // from SearchConfig.Label
	Date          string // "DD/MM/YYYY"
	DayOfWeek     string // "Lunedì", "Venerdì", etc.
	StartTime     string // "HH:MM"
	EndTime       string // "HH:MM"
	ResourceName  string
	ActivityTitle string
	Price         string // "122.00"
	AreaTitle     string
	Address       string
}

// apiAvailability mirrors the JSON shape of one availability entry.
type apiAvailability struct {
	SlotID        string `json:"slotid"`
	StartDate     string `json:"start_date"`
	StartTime     string `json:"startTime"`
	EndTime       string `json:"endTime"`
	ResourceName  string `json:"resourceName"`
	ResourceID    string `json:"resourceid"`
	ActivityTitle string `json:"activityTitle"`
	ActivityPrice string `json:"activityPrice"`
	AreaTitle     string `json:"areaTitle"`
	Address       string `json:"address"`
}

// apiResponse mirrors the top-level JSON response.
type apiResponse struct {
	Result string `json:"result"`
	Return struct {
		Results struct {
			Availabilities []apiAvailability `json:"availabilities"`
		} `json:"results"`
	} `json:"return"`
}

var httpClient = &http.Client{Timeout: timeout}

// LoadSearchConfigs reads searches.json at path and validates it.
func LoadSearchConfigs(path string) ([]SearchConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var configs []SearchConfig
	if err := json.Unmarshal(data, &configs); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(configs) == 0 {
		return nil, fmt.Errorf("%s contains no search entries", path)
	}
	for i, c := range configs {
		if c.Label == "" {
			return nil, fmt.Errorf("search entry %d missing label", i)
		}
		if c.ActivityID == "" {
			return nil, fmt.Errorf("search entry %d (%q) missing activity_id", i, c.Label)
		}
	}
	return configs, nil
}

// CheckAvailability queries the TuoTempo API for one SearchConfig
// and returns any available slots.
func CheckAvailability(ctx context.Context, sc SearchConfig) ([]Slot, error) {
	u := BuildURL(sc)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", u, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP %d from TuoTempo", resp.StatusCode)
	}

	var ar apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	slots := make([]Slot, 0, len(ar.Return.Results.Availabilities))
	for _, a := range ar.Return.Results.Availabilities {
		slots = append(slots, Slot{
			SlotID:        a.SlotID,
			SearchLabel:   sc.Label,
			Date:          a.StartDate,
			DayOfWeek:     DayOfWeek(a.StartDate),
			StartTime:     a.StartTime,
			EndTime:       a.EndTime,
			ResourceName:  a.ResourceName,
			ActivityTitle: a.ActivityTitle,
			Price:         a.ActivityPrice,
			AreaTitle:     a.AreaTitle,
			Address:       a.Address,
		})
	}
	return slots, nil
}

// CheckAll fans out CheckAvailability for all configs concurrently.
// Returns all found slots and any non-fatal errors (as formatted strings).
func CheckAll(ctx context.Context, configs []SearchConfig) ([]Slot, []string) {
	type result struct {
		slots []Slot
		err   string
	}
	results := make([]result, len(configs))
	var wg sync.WaitGroup

	for i, sc := range configs {
		wg.Add(1)
		go func(idx int, cfg SearchConfig) {
			defer wg.Done()
			slots, err := CheckAvailability(ctx, cfg)
			if err != nil {
				results[idx] = result{err: fmt.Sprintf("%s: %v", cfg.Label, err)}
			} else {
				results[idx] = result{slots: slots}
			}
		}(i, sc)
	}
	wg.Wait()

	var allSlots []Slot
	var errs []string
	for _, r := range results {
		allSlots = append(allSlots, r.slots...)
		if r.err != "" {
			errs = append(errs, r.err)
		}
	}
	return allSlots, errs
}

// BuildURL constructs the TuoTempo availability URL for the given search config.
// Exported so tests can verify URL structure.
func BuildURL(sc SearchConfig) string {
	today := time.Now().Format("02/01/2006")

	q := url.Values{}
	// Search-specific params
	q.Set("insuranceid", sc.InsuranceID)
	q.Set("insurance_title", sc.InsuranceTitle)
	q.Set("insurance_tags", sc.InsuranceTags)
	q.Set("typologyid", sc.TypologyID)
	q.Set("typologyTitle", sc.TypologyTitle)
	q.Set("activityid", sc.ActivityID)
	q.Set("activityTitle", sc.ActivityTitle)
	q.Set("areaid", sc.AreaID)
	q.Set("resourceid", sc.ResourceID)
	q.Set("resourceName", sc.ResourceName)
	// Fixed params
	q.Set("mergerType", "BD")
	q.Set("bypass_availabilities_fallback", "false")
	q.Set("distance", "100")
	q.Set("version", "1.1")
	q.Set("application", "MOP")
	q.Set("client", "desktop")
	q.Set("lang", "it")
	// Dynamic params
	q.Set("start_date", today)
	q.Set("init_start_date", today)

	return baseURL + "?" + q.Encode()
}

// DayOfWeek returns the Italian abbreviated day name for a date in "DD/MM/YYYY" format.
// Returns empty string if parsing fails.
func DayOfWeek(date string) string {
	t, err := time.Parse("02/01/2006", date)
	if err != nil {
		return ""
	}
	days := map[time.Weekday]string{
		time.Monday:    "Lun",
		time.Tuesday:   "Mar",
		time.Wednesday: "Mer",
		time.Thursday:  "Gio",
		time.Friday:    "Ven",
		time.Saturday:  "Sab",
		time.Sunday:    "Dom",
	}
	return days[t.Weekday()]
}
