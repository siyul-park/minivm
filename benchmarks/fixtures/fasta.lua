function run()
    local repeated = "GGCCGGGCGCGGTGGCTCACGCCTGTAATCCCAGCACTTTGG"
    local drawn = "acgt"
    local cumulative = {0.3029549426680, 0.1979883004921, 0.1975473066391, 0.3015094502008}
    for i = 2, #cumulative do
        cumulative[i] = cumulative[i] + cumulative[i - 1]
    end

    local out = {}
    for i = 0, 599 do
        out[#out + 1] = string.byte(repeated, i % #repeated + 1)
        if i % 60 == 59 then
            out[#out + 1] = 10
        end
    end
    local seed = 42
    for i = 0, 1199 do
        seed = (seed * 3877 + 29573) % 139968
        local r = seed / 139968.0
        local k = 1
        while k < #cumulative and r >= cumulative[k] do
            k = k + 1
        end
        out[#out + 1] = string.byte(drawn, k)
        if i % 60 == 59 then
            out[#out + 1] = 10
        end
    end

    local a, b = 1, 0
    for i = 1, #out do
        a = (a + out[i]) % 65521
        b = (b + a) % 65521
    end
    return b * 7 + a
end
