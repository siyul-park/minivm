def run():
    total = 0
    for i in range(100000):
        total += i * 3 + i // 7
    return total
