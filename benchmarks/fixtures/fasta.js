function run() {
    const repeated = "GGCCGGGCGCGGTGGCTCACGCCTGTAATCCCAGCACTTTGG";
    const drawn = "acgt";
    const cumulative = [
        0.302954942668, 0.1979883004921, 0.1975473066391, 0.3015094502008,
    ];
    for (let i = 1; i < cumulative.length; i++) {
        cumulative[i] += cumulative[i - 1];
    }

    const out = [];
    for (let i = 0; i < 600; i++) {
        out.push(repeated.charCodeAt(i % repeated.length));
        if (i % 60 === 59) {
            out.push(10);
        }
    }
    let seed = 42;
    for (let i = 0; i < 1200; i++) {
        seed = (seed * 3877 + 29573) % 139968;
        const r = seed / 139968.0;
        let k = 0;
        while (k < cumulative.length - 1 && r >= cumulative[k]) {
            k++;
        }
        out.push(drawn.charCodeAt(k));
        if (i % 60 === 59) {
            out.push(10);
        }
    }

    let a = 1;
    let b = 0;
    for (const c of out) {
        a = (a + c) % 65521;
        b = (b + a) % 65521;
    }
    return b * 7 + a;
}
