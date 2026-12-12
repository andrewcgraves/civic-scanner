package extract

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

var fuzzContentTypes = []string{"", "text/html", "text/html; charset=utf-8", "text/html; charset=windows-1252", "text/html; charset=shift_jis"}

func withHiddenText(text string, body []byte) []byte {
	return append([]byte("<script>"+text+"</script><style>"+text+"</style>"), body...)
}

func FuzzHTMLText(f *testing.F) {
	seed, err := os.ReadFile("testdata/imperva_interstitial.html")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(uint8(0), seed)
	f.Add(uint8(2), []byte("<table><tr><th>Item</th><td>Approve &amp; file</td></tr></table><p>Next<br>line"))
	f.Add(uint8(3), []byte("<p>caf\xe9</p>"))
	f.Add(uint8(0), []byte(`<meta charset="shift_jis"><p>`+"\x82\xa0"))
	f.Add(uint8(1), []byte("<noscript>hidden</noscript><svg><text>x</text></svg><template>t</template>visible"))
	f.Add(uint8(2), []byte("plain text, no markup"))
	f.Add(uint8(2), []byte(strings.Repeat("<div>", 600)))
	f.Fuzz(func(t *testing.T, which uint8, body []byte) {
		contentType := fuzzContentTypes[int(which)%len(fuzzContentTypes)]
		text, err := htmlText(contentType, body)
		if err != nil {
			if !errors.Is(err, ErrMalformed) {
				t.Fatalf("unclassified error: %v", err)
			}
			return
		}
		a, errA := htmlText(contentType, withHiddenText("alpha", body))
		b, errB := htmlText(contentType, withHiddenText("bravo", body))
		if (errA == nil) != (errB == nil) || a != b {
			t.Fatalf("script and style text changed the output: %q, %v versus %q, %v", a, errA, b, errB)
		}
		if contentType == "text/html; charset=utf-8" && utf8.Valid(body) && !bytes.ContainsAny(body, "<&\r\x00") &&
			!bytes.HasPrefix(body, []byte("\xef\xbb\xbf")) && len(bytes.TrimLeft(body, " \t\n\f")) == len(body) && text != string(body) {
			t.Fatalf("plain text %q came out as %q", body, text)
		}
	})
}
