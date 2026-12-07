function run() {
    function* wait(value) {
        yield value;
    }

    function* task() {
        for (let index = 0; index < 512; index++) {
            yield* wait((index * index + 7 * index) % 1009);
        }
    }

    const first = task();
    const second = task();
    let sum = 0;
    for (;;) {
        let step = first.next();
        if (step.done) break;
        sum = (sum + step.value) % 65521;
        step = second.next();
        if (step.done) break;
        sum = (sum + step.value) % 65521;
    }

    return sum;
}
