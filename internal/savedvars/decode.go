package savedvars

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/yuin/gopher-lua/ast"
	"github.com/yuin/gopher-lua/parse"
)

// Decode reads an existing file back: the app's own output, or the copy WoW
// writes on logout (same data, its own layout: comments and explicit [1] =
// keys).
//
// The file is parsed, never run. Only assignments of literals and table
// constructors are accepted, so a damaged or hostile file cannot call
// anything or loop; anything else is an error, and the caller writes nothing
// rather than replace data it could not read. Fields of the wrong type are
// skipped, as the addon itself does.
func Decode(src []byte) (DB, error) {
	chunk, err := parse.Parse(bytes.NewReader(src), "Ultimate Guild Roster Helper.lua")
	if err != nil {
		return DB{}, fmt.Errorf("not a readable SavedVariables file: %w", err)
	}
	var root *ltable
	for _, stmt := range chunk {
		a, ok := stmt.(*ast.AssignStmt)
		if !ok || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
			return DB{}, fmt.Errorf("line %d: only `Name = value` assignments are allowed", stmt.Line())
		}
		id, ok := a.Lhs[0].(*ast.IdentExpr)
		if !ok {
			return DB{}, fmt.Errorf("line %d: only a plain global name may be assigned", stmt.Line())
		}
		v, err := literal(a.Rhs[0])
		if err != nil {
			return DB{}, err
		}
		if id.Value == "UGRHelperDB" {
			// WoW writes `UGRHelperDB = nil` on logout while the addon has
			// never stored anything: that is an empty file, not a damaged one.
			if v == nil {
				root = nil
				continue
			}
			t, ok := v.(*ltable)
			if !ok {
				return DB{}, errors.New("UGRHelperDB is not a table")
			}
			root = t
		}
	}
	if root == nil {
		return DB{Characters: map[string]Character{}}, nil
	}
	return fromTable(root), nil
}

// ltable is a parsed Lua table: string keys, number keys, and list items
// (which are numbered from 1 in order).
type ltable struct {
	str  map[string]any
	num  map[int]any
	list []any
}

// index is t[i] for a 1-based i, from a list item or an explicit [i] = key.
func (t *ltable) index(i int) any {
	if i >= 1 && i <= len(t.list) {
		return t.list[i-1]
	}
	return t.num[i]
}

// length is the Lua border used to walk an array: 1..n all present.
func (t *ltable) length() int {
	n := 0
	for t.index(n+1) != nil {
		n++
	}
	return n
}

// literal turns a constant expression into a Go value: string, float64, bool,
// nil or *ltable.
func literal(e ast.Expr) (any, error) {
	switch x := e.(type) {
	case *ast.StringExpr:
		return x.Value, nil
	case *ast.NumberExpr:
		f, err := strconv.ParseFloat(x.Value, 64)
		if err != nil {
			// Lua also allows hexadecimal integers.
			n, herr := strconv.ParseInt(x.Value, 0, 64)
			if herr != nil {
				return nil, fmt.Errorf("line %d: bad number %q", x.Line(), x.Value)
			}
			f = float64(n)
		}
		return f, nil
	case *ast.UnaryMinusOpExpr:
		v, err := literal(x.Expr)
		if err != nil {
			return nil, err
		}
		f, ok := v.(float64)
		if !ok {
			return nil, fmt.Errorf("line %d: minus on a non-number", x.Line())
		}
		return -f, nil
	case *ast.TrueExpr:
		return true, nil
	case *ast.FalseExpr:
		return false, nil
	case *ast.NilExpr:
		return nil, nil
	case *ast.TableExpr:
		t := &ltable{str: map[string]any{}, num: map[int]any{}}
		for _, f := range x.Fields {
			v, err := literal(f.Value)
			if err != nil {
				return nil, err
			}
			if f.Key == nil {
				t.list = append(t.list, v)
				continue
			}
			k, err := literal(f.Key)
			if err != nil {
				return nil, err
			}
			switch kk := k.(type) {
			case string:
				t.str[kk] = v
			case float64:
				if kk != math.Trunc(kk) {
					return nil, fmt.Errorf("line %d: fractional table key", x.Line())
				}
				t.num[int(kk)] = v
			default:
				return nil, fmt.Errorf("line %d: unsupported table key", x.Line())
			}
		}
		return t, nil
	default:
		return nil, fmt.Errorf("line %d: only literal values are allowed", e.Line())
	}
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func intOf(v any) int {
	f, _ := num(v)
	return int(f)
}

func int64Of(v any) int64 {
	f, _ := num(v)
	return int64(f)
}

func tableOf(v any) *ltable {
	t, _ := v.(*ltable)
	return t
}

// treesOf reads a spec's trees array. A row that is not a table with numeric
// points drops the whole array rather than that row: the order is what the
// addon shows, and skipping one row would shift the others into the wrong
// places.
func treesOf(v any) []Tree {
	t := tableOf(v)
	if t == nil {
		return nil
	}
	var out []Tree
	for i := 1; i <= t.length(); i++ {
		row := tableOf(t.index(i))
		if row == nil {
			return nil
		}
		p, ok := num(row.str["points"])
		if !ok {
			return nil
		}
		out = append(out, Tree{Name: str(row.str["name"]), Points: int(p)})
	}
	return out
}

// talentsOf reads a spec's talents list. Unlike trees, order carries no
// meaning, so a row without a numeric rank or any id is skipped on its own.
func talentsOf(v any) []Talent {
	t := tableOf(v)
	if t == nil {
		return nil
	}
	var out []Talent
	for i := 1; i <= t.length(); i++ {
		row := tableOf(t.index(i))
		if row == nil {
			continue
		}
		rank, ok := num(row.str["rank"])
		tl := Talent{SpellID: intOf(row.str["spellId"]), TalentID: intOf(row.str["talentId"]), Rank: int(rank)}
		if !ok || (tl.SpellID == 0 && tl.TalentID == 0) {
			continue
		}
		out = append(out, tl)
	}
	return out
}

func fromTable(root *ltable) DB {
	db := DB{Characters: map[string]Character{}}
	if meta := tableOf(root.str["metadata"]); meta != nil {
		db.Metadata.ExportedAt = int64Of(meta.str["exported_at"])
		db.Metadata.Region = str(meta.str["region"])
	}
	db.Debug = root.str["debug"] == true
	chars := tableOf(root.str["characters"])
	if chars == nil {
		return db
	}
	for key, v := range chars.str {
		ct := tableOf(v)
		if ct == nil {
			continue
		}
		c := Character{
			Name:      str(ct.str["name"]),
			Level:     intOf(ct.str["level"]),
			Class:     str(ct.str["class"]),
			Race:      str(ct.str["race"]),
			ItemLevel: intOf(ct.str["itemLevel"]),
			LastLogin: int64Of(ct.str["lastLogin"]),
			UpdatedAt: int64Of(ct.str["updated_at"]),
		}
		if profs := tableOf(ct.str["professions"]); profs != nil {
			for i := 1; i <= profs.length(); i++ {
				row := tableOf(profs.index(i))
				if row == nil {
					continue
				}
				id, okID := num(row.str["profId"])
				rank, okRank := num(row.str["skillRank"])
				if !okID || !okRank {
					continue // the contract's two required fields
				}
				p := Profession{ProfID: int(id), Name: str(row.str["name"]), SkillRank: int(rank), SkillMax: intOf(row.str["skillMax"])}
				if recipes := tableOf(row.str["recipes"]); recipes != nil {
					for j := 1; j <= recipes.length(); j++ {
						if r, ok := num(recipes.index(j)); ok {
							p.Recipes = append(p.Recipes, int(r))
						}
					}
				}
				if spells := tableOf(row.str["spells"]); spells != nil {
					for j := 1; j <= spells.length(); j++ {
						if sp, ok := num(spells.index(j)); ok {
							p.Spells = append(p.Spells, int(sp))
						}
					}
				}
				c.Professions = append(c.Professions, p)
			}
		}
		if st := tableOf(ct.str["spec"]); st != nil {
			c.Spec = Spec{
				Active: str(st.str["active"]), ActiveID: intOf(st.str["activeId"]),
				Other: str(st.str["other"]), OtherID: intOf(st.str["otherId"]),
				Trees: treesOf(st.str["trees"]), OtherTrees: treesOf(st.str["otherTrees"]),
				Talents: talentsOf(st.str["talents"]), OtherTalents: talentsOf(st.str["otherTalents"]),
			}
		}
		db.Characters[key] = c
	}
	return db
}
