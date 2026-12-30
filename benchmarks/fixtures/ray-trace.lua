local function vec(x, y, z)
    return {x=x, y=y, z=z}
end
local function add(a, b)
    return vec(a.x + b.x, a.y + b.y, a.z + b.z)
end
local function sub(a, b)
    return vec(a.x - b.x, a.y - b.y, a.z - b.z)
end
local function scale(a, k)
    return vec(a.x * k, a.y * k, a.z * k)
end
local function dot(a, b)
    return a.x * b.x + a.y * b.y + a.z * b.z
end
local function unit(a)
    return scale(a, 1.0 / math.sqrt(dot(a, a)))
end
local function meet(s, o, d)
    local v = sub(o, s.center)
    local b = dot(v, d)
    local q = b * b - (dot(v, v) - s.radius * s.radius)
    if q < 0.0 then return -1.0 end
    return -b - math.sqrt(q)
end
local function nearest(scene, o, d)
    local best = 1000000.0
    local found = nil
    for i = 1, #scene do
        local t = meet(scene[i], o, d)
        if t > 0.001 and t < best then
            best = t
            found = scene[i]
        end
    end
    if not found then
        if d.y >= -0.001 then return nil end
        local t = -(o.y + 1.0) / d.y
        return {at=add(o, scale(d, t)), normal=vec(0.0, 1.0, 0.0), shine=0.0}
    end
    local at = add(o, scale(d, best))
    return {at=at, normal=unit(sub(at, found.center)), shine=found.shine}
end
local function shade(scene, o, d, light, depth)
    local h = nearest(scene, o, d)
    if not h then return 0.2 end
    local c = 0.1
    local k = dot(h.normal, light)
    if k > 0.0 and not nearest(scene, h.at, light) then
        c = c + 0.8 * k
    end
    if depth > 0 and h.shine > 0.0 then
        local r = sub(d, scale(h.normal, 2.0 * dot(d, h.normal)))
        c = c + h.shine * shade(scene, h.at, r, light, depth - 1)
    end
    return c
end
function run()
    local scene = {
        {center=vec(0.0, 0.0, 4.0), radius=1.0, shine=0.5},
        {center=vec(2.0, 0.5, 5.0), radius=1.0, shine=0.3},
        {center=vec(-2.0, 0.2, 5.0), radius=1.2, shine=0.0},
        {center=vec(0.5, 1.5, 6.0), radius=0.7, shine=0.8},
    }
    local light = unit(vec(1.0, 2.0, -1.0))
    local eye = vec(0.0, 0.0, -2.0)
    local sum = 0.0
    for y = 0, 11 do
        for x = 0, 11 do
            local d = unit(vec((x - 5.5) / 6.0, (5.5 - y) / 6.0, 2.0))
            sum = sum + shade(scene, eye, d, light, 2)
        end
    end
    return math.floor(sum * 1000.0)
end
