// Package savedvars is the addon's SavedVariables file, UGRHelperDB, in the
// shape the Ultimate Guild Roster Helper addon's docs/DATA_CONTRACT.md
// (schema 1) defines.
package savedvars

// Schema is the contract version this package writes.
const Schema = 1

// Source is written as metadata.source.
const Source = "UGRH App"

// DB is the whole file.
type DB struct {
	Metadata   Metadata
	Debug      bool                 // written only when true
	Characters map[string]Character // keyed "First Surname" on WoW Forever
}

// Metadata describes the file.
type Metadata struct {
	ExportedAt int64  // unix seconds the file was written
	Region     string // us, eu, kr or tw
}

// Character is one character. A zero field is left out of the file.
type Character struct {
	Name        string
	Level       int
	Class       string // upper-case English token, e.g. HUNTER
	Race        string // English name
	ItemLevel   int
	LastLogin   int64 // unix seconds
	UpdatedAt   int64 // unix seconds this character was fetched
	Professions []Profession
	Spec        Spec // left out when it names no spec
}

// Spec is the character's specialization: the active loadout's, and the
// second loadout's when there is one (dual spec).
type Spec struct {
	Active   string
	ActiveID int
	Other    string
	OtherID  int
	// The points spent in each talent tree, in the game's tree order: the
	// active loadout's, and the second loadout's. Left out when unknown.
	// Requested by Ultimate Guild Roster (inbox thread 3c36c252) to show
	// talents as 09/37/05.
	Trees      []Tree
	OtherTrees []Tree
	// Each talent with points in it: the active loadout's, and the second
	// loadout's. Left out when unknown. Requested by Dibs (inbox thread
	// f8e3031f) to draw a member's build on the talent tree; the character's
	// UpdatedAt is when they were fetched.
	Talents      []Talent
	OtherTalents []Talent
}

// Talent is one talent with points in it. SpellID is one id per talent, the
// same at every rank; TalentID is the armory's own talent id.
type Talent struct {
	SpellID  int
	TalentID int
	Rank     int
}

// Tree is one talent tree and the points spent in it.
type Tree struct {
	Name   string
	Points int
}

// Profession is one professions row.
type Profession struct {
	ProfID    int // skill line id
	Name      string
	SkillRank int
	SkillMax  int
	Recipes   []int // the Web API's recipe ids
	// Spells is the spell id of each known recipe the app could look up
	// (internal/wago), in Recipes' order; a recipe with no known spell is
	// left out, never written as 0.
	Spells []int
}
