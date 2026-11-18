package storyboard

func joined(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var waiting = []string{Then("Waiting for your approval in bento"), "", Thinking("Waiting…")}

var issueSteps = map[int][]string{
	47: {
		Did("Bash(gh issue view 47)"), Then("Search ignores accents (#47) · sam"),
		More("\"creme\" doesn't find \"Crème brûlée\"."), "",
		Did("Read(search/index.go)"), Then("Read 120 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "ToLower", path: "search")`), Then("Found 2 files (ctrl+o to expand)"), "",
		Said("Words are lowered but not folded: é stays é."), "",
		Did("Update(search/index.go)"), Then("Updated search/index.go with 9 additions and 2 removals"), "",
		Did("Bash(go test ./search/...)"), Then("ok   acme/shop/search   0.27s"),
	},
	48: {
		Did("Bash(gh issue view 48)"), Then("Order emails show the time in UTC (#48) · maria"),
		More("A customer in Warsaw read 08:00 for an order placed at 10:00."), "",
		Did("Read(mail/order.go)"), Then("Read 74 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "Format\(", path: "mail")`), Then("Found 3 files (ctrl+o to expand)"), "",
		Did("Read(customer/address.go)"), Then("Read 51 lines (ctrl+o to expand)"), "",
		Said("The template formats the order's time as stored, in UTC."),
	},
	49: {
		Did("Bash(gh issue view 49)"), Then("Carts left for 30 days are never cleaned up (#49) · sam"),
		More("The carts table has 2.1 million rows; most are months old."), "",
		Did("Read(cart/store.go)"), Then("Read 140 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "UpdatedAt", path: "cart")`), Then("Found 4 files (ctrl+o to expand)"), "",
		Said("Nothing removes a cart; its updated time is kept."),
	},
	50: {
		Did("Bash(gh issue view 50)"), Then("The invoice PDF cuts long product names (#50) · dana"),
		More("\"Organic dark chocolate with sea salt and…\" ends at the column."), "",
		Did("Read(invoice/pdf.go)"), Then("Read 210 lines (ctrl+o to expand)"), "",
		Did("Update(invoice/pdf.go)"), Then("Updated invoice/pdf.go with 7 additions and 1 removal"), "",
		Did("Bash(go test ./invoice/...)"), Then("ok   acme/shop/invoice   0.61s"),
	},
	51: {
		Did("Bash(gh issue view 51)"), Then("The wishlist loses items on logout (#51) · maria"),
		More("Items added before signing in are gone after it."), "",
		Did("Read(web/wishlist/useWishlist.ts)"), Then("Read 66 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "localStorage", path: "web/wishlist")`), Then("Found 1 file (ctrl+o to expand)"), "",
		Said("A guest's wishlist lives in the browser; the account's on the server."),
	},
}

var (
	issueAskHead    = map[int]string{48: "Timezone", 49: "Old carts", 51: "Wishlist"}
	issueAskChoices = map[int][2]string{
		48: {"The customer's", "The shop's (Europe/Warsaw)"},
		49: {"Delete it", "Empty it, keep the row"},
		51: {"Merge them", "Keep the account's"},
	}
)

var issueDone = map[int]string{
	47: "Search folds accents now: \"creme\" finds \"Crème brûlée\".",
	48: "Order emails say the time in the customer's timezone.",
	49: "Carts untouched for 30 days are deleted each night.",
	50: "Long names wrap onto a second line in the invoice.",
	51: "A guest's wishlist joins the account's on login.",
}
