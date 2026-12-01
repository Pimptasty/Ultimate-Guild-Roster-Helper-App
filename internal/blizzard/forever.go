package blizzard

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// The shapes below are what the Forever API returned on 2026-11-20 (saved by
// live_test.go; trimmed copies are in testdata/). Only the fields the app uses
// are decoded.

// idRef is an object carrying a numeric id, e.g. {"key":{...},"id":3}.
type idRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// RosterMember is one guild member as the roster lists them.
type RosterMember struct {
	Name    string // first name
	Surname string
	Slug    string // "first-surname", the character's path in the API
	Level   int
	ClassID int
	RaceID  int
	Rank    int // 0 is the guild master
}

// FullName is how the game shows the member: first name, a space, surname.
func (m RosterMember) FullName() string {
	return JoinName(m.Name, m.Surname)
}

// JoinName joins a Forever first name and surname the way the game and the
// API's name_search field show them ("Araglas Swiftstrider").
func JoinName(first, surname string) string {
	if surname == "" {
		return first
	}
	return first + " " + surname
}

type rosterReply struct {
	Members []struct {
		Character struct {
			Name          string `json:"name"`
			Surname       string `json:"surname"`
			Slug          string `json:"slug"`
			Level         int    `json:"level"`
			PlayableClass idRef  `json:"playable_class"`
			PlayableRace  idRef  `json:"playable_race"`
		} `json:"character"`
		Rank int `json:"rank"`
	} `json:"members"`
}

// GuildRoster lists a Forever guild's members. A guild slug that matches no
// guild is ErrNotFound.
func (c *Client) GuildRoster(ctx context.Context, guildSlug string) ([]RosterMember, error) {
	var r rosterReply
	if err := c.Get(ctx, GuildRosterPath(guildSlug), c.ProfileNamespace(), &r); err != nil {
		return nil, err
	}
	out := make([]RosterMember, 0, len(r.Members))
	for _, m := range r.Members {
		ch := m.Character
		out = append(out, RosterMember{
			Name: ch.Name, Surname: ch.Surname, Slug: ch.Slug, Level: ch.Level,
			ClassID: ch.PlayableClass.ID, RaceID: ch.PlayableRace.ID, Rank: m.Rank,
		})
	}
	return out, nil
}

// Character is the part of a character's profile the addon's file uses.
type Character struct {
	Name             string
	Surname          string
	Level            int
	ClassID          int
	ClassName        string // English, e.g. "Hunter"
	RaceName         string // English, e.g. "Human"
	AverageItemLevel int
	LastLoginMillis  int64
}

type characterReply struct {
	Name             string `json:"name"`
	Surname          string `json:"surname"`
	Level            int    `json:"level"`
	CharacterClass   idRef  `json:"character_class"`
	Race             idRef  `json:"race"`
	AverageItemLevel int    `json:"average_item_level"`
	LastLogin        int64  `json:"last_login_timestamp"`
}

// Character fetches a character's profile by slug. A character the API has no
// data for is ErrNotFound; the API does not say why.
func (c *Client) Character(ctx context.Context, slug string) (Character, error) {
	var r characterReply
	if err := c.Get(ctx, CharacterPath(slug), c.ProfileNamespace(), &r); err != nil {
		return Character{}, err
	}
	return Character{
		Name: r.Name, Surname: r.Surname, Level: r.Level,
		ClassID: r.CharacterClass.ID, ClassName: r.CharacterClass.Name, RaceName: r.Race.Name,
		AverageItemLevel: r.AverageItemLevel, LastLoginMillis: r.LastLogin,
	}, nil
}

// Profession is one profession a character knows.
type Profession struct {
	ID        int // the skill line id, e.g. 165 Leatherworking
	Name      string
	Skill     int
	MaxSkill  int
	Primary   bool
	RecipeIDs []int // the API's recipe ids (not spell ids)
}

type professionEntry struct {
	Profession idRef `json:"profession"`
	Tiers      []struct {
		SkillPoints    int     `json:"skill_points"`
		MaxSkillPoints int     `json:"max_skill_points"`
		KnownRecipes   []idRef `json:"known_recipes"`
	} `json:"tiers"`
}

type professionsReply struct {
	Primaries   []professionEntry `json:"primaries"`
	Secondaries []professionEntry `json:"secondaries"`
}

// Professions fetches a character's professions by slug.
func (c *Client) Professions(ctx context.Context, slug string) ([]Profession, error) {
	var r professionsReply
	if err := c.Get(ctx, ProfessionsPath(slug), c.ProfileNamespace(), &r); err != nil {
		return nil, err
	}
	out := make([]Profession, 0, len(r.Primaries)+len(r.Secondaries))
	for _, group := range []struct {
		entries []professionEntry
		primary bool
	}{{r.Primaries, true}, {r.Secondaries, false}} {
		for _, e := range group.entries {
			p := Profession{ID: e.Profession.ID, Name: e.Profession.Name, Primary: group.primary}
			// Forever returned one tier per profession. Should there be more
			// (retail splits by expansion), the highest skill cap wins and the
			// recipes of every tier are kept.
			for _, t := range e.Tiers {
				if t.MaxSkillPoints >= p.MaxSkill {
					p.Skill, p.MaxSkill = t.SkillPoints, t.MaxSkillPoints
				}
				for _, rec := range t.KnownRecipes {
					p.RecipeIDs = append(p.RecipeIDs, rec.ID)
				}
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// Spec is the specialization of one talent loadout: the talent tree with the
// most points spent.
type Spec struct {
	ID      int
	Name    string
	Active  bool     // the loadout in use
	Trees   []Tree   // every tree the API lists for the loadout, in its order
	Talents []Talent // every talent with a rank, tree by tree in the API's order
}

// Talent is one talent a loadout has points in. Forever lists only talents
// with a rank above 0. SpellID is one id per talent, the same at every rank
// (live probe TestLiveTalents, 2026-11-24: Careful Aim is spell 1223984 at
// rank 2 and at rank 5); TalentID is the armory's own talent id.
type Talent struct {
	TalentID int
	SpellID  int
	Rank     int
}

// Tree is one talent tree. Points is what a loadout spent in it; a class's
// tree list (ClassTrees) leaves it 0.
//
// Forever lists only the trees a loadout has points in, in the game's tree
// order, and leaves out the rest (live probe TestLiveTalents, 2026-11-24:
// a level 37 warrior's loadout listed Protection=28 alone). ClassTrees gives
// all of a class's trees in that same order.
type Tree struct {
	ID     int
	Name   string
	Points int
}

type specializationsReply struct {
	Groups []struct {
		IsActive bool `json:"is_active"`
		Trees    []struct {
			Specialization idRef `json:"specialization"`
			SpentPoints    int   `json:"spent_points"`
			Talents        []struct {
				Talent       idRef `json:"talent"`
				SpellTooltip struct {
					Spell idRef `json:"spell"`
				} `json:"spell_tooltip"`
				Rank int `json:"talent_rank"`
			} `json:"talents"`
		} `json:"specializations"`
	} `json:"specialization_groups"`
}

// Specializations fetches a character's talent loadouts by slug: one Spec per
// loadout that has points spent. Forever answers in the classic shape (one
// group per loadout, is_active on the one in use, a tree per talent tree).
func (c *Client) Specializations(ctx context.Context, slug string) ([]Spec, error) {
	var r specializationsReply
	if err := c.Get(ctx, CharacterPath(slug)+"/specializations", c.ProfileNamespace(), &r); err != nil {
		return nil, err
	}
	var out []Spec
	for _, g := range r.Groups {
		best, points := Spec{Active: g.IsActive}, 0
		for _, t := range g.Trees {
			best.Trees = append(best.Trees, Tree{ID: t.Specialization.ID, Name: t.Specialization.Name, Points: t.SpentPoints})
			for _, tl := range t.Talents {
				if tl.Rank > 0 {
					best.Talents = append(best.Talents, Talent{TalentID: tl.Talent.ID, SpellID: tl.SpellTooltip.Spell.ID, Rank: tl.Rank})
				}
			}
			if t.SpentPoints > points {
				best.ID, best.Name, points = t.Specialization.ID, t.Specialization.Name, t.SpentPoints
			}
		}
		if points > 0 {
			out = append(out, best)
		}
	}
	return out, nil
}

type playableClassReply struct {
	Specializations []idRef `json:"specializations"`
}

// ClassTrees fetches a class's talent trees, in the game's tree order, from
// the static game data ("Holy, Protection, Retribution" for a paladin, as the
// live probe saw on 2026-11-24).
func (c *Client) ClassTrees(ctx context.Context, classID int) ([]Tree, error) {
	var r playableClassReply
	if err := c.Get(ctx, "/data/wow/playable-class/"+strconv.Itoa(classID), c.StaticNamespace(), &r); err != nil {
		return nil, err
	}
	out := make([]Tree, 0, len(r.Specializations))
	for _, s := range r.Specializations {
		out = append(out, Tree{ID: s.ID, Name: s.Name})
	}
	return out, nil
}

// CharacterSlug is a Forever character's API slug: "first-surname", lower case.
func CharacterSlug(first, surname string) string {
	return strings.ToLower(first + "-" + surname)
}

// CharacterPath is a Forever character's profile path (no realm segment).
func CharacterPath(slug string) string {
	return "/profile/wow/character/" + url.PathEscape(slug)
}

// ProfessionsPath is a Forever character's professions path.
func ProfessionsPath(slug string) string {
	return CharacterPath(slug) + "/professions"
}
