package spacesettings

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Mac func(key string) (text string, ok bool)

type Value struct {
	Key    string
	Row    Row
	Text   string
	Source Source
	File   string
	Line   int
	Team   string
}

type Space struct {
	Root    string
	Values  []Value
	Unknown []spacefile.Unknown
	Problem *spacefile.Problem
	File    spacefile.File

	team, you []byte
	good      bool
}

func Unread(root string) *Space { return &Space{Root: root, Values: values(nil, nil, nil)} }

func Read(fsys files.FS, root string, last *Space, mac Mac) *Space {
	s := &Space{Root: root}
	team, you, closed, err := texts(fsys, root)
	var f spacefile.File
	if err == nil {
		f, err = spacefile.FromText(team, you)
	}
	switch {
	case err == nil:
		s.team, s.you, s.File, s.good = team, you, f, true
	case last != nil && last.good:
		s.team, s.you, s.File, s.good = last.team, last.you, last.File, true
	}
	if err != nil {
		p := spacefile.ProblemOf(err)
		s.Problem = &p
	} else if typo := f.SandboxTypo(); typo != nil {
		p := spacefile.ProblemOf(typo)
		s.Problem = &p
	}
	s.File.Closed = closed
	s.Unknown = s.File.Unknown
	s.Values = values(s.team, s.you, mac)
	return s
}

func (s *Space) Sides() (team, you map[string]string) {
	return fileValues(s.team, InTeam), fileValues(s.you, InYou)
}

func (s *Space) LastGood() bool { return s.good }

func texts(fsys files.FS, root string) (team, you []byte, closed string, err error) {
	read := func(l spacefile.Layer) ([]byte, error) {
		p := spacefile.LayerPath(fsys, root, l)
		if p == "" {
			return nil, nil
		}
		b, err := fsys.ReadFile(p)
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, nil
		case err != nil:
			return nil, &spacefile.Error{Path: l.Rel(), Msg: err.Error()}
		case b == nil:
			b = []byte{}
		}
		return b, nil
	}
	if team, err = read(spacefile.Project); err != nil {
		return nil, nil, "", err
	}
	team, closed = spacefile.InUseText(root, team)
	you, err = read(spacefile.Mine)
	return team, you, closed, err
}

func values(team, you []byte, mac Mac) []Value {
	var out []Value
	teamDoc, youDoc := spacefile.ParseDoc(team), spacefile.ParseDoc(you)
	for _, r := range Rows {
		if r.Files == InMac {
			v := Value{Key: r.Key, Row: r, Text: r.Default}
			if mac != nil {
				if t, ok := mac(r.Key); ok {
					v.Text, v.Source = t, ThisMac
				}
			}
			out = append(out, v)
			continue
		}
		inTeam, inYou := teamDoc.Lookup(r.Key), youDoc.Lookup(r.Key)
		if r.Files&InTeam == 0 {
			inTeam = nil
		}
		keys := slices.Sorted(func(yield func(string) bool) {
			for k := range inTeam {
				if !yield(k) {
					return
				}
			}
			for k := range inYou {
				if _, both := inTeam[k]; !both && !yield(k) {
					return
				}
			}
		})
		if len(keys) == 0 {
			out = append(out, Value{Key: r.Key, Row: r, Text: r.Default})
			continue
		}
		for _, k := range keys {
			v := Value{Key: k, Row: r, Text: r.Default}
			t, onTeam := inTeam[k]
			if y, ok := inYou[k]; ok {
				v.Text, v.Source, v.File, v.Line = y.Text, You, spacefile.Mine.Rel(), y.Line
				if onTeam {
					v.Team = t.Text
				}
			} else if onTeam {
				v.Text, v.Source, v.File, v.Line = t.Text, Team, spacefile.Project.Rel(), t.Line
			}
			out = append(out, v)
		}
	}
	return out
}

func (s *Space) Value(key string) (Value, bool) {
	for _, v := range s.Values {
		if v.Key == key {
			return v, true
		}
	}
	return Value{}, false
}

func Set(fsys files.FS, root string, side Source, key, text string) error {
	r, ok := Find(key)
	if !ok {
		return fmt.Errorf("%s isn't a setting of a space", key)
	}
	var l spacefile.Layer
	switch {
	case side == Team && r.Files&InTeam != 0:
		l = spacefile.Project
	case side == You && r.Files&InYou != 0:
		l = spacefile.Mine
	default:
		return fmt.Errorf("%s isn't kept in %s's file", key, side.Tag())
	}
	return spacefile.SetValue(fsys, root, l, key, text)
}

func FromTexts(root string, team, you []byte, mac Mac) *Space {
	s := &Space{Root: root}
	f, err := spacefile.FromText(team, you)
	if err != nil {
		p := spacefile.ProblemOf(err)
		s.Problem = &p
	} else {
		s.team, s.you, s.File, s.good = team, you, f, true
	}
	s.Unknown = s.File.Unknown
	s.Values = values(s.team, s.you, mac)
	return s
}

func TeamTextAfter(text []byte, changes []core.SettingChange) []byte {
	for _, ch := range changes {
		if ch.Side != core.SideTeam || ch.Secret {
			continue
		}
		if out, err := spacefile.SetValueText(spacefile.Project.Rel(), text, ch.Key, ch.Value); err == nil {
			text = out
		}
	}
	return text
}
