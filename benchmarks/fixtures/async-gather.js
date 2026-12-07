function run() {
    const count = 64;
    const rounds = 8;

    function* task(index) {
        let acc = (index * index + 7 * index) % 1009;
        for (let round = 0; round < rounds; round++) {
            acc = (acc * 3 + index) % 65521;
            yield undefined;
        }
        return acc;
    }

    const tasks = [];
    for (let index = 0; index < count; index++) tasks.push(task(index));
    const results = new Array(count).fill(0);
    let live = tasks.map((_, index) => index);
    while (live.length > 0) {
        const next = [];
        for (const index of live) {
            const step = tasks[index].next();
            if (step.done) {
                results[index] = step.value;
            } else {
                next.push(index);
            }
        }
        live = next;
    }

    let sum = 0;
    for (let index = 0; index < count; index++)
        sum = (sum + results[index]) % 65521;
    return sum;
}
