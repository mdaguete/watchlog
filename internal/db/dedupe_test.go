package db

import (
	"testing"

	"github.com/mdaguete/watchlog/internal/models"
)

func TestUpsertShow_DeduplicatesByExternalID(t *testing.T) {
	db := newTestDB(t)

	first, err := db.UpsertShow(models.Show{ExternalID: 100, Name: "Dup"})
	if err != nil {
		t.Fatalf("UpsertShow: %v", err)
	}
	second, err := db.UpsertShow(models.Show{ExternalID: 100, Name: "Dup Updated"})
	if err != nil {
		t.Fatalf("UpsertShow second: %v", err)
	}
	if first != second {
		t.Errorf("same external_id produced different ids: %d != %d", first, second)
	}
	var count int
	db.conn.QueryRow("SELECT COUNT(*) FROM shows WHERE external_id = 100").Scan(&count)
	if count != 1 {
		t.Errorf("shows with external_id=100 = %d, want 1", count)
	}
	got, _ := db.GetShow(first)
	if got.Name != "Dup Updated" {
		t.Errorf("name = %q, want updated", got.Name)
	}
}
