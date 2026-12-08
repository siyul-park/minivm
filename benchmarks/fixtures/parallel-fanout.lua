function run()
    local jobs = 8
    local rounds = 32768
    local sum = 0
    for seed = 0, jobs - 1 do
        local acc = seed
        for index = 0, rounds - 1 do
            acc = (acc * 31 + index + seed) % 65521
        end
        sum = (sum + acc) % 65521
    end
    return sum
end
