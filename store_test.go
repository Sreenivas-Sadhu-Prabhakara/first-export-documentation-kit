package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/first-export-documentation-kit/internal/exportkit"
)

func TestOpenStoreCreatesNothingUntilSomethingIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kit.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("opening the store created the data file; looking at the tool should leave nothing behind")
	}
	var shipments int
	store.Read(func(k *exportkit.Kit) { shipments = len(k.Shipments) })
	if shipments != 0 {
		t.Errorf("a new store holds %d shipments", shipments)
	}
	if !filepath.IsAbs(store.Path()) {
		t.Errorf("the store path %q is not absolute", store.Path())
	}
}

func TestSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kit.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(k *exportkit.Kit) error {
		k.Exporter, k.Registrations = exportkit.SampleExporter()
		k.Params = exportkit.SampleParams()
		_, err := k.Put(exportkit.SampleShipment())
		return err
	}); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(k *exportkit.Kit) {
		s, ok := k.Find("EXAMPLE-001")
		if !ok {
			t.Fatal("the shipment did not survive a reload")
		}
		if s.InvoiceTotal() != 1_242_000 {
			t.Errorf("the total came back as %d", s.InvoiceTotal())
		}
		if k.Registrations.IEC != "AAAAA0000A" {
			t.Errorf("the registrations came back as %+v", k.Registrations)
		}
		if !k.Params.LUTValidTo.Equal(exportkit.MustDate("2027-03-31")) {
			t.Errorf("a parameter date came back as %s", k.Params.LUTValidTo)
		}
	})
}

func TestAFailedWriteChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kit.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(k *exportkit.Kit) error {
		_, err := k.Put(exportkit.SampleShipment())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// A rejected edit must not be saved, and must not leave the kit in a half
	// state either.
	if err := store.Write(func(k *exportkit.Kit) error {
		_, err := k.Put(exportkit.NewShipment(exportkit.India)) // no reference
		return err
	}); err == nil {
		t.Fatal("an invalid shipment was accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("a rejected edit changed the data file")
	}
}

func TestTheDataFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not mean the same thing here")
	}
	path := filepath.Join(t.TempDir(), "kit.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(k *exportkit.Kit) error {
		_, err := k.Put(exportkit.SampleShipment())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// It holds somebody's buyers, prices and registration numbers.
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file is mode %o, want 600", mode)
	}
}

func TestNoTemporaryFileIsLeftBehind(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := store.Write(func(k *exportkit.Kit) error {
			_, err := k.Put(exportkit.SampleShipment())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("a temporary file was left behind: %s", entry.Name())
		}
	}
	if len(entries) != 1 {
		t.Errorf("the directory holds %d files, want just the data file", len(entries))
	}
}

func TestABrokenDataFileIsReportedNotIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kit.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenStore(path)
	if err == nil {
		t.Fatal("a broken data file was opened as if it were fine; the tool would then overwrite it")
	}
	if !strings.Contains(err.Error(), "not valid JSON") {
		t.Errorf("the error reads %q", err)
	}
}

func TestAnEmptyDataFileStartsAnEmptyKit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kit.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("an empty file should start an empty kit: %v", err)
	}
	store.Read(func(k *exportkit.Kit) {
		if len(k.Shipments) != 0 {
			t.Error("an empty file produced shipments")
		}
		if k.Params.RealisationMonths != exportkit.DefaultRealisationMonths {
			t.Error("an empty file did not get the default parameters")
		}
	})
}
