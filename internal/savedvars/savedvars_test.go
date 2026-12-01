package savedvars

import (
	"reflect"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

func sample() DB {
	return DB{
		Metadata: Metadata{ExportedAt: 1795200000, Region: "us"},
		Debug:    true,
		Characters: map[string]Character{
			"Araglas Swiftstrider": {
				Name: "Araglas", Level: 34, Class: "HUNTER", Race: "Human", ItemLevel: 22,
				LastLogin: 1795158818, UpdatedAt: 1795199000,
				Professions: []Profession{
					{ProfID: 165, Name: "Leatherworking", SkillRank: 133, SkillMax: 150, Recipes: []int{1353, 1355}, Spells: []int{2149, 2152}},
					{ProfID: 185, Name: "Cooking", SkillRank: 126, SkillMax: 150},
				},
				Spec: Spec{Active: "Marksmanship", ActiveID: 163, Other: "Survival", OtherID: 162,
					Trees: []Tree{
						{Name: "Beast Mastery", Points: 9}, {Name: "Marksmanship", Points: 25}, {Name: "Survival", Points: 0}},
					OtherTrees: []Tree{
						{Name: "Beast Mastery", Points: 0}, {Name: "Marksmanship", Points: 4}, {Name: "Survival", Points: 30}},
					Talents: []Talent{
						{SpellID: 19426, TalentID: 134476, Rank: 5}, {SpellID: 1223984, TalentID: 134473, Rank: 2}},
					OtherTalents: []Talent{{SpellID: 24293, TalentID: 134461, Rank: 1}}},
			},
			`Odd "Quote\Back` + "\x01" + ` Ünï`: {Name: "Odd"},
		},
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	db := sample()
	got, err := Decode(Encode(db))
	if err != nil {
		t.Fatalf("Decode: %v\n%s", err, Encode(db))
	}
	if !reflect.DeepEqual(got, db) {
		t.Fatalf("round trip changed the data:\n got %+v\nwant %+v", got, db)
	}
}

// The output must load in a real Lua 5.1 and give back the contract's shape.
func TestEncodeRunsInLua51(t *testing.T) {
	L := lua.NewState()
	defer L.Close()
	if err := L.DoString(string(Encode(sample()))); err != nil {
		t.Fatalf("Lua rejected the file: %v\n%s", err, Encode(sample()))
	}
	check := `
		local db = UGRHelperDB
		assert(db.metadata.source == "UGRH App")
		assert(db.metadata.schema == 1)
		assert(db.metadata.exported_at == 1795200000)
		assert(db.metadata.region == "us")
		assert(db.debug == true)
		local c = db.characters["Araglas Swiftstrider"]
		assert(c.name == "Araglas" and c.level == 34 and c.class == "HUNTER")
		assert(c.realm == nil, "Forever has no realm")
		assert(c.lastLogin == 1795158818)
		local p = c.professions[1]
		assert(p.profId == 165 and p.skillRank == 133 and p.skillMax == 150)
		assert(p.isPrimary == nil, "the addon decides isPrimary")
		assert(#p.recipes == 2 and p.recipes[1] == 1353)
		assert(c.professions[2].recipes == nil, "no empty recipes table")
		-- Ultimate Profession Master's request (inbox thread 99b717fa): each
		-- known recipe's spell id, beside the recipe ids.
		assert(#p.spells == 2 and p.spells[1] == 2149 and p.spells[2] == 2152)
		assert(c.professions[2].spells == nil, "no empty spells table")
		assert(c.spec.active == "Marksmanship" and c.spec.activeId == 163)
		assert(c.spec.other == "Survival" and c.spec.otherId == 162)
		-- Ultimate Guild Roster's request (inbox thread 3c36c252): trees in
		-- order, a tree with no points written as 0, not left out.
		assert(#c.spec.trees == 3)
		assert(c.spec.trees[1].name == "Beast Mastery" and c.spec.trees[1].points == 9)
		assert(c.spec.trees[2].name == "Marksmanship" and c.spec.trees[2].points == 25)
		assert(c.spec.trees[3].name == "Survival" and c.spec.trees[3].points == 0)
		assert(#c.spec.otherTrees == 3 and c.spec.otherTrees[3].points == 30)
		-- Dibs' request (inbox thread f8e3031f): each talent with points.
		assert(#c.spec.talents == 2)
		assert(c.spec.talents[1].spellId == 19426 and c.spec.talents[1].talentId == 134476 and c.spec.talents[1].rank == 5)
		assert(c.spec.talents[2].spellId == 1223984 and c.spec.talents[2].rank == 2)
		assert(#c.spec.otherTalents == 1 and c.spec.otherTalents[1].spellId == 24293)
		assert(db.characters['Odd "Quote\\Back\001 Ünï'] ~= nil)
		assert(db.characters['Odd "Quote\\Back\001 Ünï'].spec == nil, "no spec table when there is none")
		assert(db.characters['Odd "Quote\\Back\001 Ünï'] ~= nil)
	`
	if err := L.DoString(check); err != nil {
		t.Fatalf("contract check failed: %v\n%s", err, Encode(sample()))
	}
}

func TestEncodeLeavesOutZeroFields(t *testing.T) {
	out := string(Encode(DB{Characters: map[string]Character{"A B": {Name: "A"}}}))
	for _, absent := range []string{`["level"]`, `["class"]`, `["professions"]`, `["debug"]`, `["region"]`, "nil"} {
		if strings.Contains(out, absent) {
			t.Errorf("%s written for a zero value:\n%s", absent, out)
		}
	}
}

func TestEncodeIsDeterministic(t *testing.T) {
	a, b := Encode(sample()), Encode(sample())
	if string(a) != string(b) {
		t.Fatal("same data gave different bytes")
	}
}

// What WoW writes back on logout: comments, explicit numeric keys, and its own
// layout. The app must still read it.
func TestDecodeWoWStyleFile(t *testing.T) {
	src := `
UGRHelperDB = {
	["metadata"] = {
		["source"] = "UGRH App",
		["region"] = "us",
		["schema"] = 1,
		["exported_at"] = 1795200000,
	},
	["characters"] = {
		["Araglas Swiftstrider"] = {
			["professions"] = {
				{
					["profId"] = 165,
					["skillRank"] = 133,
					["recipes"] = {
						1353, -- [1]
						1355, -- [2]
					},
					["spells"] = {
						2149, -- [1]
						"not a number",
					},
				}, -- [1]
				[2] = {
					["profId"] = 185,
					["skillRank"] = 126,
				},
				[3] = {
					["name"] = "no profId: skipped",
					["skillRank"] = 1,
				},
			},
			["level"] = "not a number",
			["name"] = "Araglas",
		},
	},
}
SomeOtherAddonDB = { 1, 2, 3 }
`
	db, err := Decode([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	c := db.Characters["Araglas Swiftstrider"]
	if c.Name != "Araglas" || c.Level != 0 {
		t.Fatalf("character %+v", c)
	}
	want := []Profession{
		{ProfID: 165, SkillRank: 133, Recipes: []int{1353, 1355}, Spells: []int{2149}},
		{ProfID: 185, SkillRank: 126},
	}
	if !reflect.DeepEqual(c.Professions, want) {
		t.Fatalf("professions %+v, want %+v", c.Professions, want)
	}
}

func TestEncodeLeavesOutUnknownTrees(t *testing.T) {
	out := string(Encode(DB{Characters: map[string]Character{"A B": {Name: "A", Spec: Spec{Active: "Fury", ActiveID: 256}}}}))
	for _, absent := range []string{`["trees"]`, `["otherTrees"]`} {
		if strings.Contains(out, absent) {
			t.Errorf("%s written with no trees known:\n%s", absent, out)
		}
	}
}

// A damaged trees array is dropped whole: skipping one row would move the
// others into the wrong places in the addon's 09/37/05.
func TestDecodeDamagedTrees(t *testing.T) {
	src := `UGRHelperDB = { ["characters"] = { ["A B"] = { ["spec"] = {
		["active"] = "Fury",
		["trees"] = { { ["name"] = "Arms", ["points"] = 5 }, { ["name"] = "Fury" }, { ["name"] = "Protection", ["points"] = 0 } },
		["otherTrees"] = { { ["name"] = "Arms", ["points"] = 31 }, "not a row" },
	} } } }`
	db, err := Decode([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := db.Characters["A B"].Spec
	if s.Active != "Fury" || s.Trees != nil || s.OtherTrees != nil {
		t.Fatalf("spec %+v: damaged trees must be dropped, the rest kept", s)
	}
}

// A talents row with no rank, or with neither id, is skipped on its own: unlike
// trees, the list's order carries no meaning.
func TestDecodeDamagedTalents(t *testing.T) {
	src := `UGRHelperDB = { ["characters"] = { ["A B"] = { ["spec"] = {
		["active"] = "Fury",
		["talents"] = {
			{ ["spellId"] = 12345, ["talentId"] = 678, ["rank"] = 3 },
			{ ["spellId"] = 1 },
			{ ["rank"] = 2 },
			"not a row",
			{ ["talentId"] = 999, ["rank"] = 1 },
		},
	} } } }`
	db, err := Decode([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []Talent{{SpellID: 12345, TalentID: 678, Rank: 3}, {TalentID: 999, Rank: 1}}
	if got := db.Characters["A B"].Spec.Talents; !reflect.DeepEqual(got, want) {
		t.Fatalf("talents %+v, want %+v", got, want)
	}
}

func TestDecodeRefusesCode(t *testing.T) {
	for name, src := range map[string]string{
		"loop":        `while true do end`,
		"call":        `UGRHelperDB = os.exit()`,
		"function":    `UGRHelperDB = { f = function() end }`,
		"expression":  `UGRHelperDB = { level = 1 + 1 }`,
		"local":       `local x = 1`,
		"field set":   `UGRHelperDB.debug = true`,
		"not a table": `UGRHelperDB = 5`,
		"broken":      `UGRHelperDB = {`,
	} {
		if _, err := Decode([]byte(src)); err == nil {
			t.Errorf("%s: accepted %q", name, src)
		}
	}
}

func TestDecodeEmptyOrMissingTable(t *testing.T) {
	// "\nUGRHelperDB = nil\n" is the exact file WoW Forever wrote on logout
	// before the addon had stored anything (seen 2026-11-21).
	for _, src := range []string{"", "-- nothing here\n", "OtherDB = {}", "\nUGRHelperDB = nil\n"} {
		db, err := Decode([]byte(src))
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if db.Characters == nil || len(db.Characters) != 0 || db.Debug {
			t.Fatalf("%q: got %+v", src, db)
		}
	}
}
