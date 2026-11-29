package wowpaths

import "testing"

func TestFirstGame(t *testing.T) {
	for _, tc := range []struct {
		names []string
		want  string
	}{
		{[]string{"explorer.exe", "Wow.exe"}, "Wow.exe"},
		{[]string{"WowClassic.exe"}, "WowClassic.exe"},
		{[]string{"WOWB.EXE"}, "WOWB.EXE"},
		{[]string{"Battle.net.exe", "Agent.exe", "BlizzardError.exe"}, ""},
		{nil, ""},
	} {
		if got := firstGame(tc.names); got != tc.want {
			t.Errorf("firstGame(%v) = %q, want %q", tc.names, got, tc.want)
		}
	}
}

// RunningGame reads the real process list; it must work on this machine
// whether or not WoW is open.
func TestRunningGameReadsProcessList(t *testing.T) {
	if _, err := RunningGame(); err != nil {
		t.Fatal(err)
	}
}
