const DOCUMENT = String.raw`{"head": {"requestCounter": 4, "status": "ok"}, "operations": [["destroy", "w54"], ["set", "w2", {"activeControl": "w99", "bounds": [10, -20, 300, 4.5e+2]}], ["set", "w21", {"customVariant": "variant_navigation", "enabled": true, "visible": false, "data": null}], ["create", "w61", "rwt.widgets.Shell", {"parent": "w2", "text": "a\tb\u0041", "weights": [1, 2, 3, 5, 8, 13, 21, 34, 55, 89]}]]}`;

function space(r) {
    while (
        r.text[r.at] === 32 ||
        r.text[r.at] === 10 ||
        r.text[r.at] === 9 ||
        r.text[r.at] === 13
    ) {
        r.at++;
    }
}

function comma(r) {
    space(r);
    if (r.text[r.at] === 44) {
        r.at++;
    }
}

function digits(r) {
    let v = 0;
    while (r.text[r.at] >= 48 && r.text[r.at] <= 57) {
        v = v * 10 + r.text[r.at] - 48;
        r.at++;
    }
    return v;
}

function number(r) {
    let sign = 1;
    if (r.text[r.at] === 45) {
        sign = -1;
        r.at++;
    }
    const v = digits(r);
    if (r.text[r.at] === 46) {
        r.at++;
        digits(r);
    }
    if (r.text[r.at] === 101 || r.text[r.at] === 69) {
        r.at++;
        if (r.text[r.at] === 43 || r.text[r.at] === 45) {
            r.at++;
        }
        digits(r);
    }
    return sign * v;
}

function string(r) {
    let h = 7;
    let i = r.at + 1;
    while (r.text[i] !== 34) {
        let c = r.text[i];
        if (c === 92) {
            i++;
            c = r.text[i];
            if (c === 110) {
                c = 10;
            } else if (c === 116) {
                c = 9;
            } else if (c === 114) {
                c = 13;
            } else if (c === 117) {
                i += 4;
                c = r.text[i];
            }
        }
        h = (h * 31 + c) & 1048575;
        i++;
    }
    r.at = i + 1;
    return h;
}

function object(r) {
    let n = 0;
    r.at++;
    space(r);
    while (r.text[r.at] !== 125) {
        space(r);
        const key = string(r);
        space(r);
        r.at++;
        n = ((n + key) ^ value(r)) & 1048575;
        comma(r);
    }
    r.at++;
    return n;
}

function array(r) {
    let n = 1;
    r.at++;
    space(r);
    while (r.text[r.at] !== 93) {
        n = (n * 3 + value(r)) & 1048575;
        comma(r);
    }
    r.at++;
    return n;
}

function value(r) {
    space(r);
    switch (r.text[r.at]) {
        case 123:
            return object(r);
        case 91:
            return array(r);
        case 34:
            return string(r);
        case 116:
            r.at += 4;
            return 1;
        case 102:
            r.at += 5;
            return 2;
        case 110:
            r.at += 4;
            return 3;
        default:
            return number(r);
    }
}

function run() {
    const text = Array.from(DOCUMENT, (c) => c.charCodeAt(0));
    let sum = 0;
    for (let i = 0; i < 4; i++) {
        sum = (sum * 5 + value({ text, at: 0 })) & 1048575;
    }
    return sum;
}
