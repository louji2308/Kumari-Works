package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConnectorEndpoints(t *testing.T) {
	pilot := &App{Mode: "pilot"}
	test := &App{Mode: "test"}
	for _, c := range []struct {
		kind, endpoint string
	}{
		{"https_feed", "https://feeds.example.org/register.csv"},
		{"file_drop", "works.csv"},
		{"file_drop", "Works-2026.json"},
		{"postgres_view", ""},
	} {
		if msg := pilot.endpointProblem(c.kind, c.endpoint); msg != "" {
			t.Fatalf("%s %q refused: %s", c.kind, c.endpoint, msg)
		}
	}
	for _, c := range []struct {
		kind, endpoint string
	}{
		{"https_feed", "http://feeds.example.org/register.csv"},
		{"https_feed", "https://user:pw@feeds.example.org/register.csv"},
		{"https_feed", "https://feeds.example.org/register.csv?token=x"},
		{"https_feed", "https://feeds.example.org/register.csv#frag"},
		{"https_feed", "https:///register.csv"},
		{"file_drop", "../works.csv"},
		{"file_drop", "sub/works.csv"},
		{"file_drop", `sub\works.csv`},
		{"file_drop", "..csv"},
		{"file_drop", "works.exe"},
		{"file_drop", ""},
		{"postgres_view", "public.kumari_register"},
	} {
		if msg := pilot.endpointProblem(c.kind, c.endpoint); msg == "" {
			t.Fatalf("%s %q accepted", c.kind, c.endpoint)
		}
	}
	// Plain HTTP to loopback is accepted only in the isolated test mode, for the local harness feed.
	if msg := test.endpointProblem("https_feed", "http://127.0.0.1:18090/register.csv"); msg != "" {
		t.Fatal("test loopback feed refused: " + msg)
	}
	if msg := pilot.endpointProblem("https_feed", "http://127.0.0.1:18090/register.csv"); msg == "" {
		t.Fatal("pilot accepted plain HTTP")
	}
}

func TestFileDropReadsOnlyNamedRegularFiles(t *testing.T) {
	dir := t.TempDir()
	app := &App{Mode: "test", SourceDir: dir}
	if err := os.WriteFile(filepath.Join(dir, "works.csv"), []byte("a,b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if raw, code := app.fileSnapshot("works.csv"); code != "" || string(raw) != "a,b\n" {
		t.Fatalf("read %q %q", raw, code)
	}
	if _, code := app.fileSnapshot("absent.csv"); code != "FILE_MISSING" {
		t.Fatal("missing file: " + code)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.csv"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, code := app.fileSnapshot("folder.csv"); code != "FILE_MISSING" {
		t.Fatal("directory read: " + code)
	}
	if _, code := (&App{Mode: "test"}).fileSnapshot("works.csv"); code != "NOT_CONFIGURED" {
		t.Fatal("unconfigured folder: " + code)
	}
}
