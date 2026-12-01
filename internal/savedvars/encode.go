package savedvars

// Hand-written rather than built on a library. The one Go Lua-table
// serializer found, github.com/hayd1n/go-luatable v1.0.0 (MIT, no importers),
// escapes strings with strconv.Quote, which can emit \x.. and \u.... escapes
// that Lua 5.1 (WoW's Lua) cannot read, and writes nil values, which the
// addon's contract forbids. gopher-lua parses Lua but does not write it.

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
)

// Encode renders db as the file's content: one `UGRHelperDB = {...}`
// assignment. Keys are written in a fixed order, so the same data always gives
// the same bytes.
func Encode(db DB) []byte {
	var b bytes.Buffer
	b.WriteString("UGRHelperDB = ")
	writeTable(&b, dbTable(db), 0)
	b.WriteString("\n")
	return b.Bytes()
}

// field is one key = value pair; value is a string, int, int64, bool or *table.
type field struct {
	key   string
	value any
}

// table is a Lua table: named fields, then array items.
type table struct {
	fields []field
	items  []any
}

func (t *table) set(key string, v any) { t.fields = append(t.fields, field{key, v}) }

// setNonZero sets key only when v is not its zero value: the contract wants
// a field left out rather than written as nil or a meaningless zero.
func (t *table) setNonZero(key string, v any) {
	switch x := v.(type) {
	case string:
		if x == "" {
			return
		}
	case int:
		if x == 0 {
			return
		}
	case int64:
		if x == 0 {
			return
		}
	}
	t.set(key, v)
}

func dbTable(db DB) *table {
	t := &table{}
	meta := &table{}
	meta.set("source", Source)
	meta.set("schema", Schema)
	meta.set("exported_at", db.Metadata.ExportedAt)
	meta.setNonZero("region", db.Metadata.Region)
	t.set("metadata", meta)
	if db.Debug {
		t.set("debug", true)
	}
	chars := &table{}
	keys := make([]string, 0, len(db.Characters))
	for k := range db.Characters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		chars.set(k, characterTable(db.Characters[k]))
	}
	t.set("characters", chars)
	return t
}

func characterTable(c Character) *table {
	t := &table{}
	t.setNonZero("name", c.Name)
	t.setNonZero("level", c.Level)
	t.setNonZero("class", c.Class)
	t.setNonZero("race", c.Race)
	t.setNonZero("itemLevel", c.ItemLevel)
	t.setNonZero("lastLogin", c.LastLogin)
	t.setNonZero("updated_at", c.UpdatedAt)
	if len(c.Professions) > 0 {
		profs := &table{}
		for _, p := range c.Professions {
			row := &table{}
			row.set("profId", p.ProfID)
			row.setNonZero("name", p.Name)
			row.set("skillRank", p.SkillRank)
			row.setNonZero("skillMax", p.SkillMax)
			if len(p.Recipes) > 0 {
				recipes := &table{}
				for _, id := range p.Recipes {
					recipes.items = append(recipes.items, id)
				}
				row.set("recipes", recipes)
			}
			if len(p.Spells) > 0 {
				spells := &table{}
				for _, id := range p.Spells {
					spells.items = append(spells.items, id)
				}
				row.set("spells", spells)
			}
			profs.items = append(profs.items, row)
		}
		t.set("professions", profs)
	}
	// The addon treats a spec naming neither loadout as none, so leave it out.
	if s := c.Spec; s.Active != "" || s.Other != "" {
		spec := &table{}
		spec.setNonZero("active", s.Active)
		spec.setNonZero("activeId", s.ActiveID)
		spec.setNonZero("other", s.Other)
		spec.setNonZero("otherId", s.OtherID)
		if len(s.Trees) > 0 {
			spec.set("trees", treesTable(s.Trees))
		}
		if len(s.OtherTrees) > 0 {
			spec.set("otherTrees", treesTable(s.OtherTrees))
		}
		if len(s.Talents) > 0 {
			spec.set("talents", talentsTable(s.Talents))
		}
		if len(s.OtherTalents) > 0 {
			spec.set("otherTalents", talentsTable(s.OtherTalents))
		}
		t.set("spec", spec)
	}
	return t
}

// treesTable is a loadout's trees in order. Points is written even when 0: a
// tree with no points is what fills the 09/37/00 display.
func treesTable(trees []Tree) *table {
	out := &table{}
	for _, tr := range trees {
		row := &table{}
		row.setNonZero("name", tr.Name)
		row.set("points", tr.Points)
		out.items = append(out.items, row)
	}
	return out
}

// talentsTable is a loadout's talents, one row each.
func talentsTable(talents []Talent) *table {
	out := &table{}
	for _, tl := range talents {
		row := &table{}
		row.setNonZero("spellId", tl.SpellID)
		row.setNonZero("talentId", tl.TalentID)
		row.set("rank", tl.Rank)
		out.items = append(out.items, row)
	}
	return out
}

func writeTable(b *bytes.Buffer, t *table, depth int) {
	b.WriteString("{\n")
	for _, f := range t.fields {
		indent(b, depth+1)
		b.WriteString("[")
		writeString(b, f.key)
		b.WriteString("] = ")
		writeValue(b, f.value, depth+1)
		b.WriteString(",\n")
	}
	for _, item := range t.items {
		indent(b, depth+1)
		writeValue(b, item, depth+1)
		b.WriteString(",\n")
	}
	indent(b, depth)
	b.WriteString("}")
}

func writeValue(b *bytes.Buffer, v any, depth int) {
	switch x := v.(type) {
	case string:
		writeString(b, x)
	case int:
		b.WriteString(strconv.Itoa(x))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case *table:
		writeTable(b, x, depth)
	default:
		panic(fmt.Sprintf("savedvars: cannot write %T", v))
	}
}

// writeString writes s as a Lua 5.1 double-quoted string. Backslash and quote
// are escaped; any other byte below 0x20, and DEL, as a \ddd decimal escape,
// the only numeric escape Lua 5.1 has. Bytes from 0x80 up (UTF-8) pass through
// unchanged, as WoW reads them.
func writeString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' || c == '"':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20 || c == 0x7f:
			fmt.Fprintf(b, "\\%03d", c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
}

func indent(b *bytes.Buffer, depth int) {
	for range depth {
		b.WriteString("    ")
	}
}
