def run():
    repeated = "GGCCGGGCGCGGTGGCTCACGCCTGTAATCCCAGCACTTTGG"
    drawn = "acgt"
    cumulative = [0.3029549426680, 0.1979883004921, 0.1975473066391, 0.3015094502008]
    for i in range(1, len(cumulative)):
        cumulative[i] += cumulative[i - 1]

    out = []
    for i in range(600):
        out.append(ord(repeated[i % len(repeated)]))
        if i % 60 == 59:
            out.append(10)
    seed = 42
    for i in range(1200):
        seed = (seed * 3877 + 29573) % 139968
        r = seed / 139968.0
        k = 0
        while k < len(cumulative) - 1 and r >= cumulative[k]:
            k += 1
        out.append(ord(drawn[k]))
        if i % 60 == 59:
            out.append(10)

    a = 1
    b = 0
    for c in out:
        a = (a + c) % 65521
        b = (b + a) % 65521
    return b * 7 + a
