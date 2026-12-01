package qr

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Symbols another encoder made (Project Nayuki's, with its choice of mask) for
// texts at both ends of every version's range, which between them take all
// eight masks, and for a lobby's link: testdata/reference.txt, each a quoted
// text and its rows. One byte past MaxLen makes no symbol.
func TestEncodeMatchesReference(t *testing.T) {
	raw, err := os.ReadFile("testdata/reference.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range strings.Split(strings.TrimSpace(string(raw)), "\n\n") {
		text, want, _ := strings.Cut(block, "\n")
		text, err := strconv.Unquote(text)
		if err != nil {
			t.Fatalf("reference text %s: %v", block[:min(len(block), 40)], err)
		}
		rows, err := Encode(text)
		if err != nil {
			t.Errorf("%d bytes: %v", len(text), err)
			continue
		}
		if got := draw(rows, '#', '.'); got != want {
			t.Errorf("%d bytes: symbol is not the reference's:\n%s", len(text), got)
		}
	}
	if _, err := Encode(strings.Repeat("a", MaxLen+1)); !errors.Is(err, ErrTooLong) {
		t.Errorf("%d bytes: err = %v, want ErrTooLong", MaxLen+1, err)
	}
}

// web/qr.js gives the symbol Encode gives, module for module, for every length
// up to one past MaxLen, two-byte letters among them, as a page loads it, run
// by node; without node installed the test is skipped.
func TestScriptMatchesEncode(t *testing.T) {
	var texts []string
	for n := range MaxLen + 2 {
		var b strings.Builder
		for i := 0; b.Len() < n; i++ {
			if i%7 == 3 && n-b.Len() >= 2 {
				b.WriteString("é")
			} else {
				b.WriteByte(" !#%&+-./0123456789:=?ABCZ_abcxyz~"[i*31%34])
			}
		}
		texts = append(texts, b.String())
	}
	var got []*string
	if err := json.Unmarshal(script(t, runner, texts), &got); err != nil || len(got) != len(texts) {
		t.Fatalf("node printed %d symbols for %d texts (%v)", len(got), len(texts), err)
	}
	for i, text := range texts {
		rows, err := Encode(text)
		switch {
		case err != nil && got[i] != nil:
			t.Errorf("%d bytes: qr.js made a symbol, Encode refused: %v", len(text), err)
		case err == nil && got[i] == nil:
			t.Errorf("%d bytes: qr.js made no symbol", len(text))
		case err == nil && *got[i] != draw(rows, '1', '0'):
			t.Errorf("%d bytes: qr.js's symbol is not Encode's", len(text))
		}
	}
}

// runner prints qr.encode of each text in the JSON list on its stdin: rows of 1
// and 0, or null.
const runner = page + `
const texts = JSON.parse(fs.readFileSync(0, 'utf8'));
process.stdout.write(JSON.stringify(texts.map(t => {
	const rows = qr.encode(t);
	return rows && rows.map(r => r.map(d => d ? '1' : '0').join('')).join('\n');
})));
`

// SVG paints exactly the symbol's dark modules, a rectangle a run, inside a view
// that keeps the quiet zone around them, and a backdrop between the white and them.
func TestSVGDrawsTheSymbolInItsQuietZone(t *testing.T) {
	for _, text := range []string{"a", "https://lixen.com/vif/lobby/", strings.Repeat("z", MaxLen)} {
		rows, err := Encode(text)
		if err != nil {
			t.Fatal(err)
		}
		n, doc := len(rows), SVG(rows, `<circle r="1"/>`)
		if want := fmt.Sprintf(`viewBox="-4 -4 %d %d"`, n+8, n+8); !strings.Contains(doc, want) {
			t.Errorf("%d bytes: no %s in %.120s", len(text), want, doc)
		}
		white, back, dark := strings.Index(doc, "<rect"), strings.Index(doc, `<g opacity="0.3"><circle r="1"/></g>`), strings.Index(doc, "<path")
		if white < 0 || back < white || dark < back {
			t.Errorf("%d bytes: white, backdrop and modules at %d, %d, %d", len(text), white, back, dark)
		}
		d := doc[strings.Index(doc, ` d="`)+4:]
		painted := make([][]bool, n)
		for y := range painted {
			painted[y] = make([]bool, n)
		}
		for _, run := range strings.Split(d[:strings.IndexByte(d, '"')], "z") {
			var x, y, w, back int
			if run == "" {
				continue
			}
			if _, err := fmt.Sscanf(run, "M%d %dh%dv1H%d", &x, &y, &w, &back); err != nil || back != x {
				t.Fatalf("%d bytes: run %q: %v", len(text), run, err)
			}
			for i := x; i < x+w; i++ {
				if painted[y][i] {
					t.Fatalf("%d bytes: module %d,%d painted twice", len(text), i, y)
				}
				painted[y][i] = true
			}
		}
		if draw(painted, '#', '.') != draw(rows, '#', '.') {
			t.Errorf("%d bytes: the path paints other modules than the symbol's", len(text))
		}
	}
}

// web/qr.js draws the document SVG draws, with a backdrop and without, as a page
// loads it, run by node; without node installed the test is skipped.
func TestScriptMatchesSVG(t *testing.T) {
	texts := []string{"a", "https://lixen.com/vif/lobby/", strings.Repeat("é", 100)}
	backdrops := []string{"", `<polygon points="0,0 9,0 0,9" fill="red"/>`}
	var got []string
	if err := json.Unmarshal(script(t, svgRunner, map[string][]string{"texts": texts, "backdrops": backdrops}), &got); err != nil {
		t.Fatal(err)
	}
	i := 0
	for _, text := range texts {
		rows, err := Encode(text)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range backdrops {
			if i >= len(got) || got[i] != SVG(rows, b) {
				t.Errorf("%d bytes, backdrop %q: qr.svg's document is not SVG's", len(text), b)
			}
			i++
		}
	}
}

// svgRunner prints qr.svg of each text's symbol under each backdrop, texts then
// backdrops, given as {texts, backdrops} on its stdin.
const svgRunner = page + `
const { texts, backdrops } = JSON.parse(fs.readFileSync(0, 'utf8'));
process.stdout.write(JSON.stringify(texts.flatMap(t => backdrops.map(b => qr.svg(qr.encode(t), b)))));
`

// page loads web/qr.js, named first on the command line, as a page's script.
const page = `
const fs = require('node:fs'), vm = require('node:vm');
const qr = (() => {
	const page = vm.createContext({ TextEncoder });
	vm.runInContext(fs.readFileSync(process.argv[1], 'utf8'), page);
	return vm.runInContext('qr', page);
})();
`

// script runs a runner on web/qr.js with input as JSON on its stdin and returns
// what it prints; without node installed the test is skipped.
func script(t *testing.T, runner string, input any) []byte {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed: web/qr.js goes unchecked")
	}
	in, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "-e", runner, "web/qr.js")
	cmd.Stdin = bytes.NewReader(in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, stderr.String())
	}
	return out
}

func draw(rows [][]bool, dark, light byte) string {
	var b strings.Builder
	for y, row := range rows {
		if y > 0 {
			b.WriteByte('\n')
		}
		for _, d := range row {
			if d {
				b.WriteByte(dark)
			} else {
				b.WriteByte(light)
			}
		}
	}
	return b.String()
}
