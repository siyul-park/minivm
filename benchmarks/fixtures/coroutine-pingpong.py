def run():
    def wait(value):
        yield value

    def task():
        for index in range(512):
            yield from wait((index * index + 7 * index) % 1009)

    first = task()
    second = task()
    total = 0
    while True:
        value = next(first, None)
        if value is None:
            break
        total = (total + value) % 65521
        value = next(second, None)
        if value is None:
            break
        total = (total + value) % 65521

    return total
