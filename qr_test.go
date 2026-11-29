package qr

import (
	"bytes"
	"encoding/json"
	"errors"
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
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed: web/qr.js goes unchecked")
	}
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
	in, err := json.Marshal(texts)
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
	var got []*string
	if err := json.Unmarshal(out, &got); err != nil || len(got) != len(texts) {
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

// runner loads the script named first as a page's script and prints qr.encode
// of each text in the JSON list on its stdin: rows of 1 and 0, or null.
const runner = `
const fs = require('node:fs'), vm = require('node:vm');
const page = vm.createContext({ TextEncoder });
vm.runInContext(fs.readFileSync(process.argv[1], 'utf8'), page);
const encode = vm.runInContext('qr.encode', page);
const texts = JSON.parse(fs.readFileSync(0, 'utf8'));
process.stdout.write(JSON.stringify(texts.map(t => {
	const rows = encode(t);
	return rows && rows.map(r => r.map(d => d ? '1' : '0').join('')).join('\n');
})));
`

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
