const SHIFTS = [7, 12, 17, 22, 5, 9, 14, 20, 4, 11, 16, 23, 6, 10, 15, 21];

function run() {
    const sines = [];
    for (let i = 0; i < 64; i++) {
        sines.push(Math.floor(Math.abs(Math.sin(i + 1)) * 4294967296) | 0);
    }
    const words = [];
    let x = 1;
    for (let i = 0; i < 256; i++) {
        x = (Math.imul(x, 1103515245) + 12345) | 0;
        words.push(x);
    }

    const h = [0x67452301, 0xefcdab89 | 0, 0x98badcfe | 0, 0x10325476];
    for (let block = 0; block < 16; block++) {
        let [a, b, c, d] = h;
        for (let i = 0; i < 64; i++) {
            let f, g;
            if (i < 16) {
                f = (b & c) | (~b & d);
                g = i;
            } else if (i < 32) {
                f = (d & b) | (~d & c);
                g = (5 * i + 1) % 16;
            } else if (i < 48) {
                f = b ^ c ^ d;
                g = (3 * i + 5) % 16;
            } else {
                f = c ^ (b | ~d);
                g = (7 * i) % 16;
            }
            const total = (a + f + words[block * 16 + g] + sines[i]) | 0;
            const shift = SHIFTS[(i >> 4) * 4 + (i % 4)];
            [a, d, c, b] = [
                d,
                c,
                b,
                (b + ((total << shift) | (total >>> (32 - shift)))) | 0,
            ];
        }
        h[0] = (h[0] + a) | 0;
        h[1] = (h[1] + b) | 0;
        h[2] = (h[2] + c) | 0;
        h[3] = (h[3] + d) | 0;
    }
    return h[0] ^ h[1] ^ h[2] ^ h[3];
}
