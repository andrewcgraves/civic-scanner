package agendadiff_test

import (
	"html"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/andrewcgraves/civic-scanner/api/internal/agendadiff"
)

func agendaLine() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.SampledFrom([]string{
			"", "Page 3 of 10", "— 4 —", "12", "2 / 9", "BOARD OF DIRECTORS - Page 2", "Page 1 of 2 Regular Meeting",
			"> quoted note", "o bullet item", "~~struck~~ kept", "![logo](x.png)", "[Staff report](https://example.com/a.pdf)",
			"<https://example.com/b>", "co-", "operation", "$1,250,000.00", "R&amp;D", "ﬁnance", "Item 5.A", "\\*escaped\\*",
		}),
		rapid.StringMatching(`[A-Za-z0-9 ,.;:$%()'-]{0,40}`),
		rapid.String(),
	)
}

func agendaText() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		return strings.Join(rapid.SliceOfN(agendaLine(), 0, 30).Draw(t, "lines"), "\n")
	})
}

func TestComparingATextWithItselfFindsNoChange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := agendaText().Draw(t, "text")
		diff, err := agendadiff.Compare(t.Context(), text, text)
		if err != nil {
			t.Fatal(err)
		}
		if len(diff.Changes) != 0 || diff.Coarse || diff.TooLarge || !diff.Equivalent() {
			t.Fatalf("Compare(x, x) = %+v", diff)
		}
	})
}

func TestEquivalentIsReflexiveAndSymmetric(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		a := agendaText().Draw(t, "a")
		if !agendadiff.Equivalent(t.Context(), a, a) {
			t.Fatalf("%q is not equivalent to itself", a)
		}
		b := rapid.OneOf(agendaText(), rapid.Just(a+"\n"+agendaLine().Draw(t, "extra line"))).Draw(t, "b")
		if agendadiff.Equivalent(t.Context(), a, b) != agendadiff.Equivalent(t.Context(), b, a) {
			t.Fatalf("Equivalent(%q, %q) differs from Equivalent(%q, %q)", a, b, b, a)
		}
	})
}

var ligatureOf = strings.NewReplacer("ffi", "ﬃ", "ffl", "ﬄ", "ff", "ﬀ", "fi", "ﬁ", "fl", "ﬂ")

func cosmeticEdit(t *rapid.T, line string) string {
	switch rapid.IntRange(0, 4).Draw(t, "edit") {
	case 0:
		return ligatureOf.Replace(line)
	case 1:
		if strings.Contains(line, "&") {
			return line
		}
		return html.EscapeString(line)
	case 2:
		return strings.ReplaceAll(line, " ", "  ")
	case 3:
		return line + "\n" + rapid.SampledFrom([]string{"Page 9001 of 9002", "— 9001 —", "9001 / 9002", "PAGE 9001"}).Draw(t, "page marker")
	}
	return "  " + line + " \n"
}

func cosmeticallyEdited(t *rapid.T, text string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		if rapid.Bool().Draw(t, "edit line") {
			lines[i] = cosmeticEdit(t, lines[i])
		}
	}
	return "\n" + strings.Join(lines, "\n") + "\n\n"
}

func contentEdited(t *rapid.T, text string) string {
	lines := strings.Split(text, "\n")
	at := rapid.IntRange(0, len(lines)).Draw(t, "at")
	added := "Item " + rapid.StringMatching(`[a-z]{4,8}`).Draw(t, "word") + " approves contract " + rapid.StringMatching(`[1-9][0-9]{4}`).Draw(t, "number")
	return strings.Join(slices.Insert(lines, at, added), "\n")
}

func TestCompareAgreesWithEquivalent(t *testing.T) {
	var cosmetic, cosmeticEquivalent, content, contentEquivalent int
	rapid.Check(t, func(t *rapid.T) {
		a := agendaText().Draw(t, "a")
		isCosmetic := rapid.Bool().Draw(t, "cosmetic")
		edit := contentEdited
		if isCosmetic {
			edit = cosmeticallyEdited
		}
		b := edit(t, a)
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			diff, err := agendadiff.Compare(t.Context(), pair[0], pair[1])
			if err != nil {
				t.Fatal(err)
			}
			if diff.Equivalent() != agendadiff.Equivalent(t.Context(), pair[0], pair[1]) {
				t.Fatalf("Compare(%q, %q) = %+v, Equivalent = %v", pair[0], pair[1], diff, !diff.Equivalent())
			}
		}
		equivalent := agendadiff.Equivalent(t.Context(), a, b)
		if isCosmetic {
			cosmetic++
			if equivalent {
				cosmeticEquivalent++
			}
		} else {
			content++
			if equivalent {
				contentEquivalent++
			}
		}
	})
	if cosmeticEquivalent*10 < cosmetic*8 {
		t.Errorf("%d of %d cosmetic edits were equivalent, want at least 80%%", cosmeticEquivalent, cosmetic)
	}
	if contentEquivalent*10 > content {
		t.Errorf("%d of %d content edits were equivalent, want at most 10%%", contentEquivalent, content)
	}
}
