def run():
    entries = {}
    for x in range(16):
        for y in range(16):
            entries[(x, y)] = x * 16 + y

    total = 0
    for _ in range(4):
        for x in range(32):
            for y in range(16):
                total += entries.get((x, y), 0)
    return total
