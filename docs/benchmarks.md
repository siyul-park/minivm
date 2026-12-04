# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.324 µs · 0B · 0a | 6.283 µs · 0B · 0a | 3.913 µs · 0B · 0a | 1.62× | — | 1.853 µs · 1024B · 128a | 26.52 µs · 96288B · 388a | 13.76 µs · 14376B · 256a | 55.3 µs · 78016B · 770a | 10.5 µs · 5712B · 266a | — | 23.19 µs · 2308B · 276a |
| any-add-fused | 4.443 ms · 0B · 0a | 4.449 ms · 0B · 0a | 118 µs · 0B · 0a | 37.7× | — | 31.39 µs · 0B · 0a | — | — | — | — | — | 9.768 ms · 1600858B · 200020a |
| any-add-split | 6.163 ms · 0B · 0a | 4.461 ms · 0B · 0a | 116.4 µs · 0B · 0a | 53× | — | 31.38 µs · 0B · 0a | — | — | — | — | — | 9.887 ms · 1600902B · 200020a |
| binary-trees | 1.197 ms · 768B · 8a | 1.195 ms · 768B · 8a | 443.9 µs · 768B · 8a | 2.7× | — | 227.7 µs · 201936B · 8414a | 2.989 ms · 1468186B · 62877a | 8.468 ms · 6995675B · 92703a | 6.878 ms · 5198696B · 69052a | 21.58 ms · 19457594B · 280714a | — | 22.12 ms · 15128171B · 446106a |
| branch-tree | 812.6 ns · 0B · 0a | 10.78 ns · 0B · 0a | 78.89 ns · 0B · 0a | 10.3× | 642.4 ns · 16B · 1a | 109.7 ns · 0B · 0a | 33.81 µs · 95384B · 660a | 11.32 µs · 2464B · 9a | 19.41 µs · 1992B · 196a | 17.3 µs · 2168B · 203a | — | 14.48 µs · 1640B · 219a |
| checked-sum | 3.946 ms · 0B · 0a | 3.679 ms · 0B · 0a | 255.3 µs · 0B · 0a | 15.5× | — | 70.37 µs · 0B · 0a | 12.66 ms · 4090057B · 499991a | — | 24.21 ms · 4780617B · 597520a | 12.83 ms · 3982816B · 497781a | — | 11.11 ms · 1600944B · 200021a |
| closure-counter | 4.417 µs · 64B · 2a | 4.407 µs · 64B · 2a | 797.4 ns · 64B · 2a | 5.54× | — | 42.98 ns · 0B · 0a | 30.44 µs · 92272B · 261a | 11.05 µs · 151B · 3a | 14.75 µs · 1264B · 13a | 57 µs · 58312B · 659a | — | 68.57 µs · 35628B · 922a |
| coroutine-gen | 43.17 µs · 128B · 2a | 43.36 µs · 128B · 2a | 43.19 µs · 128B · 2a | 1× | — | 43.58 µs · 208B · 7a | — | 241.7 µs · 149936B · 649a | 428 µs · 330649B · 6719a | 143.1 µs · 91800B · 3646a | — | — |
| fannkuch | 520.1 µs · 34608B · 1442a | 485.9 µs · 34608B · 1442a | 128.8 µs · 34608B · 1442a | 4.04× | — | 25.43 µs · 17280B · 720a | 1.567 ms · 456579B · 25621a | 1.195 ms · 443137B · 1460a | 14.51 ms · 14005355B · 164946a | 2.464 ms · 1367678B · 16944a | — | 3.387 ms · 2501452B · 88439a |
| fnv1a64 | 85.12 µs · 16400B · 2049a | 85.58 µs · 16400B · 2049a | 1.133 µs · 16400B · 2049a | 75.1× | — | 953.8 ns · 0B · 0a | 124 µs · 120808B · 3838a | — | 1.074 ms · 608258B · 18475a | 267.4 µs · 162921B · 7429a | — | 104.8 µs · 17282B · 2074a |
| host-call | 60.44 µs · 0B · 0a | 60.51 µs · 0B · 0a | 60.5 µs · 0B · 0a | 0.999× | — | 3.516 µs · 0B · 0a | 125.5 µs · 139264B · 3073a | 94.56 µs · 22536B · 1079a | 545.9 µs · 158048B · 14585a | 78.19 µs · 14920B · 1799a | — | 421.3 µs · 340633B · 9231a |
| i64-wide-fib | 18 ms · 2913440B · 364178a | 13.89 ms · 1942288B · 242785a | 466.6 µs · 16B · 1a | 38.6× | — | 243.3 µs · 0B · 0a | 18.37 µs · 90520B · 52a | — | 111.8 ms · 64193306B · 1942305a | 255.2 ms · 253472728B · 4248839a | — | 94.94 ms · 98686584B · 2138708a |
| indirect-recursive-fib | 748.9 µs · 0B · 0a | 737.6 µs · 0B · 0a | 43.76 µs · 0B · 0a | 17.1× | 80.44 µs · 8B · 1a | 29.45 µs · 0B · 0a | 1.466 ms · 319345B · 28655a | 1.645 ms · 704B · 2a | 1.8 ms · 4680B · 39a | 8.694 ms · 10158196B · 109494a | — | 17.98 ms · 13061259B · 394061a |
| iterative-fib | 702.7 ns · 0B · 0a | 701.7 ns · 0B · 0a | 67.5 ns · 0B · 0a | 10.4× | 77.92 ns · 8B · 1a | 12.22 ns · 0B · 0a | 20.26 µs · 90592B · 61a | 880.8 ns · 160B · 0a | 3.439 µs · 368B · 20a | 4.418 µs · 2448B · 88a | — | 4.293 µs · 944B · 81a |
| mandelbrot | 181.5 µs · 0B · 0a | 150.6 µs · 0B · 0a | 10.53 µs · 0B · 0a | 17.2× | — | 6.341 µs · 0B · 0a | 741.9 µs · 292346B · 25008a | 367 µs · 169408B · 661a | 5.959 ms · 5558657B · 104191a | 1.095 ms · 324978B · 23643a | — | 982.3 µs · 365391B · 22513a |
| map-churn | 1.926 ms · 786608B · 49a | 1.926 ms · 786608B · 49a | 543.9 µs · 786608B · 49a | 3.54× | — | 535.5 µs · 19024B · 5a | — | 8.91 ms · 7213808B · 6563a | 11.77 ms · 2369298B · 176707a | — | — | 38.31 ms · 24395142B · 725811a |
| map-iter | 2.225 ms · 249040B · 24645a | 2.223 ms · 249040B · 24645a | 2.201 ms · 249040B · 24645a | 1.01× | — | 389.7 µs · 19024B · 5a | — | 9.482 ms · 6177859B · 26325a | 16.33 ms · 13957120B · 201529a | — | — | 4.555 ms · 972932B · 93724a |
| map-ops | 50.25 µs · 12976B · 4a | 50.28 µs · 12976B · 4a | 10.23 µs · 12976B · 4a | 4.91× | — | 8.471 µs · 4904B · 3a | — | 212.9 µs · 114328B · 198a | 282.1 µs · 66728B · 4078a | — | — | 810.2 µs · 501518B · 15813a |
| map-string | 4.945 ms · 174184B · 9244a | 4.996 ms · 174184B · 9244a | 1.432 ms · 530752B · 12758a | 3.45× | — | 842.6 µs · 52632B · 2112a | 6.449 ms · 1463605B · 126292a | 7.476 ms · 967121B · 9917a | 12.03 ms · 590596B · 59508a | 6.4 ms · 1037333B · 80210a | — | 6.642 ms · 1281207B · 94103a |
| mat-mul | 243.1 µs · 6216B · 6a | 243.5 µs · 6216B · 6a | 7.19 µs · 6216B · 6a | 33.8× | — | 4.18 µs · 6144B · 3a | 1.057 ms · 431714B · 34871a | 498.5 µs · 143168B · 478a | 900.2 µs · 61304B · 537a | 1.052 ms · 90712B · 9350a | — | 617.9 µs · 36614B · 6036a |
| n-body | 387.4 µs · 504B · 14a | 323.7 µs · 504B · 14a | 14.41 µs · 504B · 14a | 26.9× | — | 5.806 µs · 0B · 0a | 1.146 ms · 386898B · 35892a | 881 µs · 258913B · 2002a | 2.297 ms · 658436B · 81545a | 1.757 ms · 382714B · 34975a | — | 1.201 ms · 445459B · 20669a |
| n-queens | 221.9 µs · 120B · 6a | 252 µs · 120B · 6a | 22.6 µs · 120B · 6a | 9.82× | — | 4.293 µs · 0B · 0a | 736.4 µs · 234864B · 17784a | 433.9 µs · 14423B · 63a | 819.7 µs · 7424B · 35a | 1.063 ms · 410346B · 5147a | — | 1.42 ms · 765999B · 33371a |
| naive-checksum | 152.9 µs · 0B · 0a | 90.03 µs · 0B · 0a | 10.15 µs · 0B · 0a | 15.1× | — | 2.575 µs · 0B · 0a | 472.6 µs · 235753B · 18206a | 391.9 µs · 174768B · 682a | 660.7 µs · 155640B · 19402a | 579.9 µs · 163816B · 20409a | — | 230.5 µs · 8976B · 2071a |
| permutation-flips | 84.88 µs · 7680B · 128a | 83.96 µs · 7680B · 128a | 13.36 µs · 7680B · 128a | 6.35× | — | 2.069 ns · 0B · 0a | 424.1 µs · 292857B · 9856a | 178 µs · 78808B · 451a | 383 µs · 122504B · 765a | 372.1 µs · 111976B · 2368a | — | 755.5 ns · 528B · 13a |
| recursive-fib-20 | 423.1 µs · 0B · 0a | 436.9 µs · 0B · 0a | 32.18 µs · 0B · 0a | 13.1× | 43.17 µs · 8B · 1a | 22.4 µs · 0B · 0a | 1.43 ms · 319345B · 28655a | 1.63 ms · 703B · 2a | 2.034 ms · 4680B · 39a | 8.7 ms · 9807925B · 109494a | — | 8.461 ms · 8302691B · 192848a |
| recursive-fib-35 | 579.6 ms · 0B · 0a | 592.5 ms · 0B · 0a | 49.42 ms · 0B · 0a | 11.7× | 58.84 ms · 8B · 1a | 30.61 ms · 0B · 0a | 1.914 s · 312797424B · 39088171a | 2.185 s · 971008B · 3793a | 2.709 s · 375360B · 46373a | 11.69 s · 13378021712B · 149349970a | — | — |
| sieve | 12.2 µs · 1048B · 2a | 12.13 µs · 1048B · 2a | 692.8 ns · 1048B · 2a | 17.6× | 712.9 ns · 8B · 1a | 288.2 ns · 0B · 0a | 104.2 µs · 122504B · 1611a | 40.1 µs · 18416B · 44a | 63.53 µs · 1872B · 25a | 56.33 µs · 5704B · 30a | — | 55.62 µs · 4368B · 795a |
| sort-stress | 310 µs · 5136B · 512a | 291 µs · 5136B · 512a | 9.389 µs · 5136B · 512a | 33× | — | 4.172 µs · 1024B · 2a | 998.1 µs · 270945B · 19965a | 657.4 µs · 36567B · 365a | 1.253 ms · 49104B · 3621a | 1.327 ms · 23448B · 2034a | — | 668.6 µs · 17475B · 1708a |
| spectral-norm | 331.7 µs · 648B · 6a | 273.5 µs · 648B · 6a | 8.864 µs · 648B · 6a | 37.4× | — | 3.91 µs · 576B · 3a | 1.512 ms · 571371B · 54822a | 842.4 µs · 234784B · 925a | 1.84 ms · 275337B · 33729a | 3.441 ms · 2457136B · 52718a | — | 2.942 ms · 2448008B · 74233a |
| string-build | 464.7 µs · 85408B · 4107a | 454.9 µs · 85408B · 4107a | 393.3 µs · 85408B · 4107a | 1.18× | — | 290.9 µs · 855891B · 5001a | 1.744 ms · 2211273B · 36101a | 1.692 ms · 1078110B · 13859a | 2.318 ms · 1147382B · 26883a | 1.745 ms · 1326242B · 24469a | — | 2.132 ms · 2372763B · 41432a |
| string-compare | 781.5 µs · 21136B · 1284a | 781.9 µs · 21136B · 1284a | 146.2 µs · 21136B · 1284a | 5.34× | — | 53.58 µs · 9632B · 1585a | 1.285 ms · 296281B · 20528a | 870.2 µs · 59712B · 3431a | 1.7 ms · 50744B · 3848a | 1.327 ms · 209521B · 5520a | — | 1.572 ms · 503605B · 31846a |
| struct-tree-walk | 178.2 µs · 768B · 8a | 176.5 µs · 768B · 8a | 81.57 µs · 768B · 8a | 2.18× | — | 2.074 ns · 0B · 0a | 528.4 µs · 458379B · 5114a | 1.08 ms · 818512B · 11253a | 851.7 µs · 558960B · 6149a | 2.595 ms · 2570664B · 34797a | — | 855.3 ns · 600B · 17a |
| tail-ping-pong | 16.23 µs · 0B · 0a | 16.26 µs · 0B · 0a | 426.5 ns · 0B · 0a | 38× | — | 788.6 ns · 0B · 0a | 81.42 µs · 106112B · 2001a | 36.85 µs · 21856B · 85a | 82.52 µs · 13984B · 1726a | 90.39 µs · 14280B · 1731a | — | 388.2 µs · 348833B · 9016a |
| tail-sum | 16.27 µs · 0B · 0a | 16.15 µs · 0B · 0a | 595.6 ns · 0B · 0a | 27.3× | — | 324.2 ns · 0B · 0a | 82.37 µs · 106112B · 2001a | 27.26 µs · 21856B · 85a | 86.17 µs · 13984B · 1726a | 90.21 µs · 14280B · 1731a | — | 58.44 µs · 4608B · 1017a |
| typed-array-sum | 4.44 µs · 0B · 0a | 4.468 µs · 0B · 0a | 225.2 ns · 0B · 0a | 19.7× | 187.9 ns · 8B · 1a | 2.071 ns · 0B · 0a | 33.76 µs · 94208B · 513a | 6.241 µs · 4000B · 15a | 19.78 µs · 2080B · 238a | 12.96 µs · 2496B · 246a | — | — |
| xorshift-i64 | 75.19 µs · 18424B · 2046a | 75.32 µs · 18424B · 2046a | 1.12 µs · 18424B · 2046a | 67.1× | — | 355.6 ns · 0B · 0a | 78.37 µs · 107608B · 2188a | — | 715.9 µs · 447255B · 12735a | 296.3 µs · 199937B · 7772a | — | 67.52 µs · 13545B · 1317a |

<!-- benchmark-table:end -->

## Method

The timed loop excludes fixture loading, compilation, module construction, function lookup, and correctness checks where the runtime permits it. `quick`, `standard`, and `deep` use 100 ms, 300 ms, and 1 s target times; `—` denotes an unavailable or intentionally inapplicable runtime.

CI publishes this table from a shared `ubuntu-24.04-arm` runner: `standard` on each code push to `main`, `deep` weekly. Read it as ratios between runtimes in one run. Differences between two runs include runner noise, and numbers from another machine are not comparable. Use `make benchmark-diff` to judge a change.

## Ownership

- `benchmarks/registry` owns benchmark metadata and runtime source attachment.
- `benchmarks/fixtures` owns benchmark source and native implementations.
- `benchmarks/cmd/benchreport` owns this generated table.

## Related

- `../benchmarks/README.md` — fixture, registry, runtime, and measurement contract
- `writing.md` — Markdown document rules
- `testing.md` — test structure and validation
