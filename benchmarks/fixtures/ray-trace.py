import math


class _Vec:
    def __init__(self, x, y, z):
        self.x = x
        self.y = y
        self.z = z


class _Sphere:
    def __init__(self, center, radius, shine):
        self.center = center
        self.radius = radius
        self.shine = shine


class _Hit:
    def __init__(self, at, normal, shine):
        self.at = at
        self.normal = normal
        self.shine = shine


def add(a, b):
    return _Vec(a.x + b.x, a.y + b.y, a.z + b.z)


def sub(a, b):
    return _Vec(a.x - b.x, a.y - b.y, a.z - b.z)


def scale(a, k):
    return _Vec(a.x * k, a.y * k, a.z * k)


def dot(a, b):
    return a.x * b.x + a.y * b.y + a.z * b.z


def unit(a):
    return scale(a, 1.0 / math.sqrt(dot(a, a)))


def meet(s, o, d):
    v = sub(o, s.center)
    b = dot(v, d)
    q = b * b - (dot(v, v) - s.radius * s.radius)
    if q < 0.0:
        return -1.0
    return -b - math.sqrt(q)


def nearest(scene, o, d):
    best = 1000000.0
    found = None
    for s in scene:
        t = meet(s, o, d)
        if t > 0.001 and t < best:
            best = t
            found = s
    if found is None:
        if d.y >= -0.001:
            return None
        t = -(o.y + 1.0) / d.y
        return _Hit(add(o, scale(d, t)), _Vec(0.0, 1.0, 0.0), 0.0)
    at = add(o, scale(d, best))
    return _Hit(at, unit(sub(at, found.center)), found.shine)


def shade(scene, o, d, light, depth):
    h = nearest(scene, o, d)
    if h is None:
        return 0.2
    c = 0.1
    k = dot(h.normal, light)
    if k > 0.0 and nearest(scene, h.at, light) is None:
        c += 0.8 * k
    if depth > 0 and h.shine > 0.0:
        r = sub(d, scale(h.normal, 2.0 * dot(d, h.normal)))
        c += h.shine * shade(scene, h.at, r, light, depth - 1)
    return c


def run():
    scene = [
        _Sphere(_Vec(0.0, 0.0, 4.0), 1.0, 0.5),
        _Sphere(_Vec(2.0, 0.5, 5.0), 1.0, 0.3),
        _Sphere(_Vec(-2.0, 0.2, 5.0), 1.2, 0.0),
        _Sphere(_Vec(0.5, 1.5, 6.0), 0.7, 0.8),
    ]
    light = unit(_Vec(1.0, 2.0, -1.0))
    eye = _Vec(0.0, 0.0, -2.0)
    total = 0.0
    for y in range(12):
        for x in range(12):
            d = unit(_Vec((x - 5.5) / 6.0, (5.5 - y) / 6.0, 2.0))
            total += shade(scene, eye, d, light, 2)
    return int(total * 1000.0)
