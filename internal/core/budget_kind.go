package core

const KindSetBudget ApprovalKind = "set_budget"

const (
	BudgetParamChange    = "change"
	BudgetParamOwnerKind = "owner_kind"
	BudgetParamOwnerID   = "owner_id"
	BudgetParamValue     = "value"
	BudgetParamOld       = "old"
	BudgetParamRule      = "rule"
	BudgetParamPercent   = "percent"
	BudgetParamHours     = "hours"
	BudgetParamAction    = "action"
	BudgetParamWhy       = "why"
	BudgetParamSelf      = "self"
	BudgetParamLets      = "lets"
	BudgetParamChanges   = "changes"
)

const (
	BudgetChangeBudget   = "budget"
	BudgetChangeRule     = "rule"
	BudgetChangeEndWhile = "end_while"
)

func (it ApprovalItem) SelfRequest() bool {
	return it.Kind == KindSetBudget && it.Param(BudgetParamSelf) == "true"
}
