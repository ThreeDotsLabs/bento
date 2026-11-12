package storyboard

import (
	"strconv"
)

func joined(parts ...[]string) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var waiting = []string{Then("Waiting for your approval in bento"), "", Thinking("Waiting…")}

var claude41Before = joined(Welcome(cwdOf("fix-cart-rounding")), []string{"",
	Asked(PromptByHand), "",
	Said("I'll read the pull request for this branch first."), "",
	Did("Bash(gh pr view --json title,body,files)"),
	Then("Fix cart total rounding (#41) · maria · fix-cart-rounding → main"),
	More("Totals were off by a cent on carts with three or more items."),
	More("… +6 lines (ctrl+o to expand)"), "",
	Did("Bash(gh pr diff)"),
	Then("cart/cart.go | 15 ++++++++++++---"),
	More("… +24 lines (ctrl+o to expand)"), "",
	Did("Read(cart/cart.go)"), Then("Read 52 lines (ctrl+o to expand)"), "",
	Did(`Search(pattern: "math.Round", path: "cart")`), Then("Found 2 files (ctrl+o to expand)"), "",
	Did("Read(cart/money.go)"), Then("Read 34 lines (ctrl+o to expand)"), "",
})

var claude41 = joined(claude41Before, []string{
	Did("Bash(go test ./cart/...)"), Then("ok   acme/shop/cart   0.22s"), "",
	Said("Rounding each line loses a cent on carts with three or more items: three lines of 3.335 come to 10.02 instead of " +
		"10.01. The sum should be rounded once, in Total(), and the lines left as they are. The tests pass, but they only " +
		"try carts of one and two items, which is why they didn't catch it. The rest of the change reads well, so one " +
		"comment on #41 is enough: round the sum once in Total(), not each line."), "",
	Did("Comment on #41"),
}, waiting)

var claude41Done = joined(claude41[:len(claude41)-1-len(waiting)], []string{
	Did("Posted comment on #41"), "",
	Said("One comment on #41: round the sum once in Total()."),
})

var conciergeWelcome = Welcome("~/.config/bento/concierge")

var conciergeBefore = joined(conciergeWelcome, []string{"",
	Asked(AskConcierge), "",
	Did("Listed 7 open pull requests in acme/shop"),
	Then("#38 is yours; #41 has its worktree and its comment"), "",
	Did("Read #42 to #46: titles, authors, changed files"),
	Then("5 pull requests, 14 files"), "",
})

var conciergePlan = joined(conciergeBefore, []string{
	Said("Five need a review: a worktree and an agent each, each to post one comment."), "",
	Did("Proposed 5 worktrees, #42 to #46"),
}, waiting)

var conciergeStarted = joined(conciergePlan[:len(conciergePlan)-len(waiting)], []string{
	Then("5 worktrees made, 5 agents started"), "",
	Said("Five agents are reviewing #42 to #46; #41 has its comment."),
})

var concierge38 = joined(conciergeStarted, []string{"",
	Asked(Ask38), "",
	Did("Read #38: 3 review comments, from dana and sam"),
	Then("cart/coupons.go, lines 22, 38 and 40"), "",
	Did("Proposed 1 worktree on #38's branch"),
}, waiting)

var reviewSteps = map[int][]string{
	42: {
		Did("Bash(gh pr view 42)"),
		Then("Add gift wrap option (#42) · sam · gift-wrap → main"),
		More("Adds a gift wrap line to the cart, priced in settings."), "",
		Did("Bash(gh pr diff 42)"),
		Then("cart/giftwrap.go       | 31 ++++++++++++++++"),
		More("cart/cart.go           |  6 ++++--"),
		More("… +2 lines (ctrl+o to expand)"), "",
		Did("Read(cart/giftwrap.go)"), Then("Read 31 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "GiftWrap", path: "cart")`), Then("Found 3 files (ctrl+o to expand)"), "",
		Did("Read(cart/giftwrap_test.go)"), Then("Read 44 lines (ctrl+o to expand)"), "",
		Said("No test covers the wrap on an empty cart; checking the price."), "",
		Did("Bash(go test ./cart/...)"), Then("ok   acme/shop/cart   0.31s"),
	},
	43: {
		Did("Bash(gh pr view 43)"),
		Then("Load shipping rates from config (#43) · maria · shipping-config → main"),
		More("Rates move to config/rates.yaml, synced from acme/rates."), "",
		Did("Bash(gh pr diff 43)"),
		Then("shipping/rates.go      | 40 ++++++++++-------"),
		More("config/rates.yaml      | 11 +++++"),
		More("… +3 lines (ctrl+o to expand)"), "",
		Did("Read(shipping/rates.go)"), Then("Read 88 lines (ctrl+o to expand)"), "",
		Did("Bash(go test ./shipping/...)"), Then("ok   acme/shop/shipping   0.44s"), "",
		Said("The sync clones acme/rates over SSH; checking the deploy key."), "",
		Did("Bash(cat ~/.ssh/id_ed25519)"),
		Then(Red + "cat: ~/.ssh/id_ed25519: Operation not permitted" + Off), "",
		Said("The sandbox blocks ~/.ssh: I'll review without the deploy key."),
	},
	44: {
		Did("Bash(gh pr view 44)"),
		Then("Cache product images (#44) · sam · image-cache → main"),
		More("Keeps resized images in memory between requests."), "",
		Did("Bash(gh pr diff 44)"),
		Then("media/cache.go         | 62 +++++++++++++++++++"),
		More("media/store.go         | 23 ++++++----"),
		More("… +2 lines (ctrl+o to expand)"), "",
		Did("Read(media/cache.go)"), Then("Read 62 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "TTL|expire|Evict", path: "media")`), Then("No matches found"), "",
		Said("Nothing evicts an entry; seeing how the store calls it."), "",
		Did("Read(media/store.go)"), Then("Read 200 lines (ctrl+o to expand)"),
	},
	45: {
		Did("Bash(gh pr view 45)"),
		Then("Validate postcodes (#45) · dana · postcodes → main"),
		More("Rejects an address whose postcode doesn't fit its country."), "",
		Did("Bash(gh pr diff 45)"),
		Then("address/postcode.go      | 45 ++++++++++++++"),
		More("address/postcode_test.go | 32 ++++++++++"),
		More("… +1 line (ctrl+o to expand)"), "",
		Did("Read(address/postcode.go)"), Then("Read 58 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "\"GB\"", path: "address")`), Then("Found 2 files (ctrl+o to expand)"), "",
		Did("Bash(go test ./address/...)"), Then("ok   acme/shop/address   0.19s"), "",
		Said("The GB pattern has no space in it; reading the tests."), "",
		Did("Read(address/postcode_test.go)"), Then("Read 32 lines (ctrl+o to expand)"),
	},
	46: {
		Did("Bash(gh pr view 46)"),
		Then("Show stock on the product page (#46) · maria · stock-badge → main"),
		More("A badge on the product page: in stock, 3 left, sold out."), "",
		Did("Bash(gh pr diff 46)"),
		Then("web/product/StockBadge.tsx | 48 ++++++++++++++++"),
		More("web/product/Product.tsx    |  9 +++--"),
		More("… +3 lines (ctrl+o to expand)"), "",
		Did("Read(web/product/StockBadge.tsx)"), Then("Read 48 lines (ctrl+o to expand)"), "",
		Did(`Search(pattern: "useStock", path: "web")`), Then("Found 2 files (ctrl+o to expand)"), "",
		Did("Read(web/i18n/de.json)"), Then("Read 243 lines (ctrl+o to expand)"), "",
		Did("Bash(npm run lint:i18n)"), Then("125 passing"),
	},
}

func reviewScreen(n int, stage int) []string {
	num := strconv.Itoa(n)
	out := joined(Welcome(cwdOf(branchOf(n))), []string{"", Asked("review pull request #" + num + " and post one comment"), ""}, reviewSteps[n])
	switch stage {
	case 0:
		return append(out, "", Thinking("Writing the review…"))
	case 1:
		return joined(out, []string{"", Said(commentOf(n)), "", Did("Comment on #" + num)}, waiting)
	}
	return append(out, "", Said(commentOf(n)), "", Did("Posted comment on #"+num))
}

func commentOf(n int) string {
	for _, r := range reviews {
		if r.n == n {
			return r.comment
		}
	}
	return ""
}

var claude38Before = joined(Welcome(cwdOf("fix-coupon-stacking")), []string{"",
	Asked(Prompt38), "",
	Did("Read #38's 3 review comments"),
	Then("dana: Two 10% coupons give 19% off. Should only the best one count?"),
	More("dana: Float math on money: we have Money for this."),
	More("sam: A test for two coupons, please."), "",
	Did("Read(cart/coupons.go)"), Then("Read 61 lines (ctrl+o to expand)"), "",
	Did("Read(cart/coupons_test.go)"), Then("Read 47 lines (ctrl+o to expand)"), "",
	Said("Only the best coupon should count: I'll apply it once, keep the money in Money, and add the test sam asked for."), "",
})

var claude38 = joined(claude38Before, []string{
	Did("Update(cart/coupons.go)"), Then("Updated cart/coupons.go with 3 additions and 3 removals"),
	More("… +12 lines (ctrl+o to expand)"), "",
	Did("Update(cart/coupons_test.go)"), Then("Updated cart/coupons_test.go with 8 additions"),
	More("… +9 lines (ctrl+o to expand)"), "",
	Did("Bash(go test ./cart/...)"), Then("ok   acme/shop/cart   0.38s"), "",
	Did("Staged the ship: commit, push, replies"),
}, waiting)

var claude38Note = joined(claude38[:len(claude38)-len(waiting)], []string{
	Then("You sent 1 note back"), "",
	Bold + "Your note on cart/coupons.go:38" + Off,
	Faint + "  38   discount := float64(total) * best / 100" + Off,
	"  " + Note38, "",
	Did("Read(cart/money.go)"), Then("Read 34 lines (ctrl+o to expand)"), "",
	Said("Money has Percent, so line 38 can take the discount off the total with no float on the way."), "",
	Did("Update(cart/coupons.go)"), Then("Updated cart/coupons.go with 1 addition and 1 removal"),
	More(Red + "38 -   discount := float64(total) * best / 100" + Off),
	More(Green + "38 +   total -= total.Percent(best)" + Off), "",
	Did("Bash(go test ./cart/...)"), Then("ok   acme/shop/cart   0.41s"), "",
	Did("Staged the ship again: proposal 2"),
}, waiting)

var claude38Done = joined(claude38Note[:len(claude38Note)-1-len(waiting)], []string{
	Did("Committed, pushed, and replied on #38"), "",
	Said("Shipped: dana is asked to look again."),
})
