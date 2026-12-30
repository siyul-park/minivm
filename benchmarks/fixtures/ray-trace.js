function vec(x, y, z) {
    return { x, y, z };
}

function add(a, b) {
    return vec(a.x + b.x, a.y + b.y, a.z + b.z);
}

function sub(a, b) {
    return vec(a.x - b.x, a.y - b.y, a.z - b.z);
}

function scale(a, k) {
    return vec(a.x * k, a.y * k, a.z * k);
}

function dot(a, b) {
    return a.x * b.x + a.y * b.y + a.z * b.z;
}

function unit(a) {
    return scale(a, 1.0 / Math.sqrt(dot(a, a)));
}

function meet(s, o, d) {
    const v = sub(o, s.center);
    const b = dot(v, d);
    const q = b * b - (dot(v, v) - s.radius * s.radius);
    if (q < 0.0) {
        return -1.0;
    }
    return -b - Math.sqrt(q);
}

function nearest(scene, o, d) {
    let best = 1000000.0;
    let found = null;
    for (const s of scene) {
        const t = meet(s, o, d);
        if (t > 0.001 && t < best) {
            best = t;
            found = s;
        }
    }
    if (found === null) {
        if (d.y >= -0.001) {
            return null;
        }
        const t = -(o.y + 1.0) / d.y;
        return {
            at: add(o, scale(d, t)),
            normal: vec(0.0, 1.0, 0.0),
            shine: 0.0,
        };
    }
    const at = add(o, scale(d, best));
    return { at, normal: unit(sub(at, found.center)), shine: found.shine };
}

function shade(scene, o, d, light, depth) {
    const h = nearest(scene, o, d);
    if (h === null) {
        return 0.2;
    }
    let c = 0.1;
    const k = dot(h.normal, light);
    if (k > 0.0 && nearest(scene, h.at, light) === null) {
        c += 0.8 * k;
    }
    if (depth > 0 && h.shine > 0.0) {
        const r = sub(d, scale(h.normal, 2.0 * dot(d, h.normal)));
        c += h.shine * shade(scene, h.at, r, light, depth - 1);
    }
    return c;
}

function run() {
    const scene = [
        { center: vec(0.0, 0.0, 4.0), radius: 1.0, shine: 0.5 },
        { center: vec(2.0, 0.5, 5.0), radius: 1.0, shine: 0.3 },
        { center: vec(-2.0, 0.2, 5.0), radius: 1.2, shine: 0.0 },
        { center: vec(0.5, 1.5, 6.0), radius: 0.7, shine: 0.8 },
    ];
    const light = unit(vec(1.0, 2.0, -1.0));
    const eye = vec(0.0, 0.0, -2.0);
    let sum = 0.0;
    for (let y = 0; y < 12; y++) {
        for (let x = 0; x < 12; x++) {
            const d = unit(vec((x - 5.5) / 6.0, (5.5 - y) / 6.0, 2.0));
            sum += shade(scene, eye, d, light, 2);
        }
    }
    return Math.trunc(sum * 1000.0);
}
