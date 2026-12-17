package store

import (
	"fmt"
	"reflect"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type copier struct{ plans map[reflect.Type]*copyPlan }

type copyPlan struct {
	deep bool
	into func(dst, src reflect.Value)
}

var shared = map[reflect.Type]bool{
	reflect.TypeFor[time.Time]():      true,
	reflect.TypeFor[core.SeenMarks](): true,
}

func newStateCopier() *copier {
	c := &copier{plans: map[reflect.Type]*copyPlan{}}
	c.plan(reflect.TypeFor[core.State]())
	return c
}

func (c *copier) state(dst, src *core.State) {
	c.plan(reflect.TypeFor[core.State]()).into(reflect.ValueOf(dst).Elem(), reflect.ValueOf(src).Elem())
}

func (c *copier) plan(t reflect.Type) *copyPlan {
	if p, ok := c.plans[t]; ok {
		return p
	}
	p := &copyPlan{deep: holdsRefs(t)}
	c.plans[t] = p
	if !p.deep {
		return p
	}
	switch t.Kind() {
	case reflect.Struct:
		p.into = c.structOf(t)
	case reflect.Slice:
		p.into = c.slice(c.plan(t.Elem()))
	case reflect.Map:
		p.into = c.mapOf(t, c.plan(t.Elem()))
	case reflect.Pointer:
		elem := c.plan(t.Elem())
		p.into = func(dst, src reflect.Value) {
			if src.IsNil() {
				dst.SetZero()
				return
			}
			if dst.IsNil() {
				dst.Set(reflect.New(t.Elem()))
			}
			elem.copy(dst.Elem(), src.Elem())
		}
	case reflect.Array:
		elem := c.plan(t.Elem())
		p.into = func(dst, src reflect.Value) {
			for i := range src.Len() {
				elem.copy(dst.Index(i), src.Index(i))
			}
		}
	default:
		panic(fmt.Sprintf("the saved state holds a %s: it can't be copied for the save (store/copy.go)", t))
	}
	return p
}

func holdsRefs(t reflect.Type) bool {
	if shared[t] {
		return false
	}
	switch t.Kind() {
	case reflect.Struct:
		for i := range t.NumField() {
			if f := t.Field(i); saved(f) && holdsRefs(f.Type) {
				return true
			}
		}
		return false
	case reflect.Array:
		return holdsRefs(t.Elem())
	case reflect.Slice, reflect.Map, reflect.Pointer, reflect.Interface, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return true
	}
	return false
}

func saved(f reflect.StructField) bool {
	return f.IsExported() && f.Tag.Get("json") != "-"
}

func (p *copyPlan) copy(dst, src reflect.Value) {
	if p.deep {
		p.into(dst, src)
		return
	}
	dst.Set(src)
}

func (c *copier) structOf(t reflect.Type) func(dst, src reflect.Value) {
	type field struct {
		at   int
		plan *copyPlan
		none bool
	}
	var deep []field
	for i := range t.NumField() {
		if f := t.Field(i); saved(f) && holdsRefs(f.Type) {
			k := f.Type.Kind()
			deep = append(deep, field{i, c.plan(f.Type), k == reflect.Slice || k == reflect.Map || k == reflect.Pointer})
		}
	}
	had := reflect.New(t).Elem()
	return func(dst, src reflect.Value) {
		had.Set(dst)
		dst.Set(src)
		for _, f := range deep {
			if !f.none || !src.Field(f.at).IsNil() {
				dst.Field(f.at).Set(had.Field(f.at))
			}
		}
		had.SetZero()
		for _, f := range deep {
			if from := src.Field(f.at); !f.none || !from.IsNil() {
				f.plan.into(dst.Field(f.at), from)
			}
		}
	}
}

func (c *copier) slice(elem *copyPlan) func(dst, src reflect.Value) {
	return func(dst, src reflect.Value) {
		if src.IsNil() {
			dst.SetZero()
			return
		}
		n, had := src.Len(), dst.Len()
		switch {
		case dst.IsNil() || dst.Cap() < n:
			grown := reflect.MakeSlice(dst.Type(), n, n+n/8)
			reflect.Copy(grown, dst)
			dst.Set(grown)
		case had > n:
			dst.Slice(n, had).Clear()
			dst.SetLen(n)
		default:
			dst.SetLen(n)
		}
		if !elem.deep {
			reflect.Copy(dst, src)
			return
		}
		for i := range n {
			elem.into(dst.Index(i), src.Index(i))
		}
	}
}

func (c *copier) mapOf(t reflect.Type, elem *copyPlan) func(dst, src reflect.Value) {
	key, val := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
	return func(dst, src reflect.Value) {
		if src.IsNil() {
			dst.SetZero()
			return
		}
		if dst.IsNil() {
			dst.Set(reflect.MakeMapWithSize(t, src.Len()))
		} else {
			dst.Clear()
		}
		for it := src.MapRange(); it.Next(); {
			if !elem.deep {
				key.SetIterKey(it)
				val.SetIterValue(it)
				dst.SetMapIndex(key, val)
				continue
			}
			v := reflect.New(t.Elem()).Elem()
			elem.into(v, it.Value())
			dst.SetMapIndex(it.Key(), v)
		}
	}
}
