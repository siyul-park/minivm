# Lower Value Types

Lowers source-language value types (Go structs and `[N]T`, Python tuples) onto minivm references, for front-end authors.

`value-representation.md` owns the two forms of a reference, pointer and value reference, and the rule they compare by. A struct or array is always a heap object: a value reference changes how the object compares, never where it is stored, and no instruction copies it implicitly.

## Forms

Keep an addressable variable as a pointer, and take the value form where the source reads the value:

```text
p == q          p  q  ref.eq
*p == *q        p  ref.to_value  q  ref.to_value  ref.eq
(*p).x          p  i32.const 0  struct.get
q := &x.f       x  i32.const F  struct.get  ref.to_pointer    ; f is a struct or array
```

`&x.n` of a scalar field and `&a[i]` of a scalar element have no reference, since one names a whole object. Move such a variable into a struct of one field, or represent the pointer as the object and an index.

## Copies

Where the source copies a value, build a new object before the value is stored. The VM does not check this: a stored value reference to a shared object follows every later change of it.

| Value | Copy |
|---|---|
| struct | `struct.get` each field, then `struct.new` and `ref.to_value`; copy a nested value field the same way |
| array of scalars or pointers | `array.slice` over the whole array, then `ref.to_value` |
| array of values | a new array, filled with a copy of each element |

Emit no copy for a read, a comparison, or the last use of a value.

`*p = v` writes each field with `struct.set`. Write a nested value field in place, field by field: replacing its object would leave an earlier `&p.f` naming the old one. A nested value field also needs an object where the source has a zero value, since `struct.new_default` makes it null.

## Keys

A struct, tuple, or fixed array is a map key as a value reference:

```text
m[(x, y)] = v   m  x  y  struct.new T  ref.to_value  v  map.set
```

- The program `MUST NOT` change an object while it is a key.
- `map.get`, `map.lookup`, and `map.delete` do not store the key, so a loop `MAY` set the fields of one struct and look up with it instead of making one each time. `map.set` stores it and needs a fresh object.
- A pointer to an equal struct finds nothing, and no check reports a missing `ref.to_value`.

## Fixed Arrays

Lower `[N]T` to the array type of `T`, taken by value. Two of them are equal when their types, lengths, and elements are. The VM does not fix the length: the front end keeps `N` and emits no `array.append` or `array.delete` for one.

## Related

- `value-representation.md` — reference words, equality, and map keys
- `instruction-set.md` — `REF_TO_VALUE`, `REF_TO_POINTER`, `REF_EQ`
- `host-integration.md` — the form a marshaled Go value takes
