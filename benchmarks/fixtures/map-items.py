def run():
    entries = {}
    for index in range(1024):
        entries[str(index)] = index

    total = 0
    for _ in range(32):
        for key, value in entries.items():
            total += value
    return total
