// Package fetch downloads a WoW Forever guild's members and their professions
// and turns them into the addon's file format.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/blizzard"
	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/savedvars"
	"golang.org/x/time/rate"
)

// CallsPerSecond keeps the app under Blizzard's limit of 36,000 calls an hour
// (Developer API Terms section 2.17), which is 10 a second on average.
const CallsPerSecond = 10

// Levels limits a fetch to members from Min to Max, both typed in by the user
// on the Settings tab. The zero value is off and fetches every member: the app
// never leaves a level out on its own judgement (operator, 2026-11-28: "it
// should be a setting, not by default").
type Levels struct {
	Min, Max int
}

// Skips reports whether a member of this level is outside the range.
func (l Levels) Skips(level int) bool {
	if l == (Levels{}) {
		return false
	}
	return level < l.Min || level > l.Max
}

// Progress is reported after each member.
type Progress struct {
	Guild   string `json:"guild"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Skipped int    `json:"skipped"`
	Failed  int    `json:"failed"`
}

// Result is one guild's fetch.
type Result struct {
	Guild      string
	Members    int
	Characters map[string]savedvars.Character // keyed "First Surname"
	// Skipped members are those the API has no data for (it answers 404),
	// with the roster's level.
	// The app does not guess why: low level, never logged out, opted out and
	// other causes all look the same from here (operator, 2026-11-21).
	Skipped []Skip
	// OutOfRange members are outside the user's level range and were not
	// asked for.
	OutOfRange []Skip
	// Failed members hit any other error; their message is kept.
	Failed []Failure
}

// Skip is a member the API has no data for. There is no reason field: the
// API gives none, and the app does not guess one.
type Skip struct {
	Name  string `json:"name"`
	Level int    `json:"level"` // from the roster
}

// Failure is a member whose fetch failed, with the error as the reason.
type Failure struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Guild fetches one guild's members within levels. A failure on one member
// does not stop the others; only a failure to read the roster is returned as
// an error.
func Guild(ctx context.Context, c *blizzard.Client, name, slug string, levels Levels, now time.Time, progress func(Progress)) (Result, error) {
	members, err := c.GuildRoster(ctx, slug)
	if err != nil {
		return Result{}, fmt.Errorf("guild %s: %w", name, err)
	}
	res := Result{Guild: name, Members: len(members), Characters: map[string]savedvars.Character{}}
	limit := rate.NewLimiter(CallsPerSecond, 1)
	// Each class's trees, fetched once per guild (at most one call a class).
	// A class whose list could not be read is kept as nil, so it is not asked
	// for again; its members get the trees the armory listed, without the
	// empty ones.
	classTrees := map[int][]blizzard.Tree{}
	for i, m := range members {
		// Checked here, not only on the API calls: a member skipped without a
		// call makes none, so Stop would otherwise run on through them and
		// the half-done fetch would be written.
		if err := ctx.Err(); err != nil {
			return res, err
		}
		report := func() {
			if progress != nil {
				progress(Progress{Guild: name, Done: i + 1, Total: len(members),
					Skipped: len(res.Skipped) + len(res.OutOfRange), Failed: len(res.Failed)})
			}
		}
		if levels.Skips(m.Level) {
			res.OutOfRange = append(res.OutOfRange, Skip{Name: m.FullName(), Level: m.Level})
			report()
			continue
		}
		ch, profs, specs, err := member(ctx, c, limit, m.Slug)
		if err == nil && len(specs) > 0 {
			if _, ok := classTrees[ch.ClassID]; !ok {
				classTrees[ch.ClassID], err = trees(ctx, c, limit, ch.ClassID)
			}
		}
		switch {
		case errors.Is(err, blizzard.ErrNotFound):
			res.Skipped = append(res.Skipped, Skip{Name: m.FullName(), Level: m.Level})
		case err != nil:
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			res.Failed = append(res.Failed, Failure{Name: m.FullName(), Reason: err.Error()})
		default:
			res.Characters[blizzard.JoinName(ch.Name, ch.Surname)] = Convert(ch, profs, specs, classTrees[ch.ClassID], now)
		}
		report()
	}
	return res, nil
}

// member makes up to three calls: profile, professions, specializations. A
// missing professions or specializations record (404) leaves that part empty;
// a missing profile is returned as ErrNotFound.
func member(ctx context.Context, c *blizzard.Client, limit *rate.Limiter, slug string) (blizzard.Character, []blizzard.Profession, []blizzard.Spec, error) {
	if err := limit.Wait(ctx); err != nil {
		return blizzard.Character{}, nil, nil, err
	}
	ch, err := c.Character(ctx, slug)
	if err != nil {
		return blizzard.Character{}, nil, nil, err
	}
	if err := limit.Wait(ctx); err != nil {
		return blizzard.Character{}, nil, nil, err
	}
	profs, err := c.Professions(ctx, slug)
	if err != nil && !errors.Is(err, blizzard.ErrNotFound) {
		return blizzard.Character{}, nil, nil, err
	}
	if err := limit.Wait(ctx); err != nil {
		return blizzard.Character{}, nil, nil, err
	}
	specs, err := c.Specializations(ctx, slug)
	if err != nil && !errors.Is(err, blizzard.ErrNotFound) {
		return blizzard.Character{}, nil, nil, err
	}
	return ch, profs, specs, nil
}

// trees fetches a class's talent trees. Only a stopped fetch is an error: any
// other failure gives nil, and the members fall back to the armory's own list.
func trees(ctx context.Context, c *blizzard.Client, limit *rate.Limiter, classID int) ([]blizzard.Tree, error) {
	if err := limit.Wait(ctx); err != nil {
		return nil, err
	}
	t, err := c.ClassTrees(ctx, classID)
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return t, nil
}

// Convert maps the API's character, professions and specializations to the
// addon's contract. classTrees is the character's class's trees in the game's
// order (nil when unknown).
func Convert(ch blizzard.Character, profs []blizzard.Profession, specs []blizzard.Spec, classTrees []blizzard.Tree, now time.Time) savedvars.Character {
	out := savedvars.Character{
		Name:      ch.Name,
		Level:     ch.Level,
		Class:     ClassToken(ch.ClassName),
		Race:      ch.RaceName,
		ItemLevel: ch.AverageItemLevel,
		LastLogin: ch.LastLoginMillis / 1000,
		UpdatedAt: now.Unix(),
	}
	for _, p := range profs {
		out.Professions = append(out.Professions, savedvars.Profession{
			ProfID: p.ID, Name: p.Name, SkillRank: p.Skill, SkillMax: p.MaxSkill, Recipes: p.RecipeIDs,
		})
	}
	for _, s := range specs {
		switch {
		case s.Active && out.Spec.Active == "":
			out.Spec.Active, out.Spec.ActiveID = s.Name, s.ID
			out.Spec.Trees = Trees(s.Trees, classTrees)
			out.Spec.Talents = talents(s.Talents)
		case !s.Active && out.Spec.Other == "":
			out.Spec.Other, out.Spec.OtherID = s.Name, s.ID
			out.Spec.OtherTrees = Trees(s.Trees, classTrees)
			out.Spec.OtherTalents = talents(s.Talents)
		}
	}
	return out
}

// talents copies a loadout's talents into the file's form.
func talents(in []blizzard.Talent) []savedvars.Talent {
	var out []savedvars.Talent
	for _, t := range in {
		out = append(out, savedvars.Talent{SpellID: t.SpellID, TalentID: t.TalentID, Rank: t.Rank})
	}
	return out
}

// Trees is a loadout's points in every one of its class's trees, in the
// class's order, with 0 for the trees the armory left out. Without the class's
// list, or when the loadout names a tree the list does not have, it is the
// armory's own list unchanged: never a guess at where a tree belongs.
func Trees(listed, classTrees []blizzard.Tree) []savedvars.Tree {
	points := map[int]int{}
	for _, t := range listed {
		points[t.ID] = t.Points
	}
	known := map[int]bool{}
	for _, t := range classTrees {
		known[t.ID] = true
	}
	src := classTrees
	for _, t := range listed {
		if !known[t.ID] {
			src = listed
			break
		}
	}
	var out []savedvars.Tree
	for _, t := range src {
		out = append(out, savedvars.Tree{Name: t.Name, Points: points[t.ID]})
	}
	return out
}

// ClassToken turns the API's English class name into the game's class token:
// "Hunter" -> "HUNTER", "Death Knight" -> "DEATHKNIGHT".
func ClassToken(name string) string {
	return strings.ToUpper(strings.ReplaceAll(name, " ", ""))
}
