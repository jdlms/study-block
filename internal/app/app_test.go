package app

import (
	"path/filepath"
	"testing"

	"study-blocks/internal/model"
	"study-blocks/internal/service"
	"study-blocks/internal/store"
)

func TestStoredTopicEditsSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "topics.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	configured := model.SubjectsFromNames([]string{"math", "physics"})
	subjects, err := bootstrapSubjects(db, configured)
	if err != nil {
		t.Fatal(err)
	}
	ingest := service.NewIngestService(db, subjects)
	if _, err := ingest.RenameSubject("math", "algebra"); err != nil {
		t.Fatal(err)
	}
	if err := ingest.ArchiveSubject("physics"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	subjects, err = bootstrapSubjects(db, configured)
	if err != nil {
		t.Fatal(err)
	}
	if len(subjects) != 2 || subjects[0].Name != "algebra" || !subjects[1].Archived {
		t.Fatalf("topics after restart = %#v", subjects)
	}
}
