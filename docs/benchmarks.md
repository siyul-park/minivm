# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.796 µs · 0B · 0a | 6.799 µs · 0B · 0a | 3.931 µs · 0B · 0a | 1.73× | — | 1.936 µs · 1024B · 128a | 25.87 µs · 96288B · 388a | 13.62 µs · 14376B · 256a | 59.4 µs · 78016B · 770a | 10.6 µs · 5712B · 266a | — | 23.28 µs · 2308B · 276a |
| binary-trees | 1.373 ms · 768B · 8a | 1.356 ms · 768B · 8a | 425.9 µs · 768B · 8a | 3.22× | — | 226.2 µs · 201936B · 8414a | 2.935 ms · 1468183B · 62877a | 8.508 ms · 6995673B · 92703a | 7.011 ms · 5198698B · 69052a | 21.17 ms · 19457597B · 280714a | — | 23.1 ms · 15128177B · 446106a |
| branch-tree | 1.001 µs · 0B · 0a | 12.6 ns · 0B · 0a | 76.89 ns · 0B · 0a | 13× | 641.9 ns · 16B · 1a | 109.6 ns · 0B · 0a | 34.24 µs · 95384B · 660a | 11.85 µs · 2464B · 9a | 20.7 µs · 1992B · 196a | 17.36 µs · 2168B · 203a | — | 14.52 µs · 1640B · 219a |
| closure-counter | 4.63 µs · 64B · 2a | 4.653 µs · 64B · 2a | 683.5 ns · 64B · 2a | 6.77× | — | 42.96 ns · 0B · 0a | 30.58 µs · 92272B · 261a | 11.05 µs · 151B · 3a | 14.76 µs · 1264B · 13a | 57.88 µs · 58312B · 659a | — | 71.77 µs · 35628B · 922a |
| coroutine-gen | 58.5 µs · 128B · 2a | 58.95 µs · 128B · 2a | 58.72 µs · 128B · 2a | 0.996× | — | 43.74 µs · 208B · 7a | — | 238.4 µs · 149936B · 649a | 429.8 µs · 330649B · 6719a | 143.8 µs · 91800B · 3646a | — | — |
| fannkuch | 618.9 µs · 34608B · 1442a | 608.4 µs · 34608B · 1442a | 151.9 µs · 34608B · 1442a | 4.08× | — | 25.38 µs · 17280B · 720a | 1.585 ms · 456578B · 25621a | 1.217 ms · 443136B · 1460a | 15.13 ms · 14005348B · 164946a | 2.465 ms · 1367678B · 16944a | — | 3.526 ms · 2501429B · 88439a |
| fnv1a64 | 90.72 µs · 16400B · 2049a | 90.54 µs · 16400B · 2049a | 1.148 µs · 16400B · 2049a | 79× | — | 954.5 ns · 0B · 0a | 125.4 µs · 120808B · 3838a | — | 1.079 ms · 608255B · 18475a | 272.2 µs · 162921B · 7429a | — | 105.7 µs · 17282B · 2074a |
| host-call | 328.2 µs · 41752B · 3080a | 332.8 µs · 41752B · 3080a | 327 µs · 41752B · 3080a | 1× | — | 3.516 µs · 0B · 0a | 126 µs · 139264B · 3073a | 101.5 µs · 22536B · 1079a | 547.2 µs · 158048B · 14585a | 79.63 µs · 14920B · 1799a | — | 441 µs · 340636B · 9231a |
| i64-wide-fib | 19.54 ms · 2913440B · 364178a | 14.72 ms · 1942288B · 242785a | 457.3 µs · 16B · 1a | 42.7× | — | 249.3 µs · 0B · 0a | 18.89 µs · 90520B · 52a | — | 115.5 ms · 64193312B · 1942305a | 258.9 ms · 253472984B · 4248842a | — | 103.5 ms · 98686592B · 2138708a |
| indirect-recursive-fib | 878.1 µs · 0B · 0a | 878 µs · 0B · 0a | 42.73 µs · 0B · 0a | 20.6× | 80.67 µs · 8B · 1a | 29.13 µs · 0B · 0a | 1.493 ms · 319345B · 28655a | 1.594 ms · 704B · 2a | 1.888 ms · 4680B · 39a | 8.697 ms · 10158203B · 109494a | — | 18.9 ms · 13061358B · 394061a |
| iterative-fib | 869 ns · 0B · 0a | 829 ns · 0B · 0a | 59.97 ns · 0B · 0a | 14.5× | 78.27 ns · 8B · 1a | 12.23 ns · 0B · 0a | 18.86 µs · 90592B · 61a | 887.6 ns · 160B · 0a | 3.469 µs · 368B · 20a | 4.547 µs · 2448B · 88a | — | 4.28 µs · 944B · 81a |
| mandelbrot | 220.4 µs · 0B · 0a | 186.5 µs · 0B · 0a | 10.52 µs · 0B · 0a | 21× | — | 6.338 µs · 0B · 0a | 748.5 µs · 292346B · 25008a | 373.4 µs · 169408B · 661a | 6.017 ms · 5558660B · 104191a | 1.135 ms · 324978B · 23643a | — | 993 µs · 365399B · 22513a |
| map-ops | 55.06 µs · 8816B · 3a | 54.73 µs · 8816B · 3a | 10.02 µs · 8816B · 3a | 5.49× | — | 8.513 µs · 4904B · 3a | — | 210.8 µs · 114328B · 198a | 285.4 µs · 66728B · 4078a | — | — | 854 µs · 501519B · 15813a |
| mat-mul | 281 µs · 6216B · 6a | 280.4 µs · 6216B · 6a | 7.322 µs · 6216B · 6a | 38.4× | — | 4.201 µs · 6144B · 3a | 1.041 ms · 431714B · 34871a | 504.3 µs · 143168B · 478a | 905.1 µs · 61304B · 537a | 1.08 ms · 90712B · 9350a | — | 617.8 µs · 36612B · 6036a |
| n-body | 446.6 µs · 504B · 14a | 416 µs · 504B · 14a | 14.55 µs · 504B · 14a | 30.7× | — | 5.806 µs · 0B · 0a | 1.122 ms · 386898B · 35892a | 860.7 µs · 258913B · 2002a | 2.375 ms · 658436B · 81545a | 1.795 ms · 382714B · 34975a | — | 1.209 ms · 445464B · 20669a |
| n-queens | 338.1 µs · 120B · 6a | 337.2 µs · 120B · 6a | 22.95 µs · 120B · 6a | 14.7× | — | 4.328 µs · 0B · 0a | 744.3 µs · 234865B · 17784a | 433.1 µs · 14423B · 63a | 814.6 µs · 7424B · 35a | 1.082 ms · 410346B · 5147a | — | 1.44 ms · 765997B · 33371a |
| naive-checksum | 193.7 µs · 0B · 0a | 111 µs · 0B · 0a | 10.14 µs · 0B · 0a | 19.1× | — | 2.577 µs · 0B · 0a | 468.5 µs · 235753B · 18206a | 390.5 µs · 174768B · 682a | 675.9 µs · 155640B · 19402a | 587.5 µs · 163817B · 20409a | — | 229.3 µs · 8976B · 2071a |
| permutation-flips | 98.51 µs · 7680B · 128a | 98.83 µs · 7680B · 128a | 14.85 µs · 7680B · 128a | 6.63× | — | 2.076 ns · 0B · 0a | 427.1 µs · 292857B · 9856a | 180.6 µs · 78807B · 451a | 399.3 µs · 122504B · 765a | 374.1 µs · 111976B · 2368a | — | 791.9 ns · 528B · 13a |
| recursive-fib-20 | 523.1 µs · 0B · 0a | 525.6 µs · 0B · 0a | 31.04 µs · 0B · 0a | 16.9× | 42.92 µs · 8B · 1a | 22.27 µs · 0B · 0a | 1.428 ms · 319345B · 28655a | 1.639 ms · 703B · 2a | 2.032 ms · 4680B · 39a | 8.666 ms · 9807912B · 109494a | — | 8.511 ms · 8302677B · 192847a |
| recursive-fib-35 | 710.5 ms · 0B · 0a | 713.5 ms · 0B · 0a | 43.62 ms · 0B · 0a | 16.3× | 58.84 ms · 8B · 1a | 30.42 ms · 0B · 0a | 1.914 s · 312797280B · 39088168a | 2.2 s · 971008B · 3793a | 2.686 s · 375360B · 46373a | 11.47 s · 13378017824B · 149349954a | — | — |
| sieve | 16.57 µs · 1048B · 2a | 16.52 µs · 1048B · 2a | 732.6 ns · 1048B · 2a | 22.6× | 710.3 ns · 8B · 1a | 296.1 ns · 0B · 0a | 100.6 µs · 122504B · 1611a | 39.3 µs · 18416B · 44a | 64.67 µs · 1872B · 25a | 56.45 µs · 5704B · 30a | — | 55.89 µs · 4368B · 795a |
| sort-stress | 384.7 µs · 5136B · 512a | 400.3 µs · 5136B · 512a | 9.431 µs · 5136B · 512a | 40.8× | — | 4.503 µs · 1024B · 2a | 1.003 ms · 270945B · 19965a | 658.4 µs · 36568B · 365a | 1.247 ms · 49104B · 3621a | 1.31 ms · 23448B · 2034a | — | 663.8 µs · 17474B · 1708a |
| spectral-norm | 386.5 µs · 648B · 6a | 338.2 µs · 648B · 6a | 9.205 µs · 648B · 6a | 42× | — | 3.904 µs · 576B · 3a | 1.524 ms · 571371B · 54822a | 853.6 µs · 234784B · 925a | 1.881 ms · 275337B · 33729a | 3.401 ms · 2457134B · 52718a | — | 3.111 ms · 2448032B · 74233a |
| string-build | 547 µs · 85408B · 4107a | 535.6 µs · 85408B · 4107a | 424.3 µs · 85408B · 4107a | 1.29× | — | 299.1 µs · 855892B · 5001a | 1.724 ms · 2211274B · 36101a | 1.692 ms · 1078111B · 13859a | 2.315 ms · 1147384B · 26883a | 1.746 ms · 1326244B · 24469a | — | 2.256 ms · 2372798B · 41432a |
| string-compare | 847.2 µs · 21136B · 1284a | 841.2 µs · 21136B · 1284a | 162.3 µs · 21136B · 1284a | 5.22× | — | 53.45 µs · 9632B · 1585a | 1.292 ms · 296281B · 20528a | 872.9 µs · 59712B · 3431a | 1.774 ms · 50744B · 3848a | 1.345 ms · 209521B · 5520a | — | 1.614 ms · 503609B · 31846a |
| struct-tree-walk | 196.7 µs · 768B · 8a | 197.2 µs · 768B · 8a | 81.03 µs · 768B · 8a | 2.43× | — | 2.071 ns · 0B · 0a | 528.9 µs · 458379B · 5114a | 1.081 ms · 818512B · 11253a | 838 µs · 558960B · 6149a | 2.62 ms · 2570661B · 34797a | — | 893.9 ns · 600B · 17a |
| tail-ping-pong | 23.62 µs · 0B · 0a | 23.7 µs · 0B · 0a | 431.6 ns · 0B · 0a | 54.7× | — | 788.3 ns · 0B · 0a | 80.84 µs · 106112B · 2001a | 26.65 µs · 21856B · 85a | 83.94 µs · 13984B · 1726a | 91.78 µs · 14280B · 1731a | — | 404.4 µs · 348834B · 9016a |
| tail-sum | 23.56 µs · 0B · 0a | 23.49 µs · 0B · 0a | 599.6 ns · 0B · 0a | 39.3× | — | 324.1 ns · 0B · 0a | 81.26 µs · 106112B · 2001a | 26.77 µs · 21856B · 85a | 87.99 µs · 13984B · 1726a | 92.28 µs · 14280B · 1731a | — | 58.17 µs · 4608B · 1017a |
| typed-array-sum | 5.744 µs · 0B · 0a | 5.766 µs · 0B · 0a | 228.3 ns · 0B · 0a | 25.2× | 186.2 ns · 8B · 1a | 2.07 ns · 0B · 0a | 34.32 µs · 94208B · 513a | 6.134 µs · 3999B · 15a | 19.98 µs · 2080B · 238a | 13.46 µs · 2496B · 246a | — | — |
| xorshift-i64 | 81.13 µs · 18424B · 2046a | 80.79 µs · 18424B · 2046a | 1.125 µs · 18424B · 2046a | 72.1× | — | 349.5 ns · 0B · 0a | 77.4 µs · 107608B · 2188a | — | 694.8 µs · 447254B · 12735a | 293.2 µs · 199937B · 7772a | — | 68.49 µs · 13545B · 1317a |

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
