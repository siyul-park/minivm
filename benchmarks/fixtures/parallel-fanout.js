function run() {
    const jobs = 8;
    const rounds = 32768;
    let sum = 0;
    for (let seed = 0; seed < jobs; seed++) {
        let acc = seed;
        for (let index = 0; index < rounds; index++)
            acc = (acc * 31 + index + seed) % 65521;
        sum = (sum + acc) % 65521;
    }
    return sum;
}
