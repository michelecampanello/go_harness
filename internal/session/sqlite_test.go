package session

import (
	"testing"
)

func TestListSessions(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir, "A")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, title := range []string{"prima", "seconda"} {
		if err := db.Save(&Session{Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	other, err := Open(dir, "B")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := other.Save(&Session{Title: "privata"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE sessions SET updated=1000"); err != nil {
		t.Fatal(err)
	}
	items, err := db.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Title != "seconda" || items[1].Title != "prima" || items[0].Updated.UnixMilli() != 1000 {
		t.Fatalf("elenco inatteso: %+v", items)
	}
}
