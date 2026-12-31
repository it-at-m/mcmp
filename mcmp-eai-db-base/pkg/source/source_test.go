package source

import (
	"path/filepath"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
)

func TestSanitize(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"mariadb", "mariadb"},
		{"MS SQL Server", "ms_sql_server"},
		{"PostgreSQL", "postgresql"},
		{"  mysql  ", "mysql"},
		{"Oracle 19c!", "oracle_19c"},
		{"mssql-2022", "mssql-2022"},
		{"", "unknown"},
		{"   ", "unknown"},
		{"///", "unknown"},
	}

	for _, tc := range tests {
		if got := sanitize(tc.in); got != tc.want {
			t.Errorf("sanitize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFilename(t *testing.T) {
	tests := []struct {
		dbType    string
		exportDir string
		want      string
	}{
		{"mysql", "", "export_db_mysql.json"},
		{"MS SQL Server", "", "export_db_ms_sql_server.json"},
		{"mariadb", "/tmp/export", filepath.Join("/tmp/export", "export_db_mariadb.json")},
	}

	for _, tc := range tests {
		if got := Filename(tc.dbType, tc.exportDir); got != tc.want {
			t.Errorf("Filename(%q, %q) = %q, want %q", tc.dbType, tc.exportDir, got, tc.want)
		}
	}
}

// The source must be a JsonFileSource with the derived filename, the database
// type as hostname and Enabled set, so the runner's Active filter keeps it.
func TestNewDatabaseSource(t *testing.T) {
	src := NewDatabaseSource[int]("MS SQL Server", "/tmp/export", nil, nil, nil)

	fileSrc, ok := src.(*datasource.JsonFileSource[int])
	if !ok {
		t.Fatalf("expected *datasource.JsonFileSource[int], got %T", src)
	}
	if want := filepath.Join("/tmp/export", "export_db_ms_sql_server.json"); fileSrc.ExportFilename != want {
		t.Errorf("ExportFilename = %q, want %q", fileSrc.ExportFilename, want)
	}
	if fileSrc.Hostname != "MS SQL Server" {
		t.Errorf("Hostname = %q, want the raw database type", fileSrc.Hostname)
	}
	if !fileSrc.Enabled {
		t.Error("the single database source must always be enabled")
	}
}

func TestNewDatabaseSource_WithoutExportDir(t *testing.T) {
	src := NewDatabaseSource[int]("postgres", "", nil, nil, nil)

	fileSrc, ok := src.(*datasource.JsonFileSource[int])
	if !ok {
		t.Fatalf("expected *datasource.JsonFileSource[int], got %T", src)
	}
	if fileSrc.ExportFilename != "export_db_postgres.json" {
		t.Errorf("ExportFilename = %q, want the bare file name", fileSrc.ExportFilename)
	}
}
