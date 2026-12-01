// Package qr encodes text as a QR code symbol (ISO/IEC 18004) in byte mode at
// error correction level M, in the smallest of versions 1 to 10 that holds it,
// under the mask the standard's penalty rules choose, and draws one as SVG.
// web/qr.js is the same for a page, function for function; the tests hold it to this.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// MaxLen is the most bytes a symbol holds: version 10 at level M.
const MaxLen = 213

// quiet is the light margin a reader needs around a symbol, in modules.
const quiet = 4

// ErrTooLong refuses text longer than MaxLen bytes.
var ErrTooLong = errors.New("qr: text longer than 213 bytes")

// Error correction codewords a block, and blocks, at level M in versions 1 to 10.
var (
	eccLen = [...]int{10, 16, 26, 18, 24, 16, 18, 22, 22, 26}
	blocks = [...]int{1, 1, 1, 2, 2, 4, 4, 4, 5, 5}
)

// The eight mask patterns by number: each flips the codeword modules it selects.
var masks = [...]func(x, y int) bool{
	func(x, y int) bool { return (x+y)%2 == 0 },
	func(x, y int) bool { return y%2 == 0 },
	func(x, y int) bool { return x%3 == 0 },
	func(x, y int) bool { return (x+y)%3 == 0 },
	func(x, y int) bool { return (x/3+y/2)%2 == 0 },
	func(x, y int) bool { return x*y%2+x*y%3 == 0 },
	func(x, y int) bool { return (x*y%2+x*y%3)%2 == 0 },
	func(x, y int) bool { return ((x+y)%2+x*y%3)%2 == 0 },
}

// Encode returns text's symbol as its rows of modules, true for dark, without
// the light quiet zone, four modules wide, that a reader needs around it.
func Encode(text string) ([][]bool, error) {
	ver := 1
	for ver <= len(blocks) && len(text) > capacity(ver) {
		ver++
	}
	if ver > len(blocks) {
		return nil, ErrTooLong
	}
	s := newSymbol(ver)
	s.place(codewords(ver, []byte(text)))
	best, least := 0, 0
	for m := range masks {
		s.mask(m)
		if p := s.penalty(); m == 0 || p < least {
			best, least = m, p
		}
		s.mask(m) // a mask is its own inverse
	}
	s.mask(best)
	return s.dark, nil
}

// SVG draws a symbol, as Encode returns it, as an SVG document in modules: its dark
// modules as one black path on white, with the quiet zone around them. A backdrop is
// SVG markup in the same units, the symbol spanning 0 to len(rows), drawn under the
// dark modules at 30% over the white: a picture shows pale in the light modules, never
// dark enough for a reader to take for a dark one.
func SVG(rows [][]bool, backdrop string) string {
	side := len(rows) + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-%d -%d %d %d">`, quiet, quiet, side, side)
	fmt.Fprintf(&b, `<rect x="-%d" y="-%d" width="%d" height="%d" fill="#fff"/>`, quiet, quiet, side, side)
	if backdrop != "" {
		b.WriteString(`<g opacity="0.3">` + backdrop + `</g>`)
	}
	b.WriteString(`<path fill="#000" shape-rendering="crispEdges" d="` + path(rows) + `"/></svg>`)
	return b.String()
}

// path is the dark modules as path data: a rectangle for each run of them in a row.
func path(rows [][]bool) string {
	var b strings.Builder
	for y, row := range rows {
		for x := 0; x < len(row); x++ {
			if !row[x] {
				continue
			}
			from := x
			for x+1 < len(row) && row[x+1] {
				x++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1H%dz", from, y, x-from+1, from)
		}
	}
	return b.String()
}

// capacity is the most bytes version ver holds.
func capacity(ver int) int {
	return (dataLen(ver)*8 - 4 - countBits(ver)) / 8
}

// dataLen counts version ver's data codewords, those error correction leaves.
func dataLen(ver int) int {
	return rawModules(ver)/8 - eccLen[ver-1]*blocks[ver-1]
}

// countBits is the width of byte mode's length field, which widens at version 10.
func countBits(ver int) int {
	if ver < 10 {
		return 8
	}
	return 16
}

// rawModules counts the modules left to codewords and remainder bits once the
// function patterns and the format and version information are drawn.
func rawModules(ver int) int {
	n := (16*ver+128)*ver + 64
	if ver >= 2 {
		k := ver/7 + 2 // alignment patterns along an axis
		n -= (25*k-10)*k - 55
		if ver >= 7 {
			n -= 36
		}
	}
	return n
}

// codewords is data in byte mode, padded to the version's capacity and split
// into its blocks, each with its error correction: the data codewords of every
// block in turn, then the error correction's, the order they are placed in.
func codewords(ver int, data []byte) []byte {
	var bits []byte
	put := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, byte(v>>i&1))
		}
	}
	put(0b0100, 4)
	put(len(data), countBits(ver))
	for _, b := range data {
		put(int(b), 8)
	}
	room := dataLen(ver) * 8
	put(0, min(4, room-len(bits))) // the terminator, cut short at capacity
	put(0, -len(bits)&7)
	for pad := 0xEC; len(bits) < room; pad ^= 0xEC ^ 0x11 {
		put(pad, 8)
	}
	full := make([]byte, room/8)
	for i, b := range bits {
		full[i/8] |= b << (7 - i%8)
	}

	n, ecc := blocks[ver-1], eccLen[ver-1]
	total := rawModules(ver) / 8
	short := n - total%n // the first blocks, one data codeword shorter than the rest
	div := divisor(ecc)
	var dat, cor [][]byte
	for i, k := 0, 0; i < n; i++ {
		l := total/n - ecc
		if i >= short {
			l++
		}
		dat = append(dat, full[k:k+l])
		cor = append(cor, remainder(full[k:k+l], div))
		k += l
	}
	out := make([]byte, 0, total)
	for _, part := range [][][]byte{dat, cor} {
		for i := range len(part[n-1]) {
			for _, b := range part {
				if i < len(b) {
					out = append(out, b[i])
				}
			}
		}
	}
	return out
}

// divisor is the Reed-Solomon generator polynomial of degree n, the product of
// (x - 2^i) for i below n, its coefficients highest first, the leading 1 implied.
func divisor(n int) []byte {
	d := make([]byte, n)
	d[n-1] = 1
	root := byte(1)
	for range n {
		for j := range d {
			d[j] = mul(d[j], root)
			if j+1 < n {
				d[j] ^= d[j+1]
			}
		}
		root = mul(root, 2)
	}
	return d
}

// remainder is data's remainder by div: its error correction codewords.
func remainder(data, div []byte) []byte {
	r := make([]byte, len(div))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i, c := range div {
			r[i] ^= mul(c, f)
		}
	}
	return r
}

// mul multiplies in GF(2^8) modulo x^8 + x^4 + x^3 + x^2 + 1, the QR code's field.
func mul(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x11D
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z)
}

// A symbol in the making: its modules, and which of them belong to function
// patterns, which neither the codewords nor a mask touch.
type symbol struct {
	size  int
	dark  [][]bool
	fixed [][]bool
}

func newSymbol(ver int) *symbol {
	n := 4*ver + 17
	s := &symbol{size: n, dark: make([][]bool, n), fixed: make([][]bool, n)}
	for y := range n {
		s.dark[y] = make([]bool, n)
		s.fixed[y] = make([]bool, n)
	}
	for i := range n { // the timing patterns, which the finders then overlap
		s.set(6, i, i%2 == 0)
		s.set(i, 6, i%2 == 0)
	}
	for _, c := range [][2]int{{3, 3}, {n - 4, 3}, {3, n - 4}} { // each with its light separator
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				if x, y := c[0]+dx, c[1]+dy; x >= 0 && x < n && y >= 0 && y < n {
					d := max(dx, -dx, dy, -dy)
					s.set(x, y, d != 2 && d != 4)
				}
			}
		}
	}
	at := alignment(ver)
	last := len(at) - 1
	for i, cx := range at {
		for j, cy := range at {
			if i == 0 && j == 0 || i == 0 && j == last || i == last && j == 0 {
				continue // a finder's corner
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					s.set(cx+dx, cy+dy, max(dx, -dx, dy, -dy) != 1)
				}
			}
		}
	}
	s.format(0) // holds the format modules for the mask to come
	if ver >= 7 {
		rem := ver
		for range 12 {
			rem = rem<<1 ^ (rem>>11)*0x1F25
		}
		bits := ver<<12 | rem
		for i := range 18 {
			a, b := n-11+i%3, i/3
			s.set(a, b, bits>>i&1 == 1)
			s.set(b, a, bits>>i&1 == 1)
		}
	}
	return s
}

// set draws a function module: x is its column and y its row.
func (s *symbol) set(x, y int, on bool) {
	s.dark[y][x] = on
	s.fixed[y][x] = true
}

// alignment lists where version ver's alignment patterns center along either
// axis, the corners the finders hold included.
func alignment(ver int) []int {
	if ver == 1 {
		return nil
	}
	k := ver/7 + 2
	step := (ver*8 + k*3 + 5) / (k*4 - 4) * 2
	at := make([]int, k)
	at[0] = 6
	for i := 1; i < k; i++ {
		at[i] = 4*ver + 10 - (k-1-i)*step
	}
	return at
}

// place lays the codewords' bits out in the standard's zigzag: up and down two
// columns at a time from the bottom right, stepping over the timing column and
// past function modules. The remainder bits stay light.
func (s *symbol) place(data []byte) {
	i, n := 0, s.size
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for v := range n {
			for j := range 2 {
				x, y := right-j, v
				if (right+1)&2 == 0 {
					y = n - 1 - v // upward
				}
				if !s.fixed[y][x] && i < len(data)*8 {
					s.dark[y][x] = data[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

// mask flips the modules mask m selects and draws m's format information.
func (s *symbol) mask(m int) {
	for y, row := range s.dark {
		for x := range row {
			if !s.fixed[y][x] && masks[m](x, y) {
				row[x] = !row[x]
			}
		}
	}
	s.format(m)
}

// format draws the format information of level M and mask m, its copy beside
// the top left finder and its copy split under the top right and beside the
// bottom left one, and the dark module above that last.
func (s *symbol) format(m int) {
	rem := m // level M's two bits are zeros
	for range 10 {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	bits := (m<<10 | rem) ^ 0x5412
	n := s.size
	for i := range 15 {
		on := bits>>i&1 == 1
		switch {
		case i < 6:
			s.set(8, i, on)
		case i < 8:
			s.set(8, i+1, on)
		case i == 8:
			s.set(7, 8, on)
		default:
			s.set(14-i, 8, on)
		}
		if i < 8 {
			s.set(n-1-i, 8, on)
		} else {
			s.set(8, n-15+i, on)
		}
	}
	s.set(8, n-8, true)
}

// penalty scores the symbol by the standard's four rules, as Project Nayuki's
// encoder reads them: runs of five or more alike, 2×2 blocks alike, finder-like
// runs (the quiet zone counted light), and the dark modules' distance from half.
func (s *symbol) penalty() int {
	n, p := s.size, 0
	for _, down := range []bool{false, true} {
		for a := range n {
			on, run := false, 0
			var h [7]int
			for b := range n {
				d := s.dark[a][b]
				if down {
					d = s.dark[b][a]
				}
				if d == on {
					run++
					if run == 5 {
						p += 3
					} else if run > 5 {
						p++
					}
					continue
				}
				s.push(&h, run)
				if !on {
					p += 40 * finders(&h)
				}
				on, run = d, 1
			}
			if on {
				s.push(&h, run)
				run = 0
			}
			s.push(&h, run+n) // the quiet zone after the line
			p += 40 * finders(&h)
		}
	}
	dark := 0
	for y := range n {
		for x := range n {
			d := s.dark[y][x]
			if d {
				dark++
			}
			if x+1 < n && y+1 < n && d == s.dark[y][x+1] && d == s.dark[y+1][x] && d == s.dark[y+1][x+1] {
				p += 3
			}
		}
	}
	total := n * n
	return p + ((max(dark*20-total*10, total*10-dark*20)+total-1)/total-1)*10
}

// push records a line's run length, latest first; the line's first run also
// counts the quiet zone before it as light.
func (s *symbol) push(h *[7]int, run int) {
	if h[0] == 0 {
		run += s.size
	}
	copy(h[1:], h[:6])
	h[0] = run
}

// finders counts the finder-like runs that the light run just pushed closes:
// dark 1:1:3:1:1, light four wide on one side and at least one on the other.
func finders(h *[7]int) int {
	n := h[1]
	if n == 0 || h[2] != n || h[3] != 3*n || h[4] != n || h[5] != n {
		return 0
	}
	c := 0
	if h[0] >= 4*n && h[6] >= n {
		c++
	}
	if h[6] >= 4*n && h[0] >= n {
		c++
	}
	return c
}
