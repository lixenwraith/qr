/* QR code symbols for a page: the Go package's Encode and SVG, function for
   function, which its tests hold this file to. qr.encode(text) is the symbol of
   text's UTF-8 bytes as rows of modules, true for dark, without the quiet zone
   four modules wide that a reader needs around it; null past 213 bytes.
   qr.svg(rows, backdrop) draws one as an SVG document's markup. */
const qr = (() => {
    'use strict';

    // The light margin a reader needs around a symbol, in modules.
    const quiet = 4;

    // Error correction codewords a block, and blocks, at level M in versions 1 to 10.
    const eccLen = [10, 16, 26, 18, 24, 16, 18, 22, 22, 26];
    const blocks = [1, 1, 1, 2, 2, 4, 4, 4, 5, 5];

    // The eight mask patterns by number: each flips the codeword modules it selects.
    const masks = [
        (x, y) => (x + y) % 2 === 0,
        (x, y) => y % 2 === 0,
        (x, y) => x % 3 === 0,
        (x, y) => (x + y) % 3 === 0,
        (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0,
        (x, y) => x * y % 2 + x * y % 3 === 0,
        (x, y) => (x * y % 2 + x * y % 3) % 2 === 0,
        (x, y) => ((x + y) % 2 + x * y % 3) % 2 === 0,
    ];

    function encode(text) {
        const data = new TextEncoder().encode(text);
        let ver = 1;
        while (ver <= blocks.length && data.length > capacity(ver)) ver++;
        if (ver > blocks.length) return null;
        const s = symbol(ver);
        place(s, codewords(ver, data));
        let best = 0;
        let least = 0;
        for (let m = 0; m < masks.length; m++) {
            mask(s, m);
            const p = penalty(s);
            if (m === 0 || p < least) [best, least] = [m, p];
            mask(s, m);   // a mask is its own inverse
        }
        mask(s, best);
        return s.dark;
    }

    // A symbol as an SVG document in modules: its dark modules as one black path on
    // white, with the quiet zone around them. A backdrop is SVG markup in the same
    // units, the symbol spanning 0 to rows.length, drawn under the dark modules at 30%
    // over the white: a picture shows pale in the light modules, never dark enough for
    // a reader to take for a dark one.
    function svg(rows, backdrop = '') {
        const side = rows.length + 2 * quiet;
        return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-${quiet} -${quiet} ${side} ${side}">`
            + `<rect x="-${quiet}" y="-${quiet}" width="${side}" height="${side}" fill="#fff"/>`
            + (backdrop ? `<g opacity="0.3">${backdrop}</g>` : '')
            + `<path fill="#000" shape-rendering="crispEdges" d="${path(rows)}"/></svg>`;
    }

    // The dark modules as path data: a rectangle for each run of them in a row.
    function path(rows) {
        let d = '';
        rows.forEach((row, y) => {
            for (let x = 0; x < row.length; x++) {
                if (!row[x]) continue;
                const from = x;
                while (x + 1 < row.length && row[x + 1]) x++;
                d += `M${from} ${y}h${x - from + 1}v1H${from}z`;
            }
        });
        return d;
    }

    const capacity = ver => Math.floor((dataLen(ver) * 8 - 4 - countBits(ver)) / 8);

    const dataLen = ver => Math.floor(rawModules(ver) / 8) - eccLen[ver - 1] * blocks[ver - 1];

    // Byte mode's length field widens at version 10.
    const countBits = ver => ver < 10 ? 8 : 16;

    function rawModules(ver) {
        let n = (16 * ver + 128) * ver + 64;
        if (ver >= 2) {
            const k = Math.floor(ver / 7) + 2;   // alignment patterns along an axis
            n -= (25 * k - 10) * k - 55;
            if (ver >= 7) n -= 36;
        }
        return n;
    }

    function codewords(ver, data) {
        const bits = [];
        const put = (v, n) => {
            for (let i = n - 1; i >= 0; i--) bits.push(v >>> i & 1);
        };
        put(0b0100, 4);
        put(data.length, countBits(ver));
        for (const b of data) put(b, 8);
        const room = dataLen(ver) * 8;
        put(0, Math.min(4, room - bits.length));   // the terminator, cut short at capacity
        put(0, -bits.length & 7);
        for (let pad = 0xEC; bits.length < room; pad ^= 0xEC ^ 0x11) put(pad, 8);
        const full = new Uint8Array(room / 8);
        bits.forEach((b, i) => { full[i >>> 3] |= b << (7 - i % 8); });

        const n = blocks[ver - 1];
        const ecc = eccLen[ver - 1];
        const total = Math.floor(rawModules(ver) / 8);
        const short = n - total % n;   // the first blocks, one data codeword shorter than the rest
        const div = divisor(ecc);
        const dat = [];
        const cor = [];
        for (let i = 0, k = 0; i < n; i++) {
            const l = Math.floor(total / n) - ecc + (i >= short ? 1 : 0);
            dat.push(full.subarray(k, k + l));
            cor.push(remainder(full.subarray(k, k + l), div));
            k += l;
        }
        const out = [];
        for (const part of [dat, cor]) {
            for (let i = 0; i < part[n - 1].length; i++) {
                for (const b of part) if (i < b.length) out.push(b[i]);
            }
        }
        return out;
    }

    function divisor(n) {
        const d = new Uint8Array(n);
        d[n - 1] = 1;
        let root = 1;
        for (let i = 0; i < n; i++) {
            for (let j = 0; j < n; j++) {
                d[j] = mul(d[j], root);
                if (j + 1 < n) d[j] ^= d[j + 1];
            }
            root = mul(root, 2);
        }
        return d;
    }

    function remainder(data, div) {
        const r = new Uint8Array(div.length);
        for (const b of data) {
            const f = b ^ r[0];
            r.copyWithin(0, 1);
            r[r.length - 1] = 0;
            div.forEach((c, i) => { r[i] ^= mul(c, f); });
        }
        return r;
    }

    function mul(x, y) {
        let z = 0;
        for (let i = 7; i >= 0; i--) {
            z = z << 1 ^ (z >>> 7) * 0x11D;
            z ^= (y >>> i & 1) * x;
        }
        return z;
    }

    function symbol(ver) {
        const n = 4 * ver + 17;
        const grid = () => Array.from({ length: n }, () => new Array(n).fill(false));
        const s = { size: n, dark: grid(), fixed: grid() };
        for (let i = 0; i < n; i++) {   // the timing patterns, which the finders then overlap
            set(s, 6, i, i % 2 === 0);
            set(s, i, 6, i % 2 === 0);
        }
        for (const [cx, cy] of [[3, 3], [n - 4, 3], [3, n - 4]]) {   // each with its light separator
            for (let dy = -4; dy <= 4; dy++) {
                for (let dx = -4; dx <= 4; dx++) {
                    const x = cx + dx;
                    const y = cy + dy;
                    const d = Math.max(Math.abs(dx), Math.abs(dy));
                    if (x >= 0 && x < n && y >= 0 && y < n) set(s, x, y, d !== 2 && d !== 4);
                }
            }
        }
        const at = alignment(ver);
        const last = at.length - 1;
        at.forEach((cx, i) => at.forEach((cy, j) => {
            if (i === 0 && j === 0 || i === 0 && j === last || i === last && j === 0) return;   // a finder's corner
            for (let dy = -2; dy <= 2; dy++) {
                for (let dx = -2; dx <= 2; dx++) set(s, cx + dx, cy + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
            }
        }));
        format(s, 0);   // holds the format modules for the mask to come
        if (ver >= 7) {
            let rem = ver;
            for (let i = 0; i < 12; i++) rem = rem << 1 ^ (rem >>> 11) * 0x1F25;
            const bits = ver << 12 | rem;
            for (let i = 0; i < 18; i++) {
                const a = n - 11 + i % 3;
                const b = Math.floor(i / 3);
                set(s, a, b, (bits >>> i & 1) === 1);
                set(s, b, a, (bits >>> i & 1) === 1);
            }
        }
        return s;
    }

    // A function module: x is its column and y its row.
    function set(s, x, y, on) {
        s.dark[y][x] = on;
        s.fixed[y][x] = true;
    }

    function alignment(ver) {
        if (ver === 1) return [];
        const k = Math.floor(ver / 7) + 2;
        const step = Math.floor((ver * 8 + k * 3 + 5) / (k * 4 - 4)) * 2;
        const at = [6];
        for (let i = 1; i < k; i++) at.push(4 * ver + 10 - (k - 1 - i) * step);
        return at;
    }

    function place(s, data) {
        const n = s.size;
        let i = 0;
        for (let right = n - 1; right >= 1; right -= 2) {
            if (right === 6) right = 5;
            for (let v = 0; v < n; v++) {
                for (let j = 0; j < 2; j++) {
                    const x = right - j;
                    const y = (right + 1 & 2) === 0 ? n - 1 - v : v;   // upward, or down
                    if (!s.fixed[y][x] && i < data.length * 8) {
                        s.dark[y][x] = (data[i >>> 3] >>> 7 - i % 8 & 1) === 1;
                        i++;
                    }
                }
            }
        }
    }

    function mask(s, m) {
        s.dark.forEach((row, y) => row.forEach((on, x) => {
            if (!s.fixed[y][x] && masks[m](x, y)) row[x] = !on;
        }));
        format(s, m);
    }

    function format(s, m) {
        let rem = m;   // level M's two bits are zeros
        for (let i = 0; i < 10; i++) rem = rem << 1 ^ (rem >>> 9) * 0x537;
        const bits = (m << 10 | rem) ^ 0x5412;
        const n = s.size;
        for (let i = 0; i < 15; i++) {
            const on = (bits >>> i & 1) === 1;
            if (i < 6) set(s, 8, i, on);
            else if (i < 8) set(s, 8, i + 1, on);
            else if (i === 8) set(s, 7, 8, on);
            else set(s, 14 - i, 8, on);
            if (i < 8) set(s, n - 1 - i, 8, on);
            else set(s, 8, n - 15 + i, on);
        }
        set(s, 8, n - 8, true);
    }

    function penalty(s) {
        const n = s.size;
        let p = 0;
        for (const down of [false, true]) {
            for (let a = 0; a < n; a++) {
                let on = false;
                let run = 0;
                const h = [0, 0, 0, 0, 0, 0, 0];
                for (let b = 0; b < n; b++) {
                    const d = down ? s.dark[b][a] : s.dark[a][b];
                    if (d === on) {
                        run++;
                        if (run === 5) p += 3;
                        else if (run > 5) p++;
                        continue;
                    }
                    push(s, h, run);
                    if (!on) p += 40 * finders(h);
                    on = d;
                    run = 1;
                }
                if (on) {
                    push(s, h, run);
                    run = 0;
                }
                push(s, h, run + n);   // the quiet zone after the line
                p += 40 * finders(h);
            }
        }
        let dark = 0;
        for (let y = 0; y < n; y++) {
            for (let x = 0; x < n; x++) {
                const d = s.dark[y][x];
                if (d) dark++;
                if (x + 1 < n && y + 1 < n && d === s.dark[y][x + 1] && d === s.dark[y + 1][x] && d === s.dark[y + 1][x + 1]) p += 3;
            }
        }
        const total = n * n;
        return p + (Math.floor((Math.abs(dark * 20 - total * 10) + total - 1) / total) - 1) * 10;
    }

    function push(s, h, run) {
        if (h[0] === 0) run += s.size;
        h.pop();
        h.unshift(run);
    }

    function finders(h) {
        const n = h[1];
        if (n === 0 || h[2] !== n || h[3] !== 3 * n || h[4] !== n || h[5] !== n) return 0;
        return (h[0] >= 4 * n && h[6] >= n ? 1 : 0) + (h[6] >= 4 * n && h[0] >= n ? 1 : 0);
    }

    return { encode, svg };
})();
