package wowpaths

import (
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

// gameExecutables are the WoW client programs in the install folder:
// Wow.exe (retail and WoW Forever), WowClassic.exe (the Classic flavours),
// WowB.exe (beta) and WowT.exe (PTR). Under Wine the process carries the same
// name (not verified on Linux).
var gameExecutables = map[string]bool{
	"wow.exe": true, "wowclassic.exe": true, "wowb.exe": true, "wowt.exe": true,
}

// RunningGame returns the name of a running WoW client, or "" when none is
// running. The file must not be written while one is: the game overwrites it
// on logout.
func RunningGame() (string, error) {
	procs, err := process.Processes()
	if err != nil {
		return "", err
	}
	return firstGame(processNames(procs)), nil
}

// RunningGamePIDs returns the process ids of every running WoW client.
func RunningGamePIDs() ([]int32, error) {
	procs, err := process.Processes()
	if err != nil {
		return nil, err
	}
	var pids []int32
	for _, p := range procs {
		if n, err := p.Name(); err == nil && gameExecutables[strings.ToLower(n)] {
			pids = append(pids, p.Pid)
		}
	}
	return pids, nil
}

func processNames(procs []*process.Process) []string {
	names := make([]string, 0, len(procs))
	for _, p := range procs {
		// A process that exits mid-scan, or that we may not inspect, has no
		// name to give; skip it.
		if n, err := p.Name(); err == nil {
			names = append(names, n)
		}
	}
	return names
}

func firstGame(names []string) string {
	for _, n := range names {
		if gameExecutables[strings.ToLower(n)] {
			return n
		}
	}
	return ""
}
