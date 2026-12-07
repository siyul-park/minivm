function run()
    local count = 64
    local rounds = 8
    local tasks = {}
    for index = 0, count - 1 do
        tasks[index] = coroutine.create(function()
            local acc = (index * index + 7 * index) % 1009
            for _ = 1, rounds do
                acc = (acc * 3 + index) % 65521
                coroutine.yield()
            end
            return acc
        end)
    end
    local results = {}
    local live = {}
    for index = 0, count - 1 do
        live[#live + 1] = index
    end
    while #live > 0 do
        local nextLive = {}
        for _, index in ipairs(live) do
            local _, value = coroutine.resume(tasks[index])
            if coroutine.status(tasks[index]) == "dead" then
                results[index] = value
            else
                nextLive[#nextLive + 1] = index
            end
        end
        live = nextLive
    end
    local sum = 0
    for index = 0, count - 1 do
        sum = (sum + results[index]) % 65521
    end
    return sum
end
