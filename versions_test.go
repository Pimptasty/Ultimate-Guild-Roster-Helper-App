package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersionStampsAgree(t *testing.T) {
	stamps := []struct {
		file    string
		pattern string
	}{
		{"build/config.yml", `version: "([0-9.]+)" # The application version`},
		{"build/windows/info.json", `"file_version": "([0-9.]+)"`},
		{"build/windows/info.json", `"product_version": "([0-9.]+)"`},
		{"build/windows/info.json", `"FileVersion": "([0-9.]+)"`},
		{"build/windows/info.json", `"ProductVersion": "([0-9.]+)"`},
		{"build/windows/msix/app_manifest.xml", `Version="([0-9.]+)\.0"`},
		{"build/windows/msix/template.xml", `Version="([0-9.]+)\.0"`},
		{"build/windows/wails.exe.manifest", `name="com\.pimptasty\.ugrhelperapp" version="([0-9.]+)"`},
		{"build/windows/nsis/wails_tools.nsh", `INFO_PRODUCTVERSION "([0-9.]+)"`},
		{"build/darwin/Info.plist", `<key>CFBundleVersion</key>\s*<string>([0-9.]+)</string>`},
		{"build/darwin/Info.plist", `<key>CFBundleShortVersionString</key>\s*<string>([0-9.]+)</string>`},
		{"build/darwin/Info.dev.plist", `<key>CFBundleVersion</key>\s*<string>([0-9.]+)</string>`},
		{"build/darwin/Info.dev.plist", `<key>CFBundleShortVersionString</key>\s*<string>([0-9.]+)</string>`},
		{"build/linux/nfpm/nfpm.yaml", `(?m)^version: "([0-9.]+)"`},
	}
	var want string
	for _, s := range stamps {
		b, err := os.ReadFile(s.file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(s.pattern).FindSubmatch(b)
		if m == nil {
			t.Fatalf("%s: no version matching %s", s.file, s.pattern)
		}
		got := string(m[1])
		if want == "" {
			want = got
		}
		if got != want {
			t.Errorf("%s says %s, %s says %s", s.file, got, stamps[0].file, want)
		}
	}
	if strings.Count(want, ".") != 2 {
		t.Errorf("version %q is not major.minor.patch", want)
	}
}
