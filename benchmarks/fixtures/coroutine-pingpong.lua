function run()
    local function wait(value)
        coroutine.yield(value)
    end
    local function task()
        for index = 0, 512 - 1 do
            wait((index * index + 7 * index) % 1009)
        end
    end
    local first = coroutine.create(task)
    local second = coroutine.create(task)
    local sum = 0
    while true do
        local _, value = coroutine.resume(first)
        if coroutine.status(first) == "dead" then break end
        sum = (sum + value) % 65521
        _, value = coroutine.resume(second)
        if coroutine.status(second) == "dead" then break end
        sum = (sum + value) % 65521
    end
    return sum
end
