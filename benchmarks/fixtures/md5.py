import math

SHIFTS = [7, 12, 17, 22, 5, 9, 14, 20, 4, 11, 16, 23, 6, 10, 15, 21]
MASK = 4294967295


def run():
    sines = [int(abs(math.sin(i + 1)) * 4294967296) for i in range(64)]
    words = []
    x = 1
    for i in range(256):
        x = (x * 1103515245 + 12345) & MASK
        words.append(x)

    h = [0x67452301, 0xEFCDAB89, 0x98BADCFE, 0x10325476]
    for block in range(16):
        a, b, c, d = h
        for i in range(64):
            if i < 16:
                f = b & c | (MASK ^ b) & d
                g = i
            elif i < 32:
                f = d & b | (MASK ^ d) & c
                g = (5 * i + 1) % 16
            elif i < 48:
                f = b ^ c ^ d
                g = (3 * i + 5) % 16
            else:
                f = c ^ (b | (MASK ^ d))
                g = 7 * i % 16
            total = (a + f + words[block * 16 + g] + sines[i]) & MASK
            shift = SHIFTS[i // 16 * 4 + i % 4]
            rotated = (total << shift | total >> (32 - shift)) & MASK
            a, d, c, b = d, c, b, (b + rotated) & MASK
        h = [(h[0] + a) & MASK, (h[1] + b) & MASK, (h[2] + c) & MASK, (h[3] + d) & MASK]
    digest = h[0] ^ h[1] ^ h[2] ^ h[3]
    if digest >= 2147483648:
        digest -= 4294967296
    return digest
