package uiview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type AccountsSource interface {
	AddAccount(now time.Time, acc core.Account, token string) error
	AddAccountSignIn(now time.Time, acc core.Account, email string) error
	SetAccountToken(id core.ID, token string) error
	AccountChanged(id core.ID)
	TestAccount(acc core.Account, token string)
	AccountTestOf(id core.ID) (core.AccountTest, bool)
	StartSignIn(kind core.AgentKind)
	SignIn() core.SignInStatus
	SignInToken() string
	CancelSignIn()
	ModelsOf(url string) core.GatewayModels
	WriteSpaceAccount(now time.Time, was, acc core.Account, team bool) ([]core.Command, error)
	UseTeamAccount(now time.Time, acc core.Account) ([]core.Command, error)
}
