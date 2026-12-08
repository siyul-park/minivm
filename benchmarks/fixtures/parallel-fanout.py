def run():
    jobs = 8
    rounds = 32768
    total = 0
    for seed in range(jobs):
        acc = seed
        for index in range(rounds):
            acc = (acc * 31 + index + seed) % 65521
        total = (total + acc) % 65521
    return total
