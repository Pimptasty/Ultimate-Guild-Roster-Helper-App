package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Every size the shell asks for is drawn, at its own pixel size: the taskbar's
// unplated target sizes above all, whose absence left pinned buttons blank.
func TestWriteAssets(t *testing.T) {
	dir := t.TempDir()
	names, err := writeAssets(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{
		"Square44x44Logo.targetsize-24_altform-unplated.png":      {24, 24},
		"Square44x44Logo.targetsize-16_altform-lightunplated.png": {16, 16},
		"Square44x44Logo.targetsize-256.png":                      {256, 256},
		"Square44x44Logo.scale-200.png":                           {88, 88},
		"Square150x150Logo.scale-125.png":                         {187, 187},
		"Wide310x150Logo.scale-400.png":                           {1240, 600},
		"SplashScreen.scale-100.png":                              {620, 300},
		"StoreLogo.scale-150.png":                                 {75, 75},
	}
	for file, size := range want {
		if !slices.Contains(names, file) {
			t.Errorf("%s not written", file)
			continue
		}
		f, err := os.Open(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != size[0] || cfg.Height != size[1] {
			t.Errorf("%s is %dx%d, want %dx%d", file, cfg.Width, cfg.Height, size[0], size[1])
		}
	}
	// No unqualified copies: MakePri would see two candidates for one name.
	for _, l := range logos {
		if slices.Contains(names, l.name+".png") {
			t.Errorf("unqualified %s.png written", l.name)
		}
	}
	if n := len(names); n != len(logos)*len(scales)+3*len(targetSizes) {
		t.Errorf("%d files written", n)
	}
}

// The split into per-scale resource packs is removed, and a config without one
// is refused rather than packed with the split left in.
func TestOneIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "priconfig.xml")
	cfg := "<resources>\n<index/>\n<packaging>\n<autoResourcePackage qualifier=\"Scale\"/>\n</packaging>\n</resources>"
	if err := os.WriteFile(path, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := oneIndex(path); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if got := string(b); got != "<resources>\n<index/>\n\n</resources>" {
		t.Fatalf("config now %q", got)
	}
	if err := oneIndex(path); err == nil {
		t.Fatal("a config with no packaging section was accepted")
	}
}

// The icon fills the middle of a wide image and leaves the sides clear.
func TestFramedCentres(t *testing.T) {
	img := framed(310, 150)
	if _, _, _, a := img.At(5, 75).RGBA(); a != 0 {
		t.Error("left edge painted")
	}
	if _, _, _, a := img.At(155, 75).RGBA(); a == 0 {
		t.Error("centre not painted")
	}
}
