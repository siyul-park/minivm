function run() {
    let sum = 0;

    for (let i = 0; i < 100000; i++) {
        sum += i * 3 + Math.trunc(i / 7);
    }

    return sum;
}
