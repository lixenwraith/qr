# qr

QR code symbols (ISO/IEC 18004) for short text such as a link: byte mode at
error correction level M, versions 1 to 10, so up to 213 bytes. A Go package
with no dependencies, and `web/qr.js`, the same encoder for a page. It was
made for the [ViF](https://github.com/lixenwraith/vif) lobby, which shows a
game's link as a code for a phone held up to the screen.

## Install

```
go get github.com/lixenwraith/qr
```

Go 1.27+. Standard library only.

## Go

```go
rows, err := qr.Encode("https://lixen.com/vif/lobby/")
// rows[y][x] is true for a dark module; err is qr.ErrTooLong past qr.MaxLen bytes
```

The symbol is the smallest version that holds the text's bytes, under the mask
the standard's penalty rules choose, read as Project Nayuki's encoder reads
them. It carries no quiet zone: a reader needs four light modules around it,
and dark modules on light, whatever the page's theme.

## Page

`web/qr.js` is a classic script with no dependencies, for a page whose policy
allows only its own scripts:

```html
<script src="qr.js"></script>
```

```js
const rows = qr.encode(link);   // rows of booleans, or null past 213 bytes
```

It encodes the text's UTF-8 bytes, as `Encode` does a string's, and mirrors
`qr.go` function for function: a change to one is made to the other.

## Tests

`go test ./...` holds `Encode` to symbols another encoder made,
`testdata/reference.txt`: texts at both ends of every version's range, under
all eight masks between them. It holds `web/qr.js` to `Encode` for every
length up to one past `MaxLen`, run by `node`, and skips that test where
`node` is not installed.

## License

See `LICENSE`.
