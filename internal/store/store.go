package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	charmlog "github.com/charmbracelet/log"
	"github.com/gjed/sembenini-bot/internal/tuotempo"
	_ "modernc.org/sqlite"
)

// Store persists Telegram subscriber chat IDs and seen slot IDs in SQLite.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at path.
// The parent directory is created if it does not exist.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close releases the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// Subscribe adds chatID to subscribers. Idempotent.
func (s *Store) Subscribe(chatID int64) error {
	_, err := s.db.Exec(
		`INSERT OR IGNORE INTO subscribers (chat_id) VALUES (?)`, chatID,
	)
	if err != nil {
		return fmt.Errorf("subscribe %d: %w", chatID, err)
	}
	return nil
}

// Unsubscribe removes chatID from subscribers. No-op if not present.
func (s *Store) Unsubscribe(chatID int64) error {
	_, err := s.db.Exec(`DELETE FROM subscribers WHERE chat_id = ?`, chatID)
	if err != nil {
		return fmt.Errorf("unsubscribe %d: %w", chatID, err)
	}
	return nil
}

// IsSubscribed reports whether chatID is currently subscribed.
func (s *Store) IsSubscribed(chatID int64) (bool, error) {
	var count int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM subscribers WHERE chat_id = ?`, chatID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("is subscribed %d: %w", chatID, err)
	}
	return count > 0, nil
}

// ListSubscribers returns all subscribed chat IDs.
func (s *Store) ListSubscribers() ([]int64, error) {
	rows, err := s.db.Query(`SELECT chat_id FROM subscribers`)
	if err != nil {
		return nil, fmt.Errorf("query subscribers: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			charmlog.Error("closing query rows", "err", closeErr)
		}
	}()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan subscriber: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// FilterNewSlots returns only slots whose slotid is not already in seen_slots,
// and inserts the new ones atomically. This ensures deduplication across polls.
func (s *Store) FilterNewSlots(slots []tuotempo.Slot) ([]tuotempo.Slot, error) {
	if len(slots) == 0 {
		return nil, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// Collect IDs to check.
	ids := make([]string, len(slots))
	for i, sl := range slots {
		ids[i] = sl.SlotID
	}

	// Build a set of already-seen IDs.
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		var exists int
		if err = tx.QueryRow(`SELECT COUNT(*) FROM seen_slots WHERE slot_id = ?`, id).Scan(&exists); err != nil {
			return nil, fmt.Errorf("check seen slot %q: %w", id, err)
		}
		if exists > 0 {
			seen[id] = true
		}
	}

	// Filter to new slots and insert them.
	var newSlots []tuotempo.Slot
	for _, sl := range slots {
		if seen[sl.SlotID] {
			continue
		}
		newSlots = append(newSlots, sl)
		if _, err = tx.Exec(
			`INSERT OR IGNORE INTO seen_slots (slot_id, search_label) VALUES (?, ?)`,
			sl.SlotID, sl.SearchLabel,
		); err != nil {
			return nil, fmt.Errorf("insert seen slot %q: %w", sl.SlotID, err)
		}
	}

	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}
	return newSlots, nil
}

// CleanupOldSlots deletes seen_slots entries older than the given duration.
func (s *Store) CleanupOldSlots(olderThan time.Duration) error {
	cutoff := time.Now().Add(-olderThan)
	_, err := s.db.Exec(
		`DELETE FROM seen_slots WHERE first_seen < ?`,
		cutoff.UTC().Format("2006-01-02 15:04:05"),
	)
	if err != nil {
		return fmt.Errorf("cleanup old slots: %w", err)
	}
	return nil
}

// BackdateSlot sets first_seen of a slot to the given time.
// Intended for testing CleanupOldSlots only.
func (s *Store) BackdateSlot(slotID string, t time.Time) error {
	_, err := s.db.Exec(
		`UPDATE seen_slots SET first_seen = ? WHERE slot_id = ?`,
		t.UTC().Format("2006-01-02 15:04:05"), slotID,
	)
	return err
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		return fmt.Errorf("set WAL mode: %w", err)
	}
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS subscribers (
			chat_id       INTEGER PRIMARY KEY,
			subscribed_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS seen_slots (
			slot_id      TEXT PRIMARY KEY,
			search_label TEXT NOT NULL,
			first_seen   DATETIME DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}
