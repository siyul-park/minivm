function run() {
    const entries = new Map();
    for (let index = 0; index < 1024; index++) {
        entries.set(String(index), index);
    }

    let sum = 0;
    for (let pass = 0; pass < 32; pass++) {
        for (const [key, value] of entries) {
            sum += value;
        }
    }
    return sum;
}
