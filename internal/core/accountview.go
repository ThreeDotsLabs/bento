package core

import (
	"strings"
	"time"
)

type AccountTest struct {
	Running bool
	OK      bool
	Limited bool
	Line    string
	Output  string
	At      time.Time
	Kind    AccountKind
}

type GatewayModel struct {
	ID, Name string
	Context  int
	In, Out  float64
	Created  time.Time
	Score    float64
	NoTools  bool
}

type ModelsAsk struct {
	URL     string
	Account Account
	Token   string
	Again   bool
}

type GatewayModels struct {
	Models   []GatewayModel
	Loading  bool
	Err      string
	At       time.Time
	NeedsKey bool
	NoList   bool
	WithKey  bool
}

func LongContextName(m GatewayModel) string {
	if m.Context >= 1_000_000 && !strings.HasSuffix(m.ID, "]") {
		return m.ID + "[1m]"
	}
	return m.ID
}

func CardTestID(item ID) ID { return "card-test-" + item }

func IsCardTestID(id ID) bool { return strings.HasPrefix(string(id), "card-test-") }
