def run():
    count = 64
    rounds = 8

    def task(index):
        acc = (index * index + 7 * index) % 1009
        for _ in range(rounds):
            acc = (acc * 3 + index) % 65521
            yield None
        yield acc

    tasks = [task(index) for index in range(count)]
    results = [0] * count
    live = list(range(count))
    while live:
        remaining = []
        for index in live:
            value = next(tasks[index])
            if value is None:
                remaining.append(index)
            else:
                results[index] = value
        live = remaining

    total = 0
    for index in range(count):
        total = (total + results[index]) % 65521
    return total
