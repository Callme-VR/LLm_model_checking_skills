package store

import (
	"path/filepath"
	"testing"

	"jobpulse/internal/model"
)

func TestStoreCRUDAndPersistence(t *testing.T) {
	dataFile := filepath.Join(t.TempDir(), "apps.json")
	s, err := New(dataFile)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	created, err := s.Create(model.CreateApplicationRequest{
		Company:    "Hevo Data",
		Role:       "SDE I (Backend)",
		Status:     model.StatusApplied,
		Link:       "https://jobs.lever.co/hevodata/123",
		MatchScore: 91,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected generated ID")
	}

	reloaded, err := New(dataFile)
	if err != nil {
		t.Fatalf("reload New() error = %v", err)
	}
	got, err := reloaded.Get(created.ID)
	if err != nil {
		t.Fatalf("Get() after reload error = %v", err)
	}
	if got.Company != "Hevo Data" || got.MatchScore != 91 {
		t.Fatalf("unexpected reloaded item: %+v", got)
	}

	newStatus := model.StatusInterviewing
	updated, err := reloaded.Update(created.ID, model.UpdateApplicationRequest{Status: &newStatus})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Status != model.StatusInterviewing {
		t.Fatalf("expected status interviewing, got %s", updated.Status)
	}

	stats := reloaded.Stats()
	if stats.Total != 1 || stats.ActivePipelines != 1 || stats.AvgMatchScore != 91 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	if err := reloaded.Delete(created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := reloaded.Get(created.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
