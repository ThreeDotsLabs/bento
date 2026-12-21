package docs

import "strings"

type Docs struct {
	Read                     bool
	Kind, Name, Owner, Place string
	Origin, OriginLink       string
	Since                    string
	Signature, Lang          string
	Overloads                []string
	Unsent                   int
	Members                  []string
	Close                    string
	Commented                string
	Text                     string
	Rows                     []Row
	Methods                  []string
}

type Row struct {
	Label, Name, Text string
}

const (
	Parameters     = "Parameters"
	TypeParameters = "Type parameters"
	Returns        = "Returns"
	Throws         = "Throws"
	SeeAlso        = "See also"
	SpecifiedBy    = "Specified by"
	Types          = "Types"
)

func (d Docs) Empty() bool {
	return d.Signature == "" && d.Text == "" && len(d.Rows) == 0 && len(d.Members) == 0 && len(d.Methods) == 0 && d.Head() == ""
}

var placeWords = map[string]bool{"package": true, "module": true, "namespace": true, "header": true}

func (d Docs) Head() string {
	if d.Owner == "" && d.Place == "" {
		return ""
	}
	h := d.Kind
	switch {
	case d.Owner != "":
		h = strings.TrimSpace(h + " of " + d.Owner)
	case d.Signature == "" && d.Name != "" && !placeWords[d.Kind]:
		h = strings.TrimSpace(h + " " + d.Name)
	}
	return h
}

func (d Docs) Sep() string {
	switch {
	case d.Place == "":
		return ""
	case d.Owner != "":
		return " · "
	case placeWords[d.Kind] || d.Kind == "":
		return " "
	}
	return " in "
}

func (d Docs) HasLine() bool {
	return d.Head() != "" || d.Place != "" || d.Origin != "" || d.Since != ""
}

func (d Docs) MembersNoun() string {
	if d.Kind == "interface" || d.Kind == "protocol" || d.Kind == "trait" {
		return "methods"
	}
	return "fields"
}
