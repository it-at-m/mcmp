package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// pendingServerJobCiForTest builds the pending row which is registered before a
// quick discovery has delivered the server CI sys_id.
func pendingServerJobCiForTest(id int64) db.JobCi {
	return db.JobCi{
		ID:           id,
		SnowSysID:    "",
		SnowSysClass: new(snowClassServer),
	}
}

func TestFindServerJobCi_IgnoresPendingRow(t *testing.T) {
	t.Run("pending-Zeile wird übersprungen", func(t *testing.T) {
		job := &db.Job{
			JobCis: []db.JobCi{
				pendingServerJobCiForTest(1),
				{
					ID:           2,
					SnowSysID:    "server-sys-id",
					SnowSysClass: new(snowClassServer),
				},
			},
		}

		got := findServerJobCi(job)
		if got == nil {
			t.Fatal("findServerJobCi() = nil, want discovered server CI")
		}
		if got.ID != 2 {
			t.Fatalf("findServerJobCi().ID = %d, want 2", got.ID)
		}
		if got.SnowSysID != "server-sys-id" {
			t.Fatalf("findServerJobCi().SnowSysID = %q, want %q", got.SnowSysID, "server-sys-id")
		}
	})

	t.Run("nur pending-Zeile liefert nil", func(t *testing.T) {
		job := &db.Job{
			JobCis: []db.JobCi{pendingServerJobCiForTest(1)},
		}

		if got := findServerJobCi(job); got != nil {
			t.Fatalf("findServerJobCi() = %+v, want nil", got)
		}
	})

	t.Run("nil job liefert nil", func(t *testing.T) {
		if got := findServerJobCi(nil); got != nil {
			t.Fatalf("findServerJobCi(nil) = %+v, want nil", got)
		}
	})
}

func TestGetChangeCiSysIDs_IgnoresPendingRow(t *testing.T) {
	t.Run("pending-Zeile wird nicht an den Change übergeben", func(t *testing.T) {
		job := &db.Job{
			TaggingAction: new(db.TaggingActionServer),
			JobCis: []db.JobCi{
				pendingServerJobCiForTest(1),
				{
					ID:           2,
					SnowSysID:    "server-sys-id",
					SnowSysClass: new(snowClassServer),
				},
				{
					ID:           3,
					SnowSysID:    "vmware-sys-id",
					SnowSysClass: new("cmdb_ci_vmware_instance"),
				},
			},
		}

		got := getChangeCiSysIDs(job)
		want := []string{"server-sys-id"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("getChangeCiSysIDs() = %v, want %v", got, want)
		}
	})

	t.Run("nur pending-Zeile liefert keine CI", func(t *testing.T) {
		job := &db.Job{
			TaggingAction: new(db.TaggingActionServer),
			JobCis:        []db.JobCi{pendingServerJobCiForTest(1)},
		}

		if got := getChangeCiSysIDs(job); len(got) != 0 {
			t.Fatalf("getChangeCiSysIDs() = %v, want no IDs", got)
		}
	})
}

func TestTagJobCi_SkipsAlreadyTaggedCI(t *testing.T) {
	t.Run("bereits erfolgreich getaggtes CI wird übersprungen", func(t *testing.T) {
		jobCi := &db.JobCi{
			ID:            1,
			SnowSysID:     "server-sys-id",
			TaggingStatus: db.TaggingStatusSuccessful,
		}

		// nil-Clients belegen, dass weder MCMP noch ServiceNow aufgerufen werden.
		if err := tagJobCi(nil, nil, &db.Job{ID: 42}, jobCi); err != nil {
			t.Fatalf("tagJobCi() error = %v, want nil", err)
		}
		if jobCi.TaggingStatus != db.TaggingStatusSuccessful {
			t.Fatalf("TaggingStatus = %q, want %q", jobCi.TaggingStatus, db.TaggingStatusSuccessful)
		}
	})

	t.Run("nicht erfolgreich getaggtes CI wird nicht übersprungen", func(t *testing.T) {
		jobCi := &db.JobCi{
			ID:            2,
			SnowSysID:     "server-sys-id",
			TaggingStatus: db.TaggingStatusNew,
		}

		err := tagJobCi(nil, nil, &db.Job{ID: 42}, jobCi)
		if err == nil || !strings.Contains(err.Error(), "snowClient is not set") {
			t.Fatalf("tagJobCi() error = %v, want snowClient error", err)
		}
	})
}
