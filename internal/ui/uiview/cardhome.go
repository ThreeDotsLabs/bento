package uiview

import (
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type HomeKind uint8

const (
	HomeColumn HomeKind = iota
	HomeSheet
	HomeOverview
	HomeShip
	HomeOverviewShip
	HomeAsk
	HomeKinds
)

func (k HomeKind) Holds() bool { return k != HomeOverview && k != HomeOverviewShip }

func ShowFirst(newer core.ApprovalCard) string {
	return "Proposal " + strconv.Itoa(newer.Proposal) + " is available — show it first"
}

const ProposalGuard = 400 * time.Millisecond
