package content

import "testing"

func TestRewriteDestinations(t *testing.T) {
	const id = "0198c0de-0000-7000-8000-000000000001"
	got := RewriteDestinations("[a](x.md) ![b](b%20c.png \"T\") [![i](b.png)](x.md) `[a](x.md)`\n\n"+
		"| [a](x.md) |\n|---|\n| [[x\\|y]] |\n\n[[x#k|y]] [web](https://x.de/a_(b))\n\n```\n[a](x.md)\n```\n\n[d]: x.md\n",
		func(d Dest) (NewDest, bool) {
			switch d.URL {
			case "x.md", "x", "x#k":
				return NewDest{EntryID: id, Title: "Ti[t]el"}, true
			case "b%20c.png", "b.png":
				return NewDest{URL: "/files/1"}, true
			case "https://x.de/a_(b)":
				return NewDest{}, false
			}
			t.Errorf("unerwartet: %+v", d)
			return NewDest{}, false
		})
	want := "[[" + id + "|Ti(t)el]] ![b](/files/1 \"T\") [![i](/files/1)](/e/" + id + ") `[a](x.md)`\n\n" +
		"| [[" + id + "\\|Ti(t)el]] |\n|---|\n| [[" + id + "\\|Ti(t)el]] |\n\n[[" + id + "|Ti(t)el]] [web](https://x.de/a_(b))\n\n```\n[a](x.md)\n```\n\n[d]: /e/" + id + "\n"
	if got != want {
		t.Errorf("\n%s\nstatt\n%s", got, want)
	}
}
