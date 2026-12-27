DOCUMENT = r'{"head": {"requestCounter": 4, "status": "ok"}, "operations": [["destroy", "w54"], ["set", "w2", {"activeControl": "w99", "bounds": [10, -20, 300, 4.5e+2]}], ["set", "w21", {"customVariant": "variant_navigation", "enabled": true, "visible": false, "data": null}], ["create", "w61", "rwt.widgets.Shell", {"parent": "w2", "text": "a\tb\u0041", "weights": [1, 2, 3, 5, 8, 13, 21, 34, 55, 89]}]]}'


class _Reader:
    def __init__(self, text):
        self.text = text
        self.at = 0


def space(r):
    while r.text[r.at] in (32, 10, 9, 13):
        r.at += 1


def comma(r):
    space(r)
    if r.text[r.at] == 44:
        r.at += 1


def digits(r):
    v = 0
    while 48 <= r.text[r.at] <= 57:
        v = v * 10 + r.text[r.at] - 48
        r.at += 1
    return v


def number(r):
    sign = 1
    if r.text[r.at] == 45:
        sign = -1
        r.at += 1
    v = digits(r)
    if r.text[r.at] == 46:
        r.at += 1
        digits(r)
    if r.text[r.at] in (101, 69):
        r.at += 1
        if r.text[r.at] in (43, 45):
            r.at += 1
        digits(r)
    return sign * v


def string(r):
    h = 7
    i = r.at + 1
    while r.text[i] != 34:
        c = r.text[i]
        if c == 92:
            i += 1
            c = r.text[i]
            if c == 110:
                c = 10
            elif c == 116:
                c = 9
            elif c == 114:
                c = 13
            elif c == 117:
                i += 4
                c = r.text[i]
        h = (h * 31 + c) & 1048575
        i += 1
    r.at = i + 1
    return h


def object(r):
    n = 0
    r.at += 1
    space(r)
    while r.text[r.at] != 125:
        space(r)
        key = string(r)
        space(r)
        r.at += 1
        n = ((n + key) ^ value(r)) & 1048575
        comma(r)
    r.at += 1
    return n


def array(r):
    n = 1
    r.at += 1
    space(r)
    while r.text[r.at] != 93:
        n = (n * 3 + value(r)) & 1048575
        comma(r)
    r.at += 1
    return n


def value(r):
    space(r)
    c = r.text[r.at]
    if c == 123:
        return object(r)
    if c == 91:
        return array(r)
    if c == 34:
        return string(r)
    if c == 116:
        r.at += 4
        return 1
    if c == 102:
        r.at += 5
        return 2
    if c == 110:
        r.at += 4
        return 3
    return number(r)


def run():
    text = [ord(c) for c in DOCUMENT]
    total = 0
    for i in range(4):
        total = (total * 5 + value(_Reader(text))) & 1048575
    return total
