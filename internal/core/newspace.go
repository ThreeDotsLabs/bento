package core

import (
	"reflect"
	"strings"
)

const DraftSpaceID ID = "new-space"

type SpaceTexts struct {
	Team []byte
	Mine []byte
	From string
}

type CreateSpace struct {
	Space      NewSpace
	Clone      string
	MakeFolder bool
	Files      SpaceTexts
	Then       []Command
	Trusted    bool
	Second     bool
	InPlace    bool
}

type CancelSpaceClone struct {
	Path string
}

type SpaceCreateAsked struct {
	Create CreateSpace
}

type AddDropped struct {
	Paths  []string
	Behind bool
	Asked  bool
}

type AddDroppedAsked struct{ AddDropped }

type SpaceCloneCancelled struct {
	Path string
}

func (CreateSpace) isCommand()      {}
func (CancelSpaceClone) isCommand() {}
func (AddDropped) isCommand()       {}

func (SpaceCreateAsked) isEvent()    {}
func (SpaceCloneCancelled) isEvent() {}
func (AddDroppedAsked) isEvent()     {}

func (a *applier) createSpace(c CreateSpace) error {
	name := strings.TrimSpace(c.Space.Name)
	if name == "" {
		return ValidationError{"space name must not be empty"}
	}
	if strings.TrimSpace(c.Space.Path) == "" {
		return ValidationError{"a new space needs a folder"}
	}
	if err := checkSandbox(c.Space.Sandbox); err != nil {
		return err
	}
	if err := refuseTrustAtCreate(c); err != nil {
		return err
	}
	a.emit(SpaceCreateAsked{Create: c})
	return nil
}

func ForSpace(cmd Command, id ID) Command {
	v := reflect.ValueOf(cmd)
	if v.Kind() != reflect.Struct {
		return cmd
	}
	cp := reflect.New(v.Type()).Elem()
	cp.Set(v)
	for i := 0; i < cp.NumField(); i++ {
		f := cp.Field(i)
		if f.Type() == reflect.TypeOf(ID("")) && f.CanSet() && f.Interface().(ID) == DraftSpaceID {
			f.Set(reflect.ValueOf(id))
		}
	}
	return cp.Interface().(Command)
}

func NamesDraft(cmd Command, folders ...string) bool {
	v := reflect.ValueOf(cmd)
	if v.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		switch {
		case f.Type() == reflect.TypeOf(ID("")) && f.Interface().(ID) == DraftSpaceID:
			return true
		case f.Kind() == reflect.String && (v.Type().Field(i).Name == "Path" || v.Type().Field(i).Name == "Repo") && f.String() != "":
			for _, folder := range folders {
				if folder != "" && strings.TrimRight(f.String(), "/") == strings.TrimRight(folder, "/") {
					return true
				}
			}
		}
	}
	return false
}
