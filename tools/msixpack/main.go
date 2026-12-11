package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/appicon"
)

type logo struct {
	name string
	w, h int
}

var logos = []logo{
	{"Square44x44Logo", 44, 44},
	{"Square150x150Logo", 150, 150},
	{"Wide310x150Logo", 310, 150},
	{"SplashScreen", 620, 300},
	{"StoreLogo", 50, 50},
}

var scales = []int{100, 125, 150, 200, 400}

var targetSizes = []int{16, 20, 24, 30, 32, 36, 40, 48, 60, 64, 72, 80, 96, 256}

func main() {
	manifest := flag.String("manifest", "", "the AppxManifest to package")
	exe := flag.String("exe", "", "the built program")
	name := flag.String("name", "ugrhelperapp.exe", "the program's file name in the package (the manifest's Executable)")
	out := flag.String("out", "", "the .msix to write")
	flag.Parse()
	if *manifest == "" || *exe == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := pack(*manifest, *exe, *name, *out); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s", *out)
}

func pack(manifest, exe, name, out string) error {
	makePri, err := sdkTool("makepri.exe")
	if err != nil {
		return err
	}
	makeAppx, err := sdkTool("makeappx.exe")
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "ugr-msix-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	layout := filepath.Join(work, "layout")
	if err := os.MkdirAll(layout, 0o755); err != nil {
		return err
	}
	if err := copyFile(manifest, filepath.Join(layout, "AppxManifest.xml")); err != nil {
		return err
	}
	if err := copyFile(exe, filepath.Join(layout, name)); err != nil {
		return err
	}
	if _, err := writeAssets(filepath.Join(layout, "Assets")); err != nil {
		return err
	}

	cfg := filepath.Join(work, "priconfig.xml")
	if err := run(makePri, "createconfig", "/cf", cfg, "/dq", "en-US", "/pv", "10.0.0", "/o"); err != nil {
		return err
	}
	if err := oneIndex(cfg); err != nil {
		return err
	}
	if err := run(makePri, "new", "/pr", layout, "/cf", cfg,
		"/mn", filepath.Join(layout, "AppxManifest.xml"),
		"/of", filepath.Join(layout, "resources.pri"), "/o"); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return run(makeAppx, "pack", "/o", "/d", layout, "/p", out)
}

var packagingSection = regexp.MustCompile(`(?s)<packaging>.*?</packaging>`)

func oneIndex(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !packagingSection.Match(b) {
		return fmt.Errorf("%s has no <packaging> section to remove: MakePri's config format changed", path)
	}
	return os.WriteFile(path, packagingSection.ReplaceAll(b, nil), 0o644)
}

func writeAssets(dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var names []string
	put := func(file string, img image.Image) error {
		names = append(names, file)
		return writePNG(filepath.Join(dir, file), img)
	}
	for _, l := range logos {
		for _, sc := range scales {
			w, h := l.w*sc/100, l.h*sc/100
			if err := put(fmt.Sprintf("%s.scale-%d.png", l.name, sc), framed(w, h)); err != nil {
				return nil, err
			}
		}
	}
	for _, ts := range targetSizes {
		for _, form := range []string{"", "_altform-unplated", "_altform-lightunplated"} {
			if err := put(fmt.Sprintf("Square44x44Logo.targetsize-%d%s.png", ts, form), appicon.Icon(ts)); err != nil {
				return nil, err
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

func framed(w, h int) *image.RGBA {
	s := min(w, h)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	appicon.Draw(dst, float32(w-s)/2, float32(h-s)/2, float32(s))
	return dst
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func run(tool string, args ...string) error {
	cmd := exec.Command(tool, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", filepath.Base(tool), args[0], err)
	}
	return nil
}

func sdkTool(name string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramFiles(x86)"), "Windows Kits", "10", "bin", "10.*", "x64", name))
	if len(matches) == 0 {
		return "", errors.New(name + " not found: install the Windows SDK")
	}
	sort.Strings(matches)
	return matches[len(matches)-1], nil
}
