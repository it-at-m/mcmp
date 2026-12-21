package main

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// iso8601MillisLayout entspricht dem in formatChangeDate verwendeten Layout.
const iso8601MillisLayout = "2006-01-02T15:04:05.000Z"

func TestEnsureTrailingSlash(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"ohne Slash", "/api/v1", "/api/v1/"},
		{"mit Slash", "/api/v1/", "/api/v1/"},
		{"mit Leerzeichen", "  /api/v1  ", "/api/v1/"},
		{"leerer String", "", "/"},
		{"nur Leerzeichen", "   ", "/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ensureTrailingSlash(tt.in); got != tt.want {
				t.Errorf("ensureTrailingSlash(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestGetApplicationAserviceSysID(t *testing.T) {
	tests := []struct {
		name string
		job  *db.Job
		want string
	}{
		{
			name: "Appservice ist nil",
			job:  &db.Job{},
			want: "",
		},
		{
			name: "Appservice ohne SysID",
			job:  &db.Job{Appservice: &db.Appservice{}},
			want: "",
		},
		{
			name: "Appservice mit SysID",
			job:  &db.Job{Appservice: &db.Appservice{SysID: "abc123"}},
			want: "abc123",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := getApplicationAserviceSysID(tt.job); got != tt.want {
				t.Errorf("getApplicationAserviceSysID() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFormatChangeDate(t *testing.T) {
	t.Run("konkretes Datum", func(t *testing.T) {
		d := time.Date(2024, 5, 1, 12, 30, 45, 123456789, time.UTC)

		got := formatChangeDate(&d)

		if want := "2024-05-01T12:30:45.123Z"; got != want {
			t.Errorf("formatChangeDate(%v) = %q, want %q", d, got, want)
		}
	})

	t.Run("Nullzeit", func(t *testing.T) {
		d := time.Time{}

		got := formatChangeDate(&d)

		if want := "0001-01-01T00:00:00.000Z"; got != want {
			t.Errorf("formatChangeDate(zero) = %q, want %q", got, want)
		}
	})

	t.Run("nil verwendet aktuelle Zeit", func(t *testing.T) {
		before := time.Now().In(berlinLocation)
		got := formatChangeDate(nil)
		after := time.Now().In(berlinLocation)

		// Das Layout enthält ein literales "Z", daher in Berliner Zeit parsen.
		parsed, err := time.ParseInLocation(iso8601MillisLayout, got, berlinLocation)
		if err != nil {
			t.Fatalf("formatChangeDate(nil) = %q ist nicht parsebar: %v", got, err)
		}

		if parsed.Before(before.Add(-time.Second)) || parsed.After(after.Add(time.Second)) {
			t.Errorf("formatChangeDate(nil) = %q liegt nicht zwischen %v und %v", got, before, after)
		}
	})
}

func TestReplaceVariables(t *testing.T) {
	tests := []struct {
		name         string
		message      *string
		errorMessage string
		want         string
	}{
		{
			name:         "nil Template",
			message:      nil,
			errorMessage: "boom",
			want:         "",
		},
		{
			name:         "leeres Template",
			message:      new(string),
			errorMessage: "boom",
			want:         "",
		},
		{
			name:         "Template ohne Platzhalter",
			message:      new("Alles gut"),
			errorMessage: "boom",
			want:         "Alles gut",
		},
		{
			name:         "ein Platzhalter",
			message:      new("Fehler: ${error}"),
			errorMessage: "boom",
			want:         "Fehler: boom",
		},
		{
			name:         "mehrere Platzhalter",
			message:      new("${error} - ${error}"),
			errorMessage: "boom",
			want:         "boom - boom",
		},
		{
			name:         "Sonderzeichen im Fehlertext",
			message:      new("${error}"),
			errorMessage: "$1 $2 \\n",
			want:         "$1 $2 \\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := replaceVariables(tt.message, tt.errorMessage)

			if got == nil {
				t.Fatal("replaceVariables() lieferte nil, erwartet wurde ein nicht-nil Pointer")
			}
			if *got != tt.want {
				t.Errorf("replaceVariables() = %q, want %q", *got, tt.want)
			}
		})
	}
}

func TestUpdateAwxJobDates(t *testing.T) {
	started := time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	finished := time.Date(2024, 5, 1, 11, 0, 0, 0, time.UTC)

	t.Run("Start und Ende gesetzt", func(t *testing.T) {
		job := &db.AwxJob{}

		updateAwxJobDates(job, started, finished)

		if job.AwxStartDate == nil {
			t.Fatal("AwxStartDate ist nil, erwartet wurde ein Wert")
		}
		if !job.AwxStartDate.Equal(started) {
			t.Errorf("AwxStartDate = %v, want %v", job.AwxStartDate, started)
		}
		if job.AwxStartDate.Location().String() != berlinLocation.String() {
			t.Errorf("AwxStartDate Location = %q, want %q", job.AwxStartDate.Location(), berlinLocation)
		}

		if job.AwxEndDate == nil {
			t.Fatal("AwxEndDate ist nil, erwartet wurde ein Wert")
		}
		if !job.AwxEndDate.Equal(finished) {
			t.Errorf("AwxEndDate = %v, want %v", job.AwxEndDate, finished)
		}
		if job.AwxEndDate.Location().String() != berlinLocation.String() {
			t.Errorf("AwxEndDate Location = %q, want %q", job.AwxEndDate.Location(), berlinLocation)
		}
	})

	t.Run("Startzeit ist zero", func(t *testing.T) {
		job := &db.AwxJob{}

		updateAwxJobDates(job, time.Time{}, finished)

		if job.AwxStartDate != nil {
			t.Errorf("AwxStartDate = %v, want nil", job.AwxStartDate)
		}
		if job.AwxEndDate == nil || !job.AwxEndDate.Equal(finished) {
			t.Errorf("AwxEndDate = %v, want %v", job.AwxEndDate, finished)
		}
	})

	t.Run("Endzeit ist zero verwendet aktuelle Zeit", func(t *testing.T) {
		job := &db.AwxJob{}

		before := time.Now()
		updateAwxJobDates(job, started, time.Time{})
		after := time.Now()

		if job.AwxStartDate == nil || !job.AwxStartDate.Equal(started) {
			t.Errorf("AwxStartDate = %v, want %v", job.AwxStartDate, started)
		}
		if job.AwxEndDate == nil {
			t.Fatal("AwxEndDate ist nil, erwartet wurde die aktuelle Zeit")
		}
		if job.AwxEndDate.Before(before.Add(-time.Second)) || job.AwxEndDate.After(after.Add(time.Second)) {
			t.Errorf("AwxEndDate = %v liegt nicht zwischen %v und %v", job.AwxEndDate, before, after)
		}
	})
}

func TestIsUUID(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"gültige UUID", "123e4567-e89b-12d3-a456-426614174000", true},
		{"gültige UUID in Großbuchstaben", "123E4567-E89B-12D3-A456-426614174000", true},
		{"leerer String", "", false},
		{"beliebiger Text", "not-a-uuid", false},
		{"zu kurz", "123e4567", false},
		{"ungültige Zeichen", "xyz4567-e89b-12d3-a456-426614174000", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isUUID(tt.in); got != tt.want {
				t.Errorf("isUUID(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestStripANSI(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"ohne ANSI", "normaler Text", "normaler Text"},
		{"einfache Farbe", "\x1b[31mFehler\x1b[0m", "Fehler"},
		{"mehrere Sequenzen", "\x1b[1;31mfett-rot\x1b[0m und \x1b[32mgrün\x1b[0m", "fett-rot und grün"},
		{"Klammern ohne ESC", "[INFO] Test", "[INFO] Test"},
		{"leerer String", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stripANSI(tt.in); got != tt.want {
				t.Errorf("stripANSI(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestMapAwxRawStatus(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want db.AwxStatus
	}{
		{"successful", "successful", db.AwxStatusSuccessful},
		{"failed", "failed", db.AwxStatusFailed},
		{"error", "error", db.AwxStatusError},
		{"canceled", "canceled", db.AwxStatusCanceled},
		{"pending wird zu running", "pending", db.AwxStatusRunning},
		{"waiting wird zu running", "waiting", db.AwxStatusRunning},
		{"new wird zu running", "new", db.AwxStatusRunning},
		{"running bleibt running", "running", db.AwxStatusRunning},
		{"leerer Status wird zu running", "", db.AwxStatusRunning},
		{"Großschreibung wird nicht erkannt", "Successful", db.AwxStatusRunning},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mapAwxRawStatus(tt.raw); got != tt.want {
				t.Errorf("mapAwxRawStatus(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestBuildChangeShortDescription(t *testing.T) {
	t.Run("mit Username", func(t *testing.T) {
		got := buildChangeShortDescription("jdoe", "Server neustarten")

		if want := "[MCMP] jdoe : Server neustarten"; got != want {
			t.Errorf("buildChangeShortDescription() = %q, want %q", got, want)
		}
	})

	t.Run("ohne Username", func(t *testing.T) {
		got := buildChangeShortDescription("", "Server neustarten")

		if want := "[MCMP] Server neustarten"; got != want {
			t.Errorf("buildChangeShortDescription() = %q, want %q", got, want)
		}
	})

	t.Run("exakt maximale Länge wird nicht gekürzt", func(t *testing.T) {
		prefix := "[MCMP] jdoe : "
		text := strings.Repeat("a", maxChangeShortDescriptionLen-len(prefix))

		got := buildChangeShortDescription("jdoe", text)

		if want := prefix + text; got != want {
			t.Errorf("buildChangeShortDescription() = %q, want %q", got, want)
		}
		if n := utf8.RuneCountInString(got); n != maxChangeShortDescriptionLen {
			t.Errorf("Länge = %d, want %d", n, maxChangeShortDescriptionLen)
		}
	})

	t.Run("zu lange Beschreibung wird gekürzt", func(t *testing.T) {
		text := strings.Repeat("a", maxChangeShortDescriptionLen+50)

		got := buildChangeShortDescription("jdoe", text)

		if n := utf8.RuneCountInString(got); n != maxChangeShortDescriptionLen {
			t.Errorf("Länge = %d, want %d", n, maxChangeShortDescriptionLen)
		}
		if !strings.HasSuffix(got, "...") {
			t.Errorf("buildChangeShortDescription() = %q, erwartet wurde das Suffix %q", got, "...")
		}
		if !strings.HasPrefix(got, "[MCMP] jdoe : ") {
			t.Errorf("buildChangeShortDescription() = %q, erwartet wurde das Präfix %q", got, "[MCMP] jdoe : ")
		}
	})
}

func TestTruncateString(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		maxLen int
		want   string
	}{
		{"kürzer als Limit", "abc", 5, "abc"},
		{"exakt am Limit", "abcde", 5, "abcde"},
		{"ein Zeichen zu lang", "abcdef", 5, "ab..."},
		{"deutlich zu lang", "abcdefghij", 8, "abcde..."},
		{"leerer String", "", 10, ""},
		{"Multibyte am Limit", "äöüß", 4, "äöüß"},
		{"Multibyte zu lang", "äöüßx", 4, "ä..."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncateString(tt.in, tt.maxLen)

			if got != tt.want {
				t.Errorf("truncateString(%q, %d) = %q, want %q", tt.in, tt.maxLen, got, tt.want)
			}
			if !utf8.ValidString(got) {
				t.Errorf("truncateString(%q, %d) = %q ist kein valides UTF-8", tt.in, tt.maxLen, got)
			}
		})
	}
}
