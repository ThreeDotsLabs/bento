package spacefile

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

type Review struct {
	Set      bool
	Disabled []ReviewItem
	Patterns []ReviewPattern
	Rules    []ReviewRule
}

type ReviewItem struct {
	Glob string
	Line int
}

type ReviewPattern struct {
	Glob, Is, Command string
	Line              int
}

type ReviewRule struct {
	Name, Effect string
	Points       int
	Line         int
}

func (d decoder) review(n *yaml.Node) (Review, error) {
	r := Review{Set: true}
	err := d.pairs(n, "review", func(key string, k, v *yaml.Node) (err error) {
		switch key {
		case "disabled":
			if v.Kind == yaml.ScalarNode && v.Tag != "!!null" {
				r.Disabled = append(r.Disabled, ReviewItem{Glob: v.Value, Line: v.Line})
				return nil
			}
			if v.Kind == yaml.ScalarNode {
				return nil
			}
			if v.Kind != yaml.SequenceNode {
				return d.errf(v, "review.disabled must be a list of globs")
			}
			for _, e := range v.Content {
				s, err := d.str(e, "review.disabled")
				if err != nil {
					return err
				}
				r.Disabled = append(r.Disabled, ReviewItem{Glob: s, Line: e.Line})
			}
		case "patterns":
			if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
				return nil
			}
			if v.Kind != yaml.SequenceNode {
				return d.errf(v, "review.patterns must be a list of {glob, is, command}")
			}
			for _, e := range v.Content {
				p := ReviewPattern{Line: e.Line}
				if err := d.pairs(e, "a review pattern", func(key string, k, v *yaml.Node) (err error) {
					switch key {
					case "glob":
						p.Glob, err = d.str(v, "glob")
					case "is":
						p.Is, err = d.str(v, "is")
					case "command":
						p.Command, err = d.str(v, "command")
					default:
						err = d.ignore(k, "review.patterns")
					}
					return err
				}); err != nil {
					return err
				}
				r.Patterns = append(r.Patterns, p)
			}
		case "rules":
			err = d.pairs(v, "review.rules", func(name string, k, v *yaml.Node) error {
				rule := ReviewRule{Name: name, Line: k.Line}
				if v.Kind == yaml.ScalarNode {
					rule.Effect = v.Value
					r.Rules = append(r.Rules, rule)
					return nil
				}
				err := d.pairs(v, "review.rules."+name, func(key string, k, v *yaml.Node) (err error) {
					switch key {
					case "effect":
						rule.Effect, err = d.str(v, "effect")
					case "points":
						var s string
						if s, err = d.str(v, "points"); err == nil {
							if rule.Points, err = strconv.Atoi(strings.TrimSpace(s)); err != nil {
								err = d.errf(v, "rule %s: points must be a whole number", name)
							}
						}
					default:
						err = d.ignore(k, "review.rules."+name)
					}
					return err
				})
				r.Rules = append(r.Rules, rule)
				return err
			})
		default:
			err = d.ignore(k, "review")
		}
		return err
	})
	return r, err
}
