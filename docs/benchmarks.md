# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.523 µs · 0B · 0a | 8.481 µs · 0B · 0a | 5.219 µs · 0B · 0a | 1.63× | — | 2.244 µs · 1024B · 128a | 37.85 µs · 96288B · 388a | 16.9 µs · 14376B · 256a | 71.71 µs · 78016B · 770a | 14.59 µs · 5712B · 266a | — | 30.97 µs · 2308B · 276a |
| any-add-fused | 5.957 ms · 0B · 0a | 5.926 ms · 0B · 0a | 144.8 µs · 0B · 0a | 41.1× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.49 ms · 1600924B · 200021a |
| any-add-split | 8.487 ms · 0B · 0a | 5.92 ms · 0B · 0a | 145.4 µs · 0B · 0a | 58.4× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.59 ms · 1600962B · 200021a |
| binary-trees | 1.78 ms · 768B · 8a | 1.781 ms · 768B · 8a | 608.3 µs · 768B · 8a | 2.93× | — | 291.3 µs · 201936B · 8414a | 3.886 ms · 1468185B · 62877a | 10.46 ms · 6995681B · 92703a | 8.883 ms · 5198708B · 69052a | 27.34 ms · 19457575B · 280714a | — | 30.19 ms · 15128181B · 446106a |
| branch-tree | 977.1 ns · 0B · 0a | 19.38 ns · 0B · 0a | 101.7 ns · 0B · 0a | 9.61× | 625.7 ns · 16B · 1a | 160.5 ns · 0B · 0a | 45.33 µs · 95385B · 660a | 15.22 µs · 2464B · 9a | 26.57 µs · 1992B · 196a | 24.66 µs · 2168B · 203a | — | 20.63 µs · 1640B · 219a |
| checked-sum | 5.426 ms · 0B · 0a | 5.035 ms · 0B · 0a | 238.7 µs · 0B · 0a | 22.7× | — | 87.99 µs · 0B · 0a | 16.07 ms · 4090054B · 499991a | — | 31.68 ms · 4780619B · 597520a | 18.46 ms · 3982810B · 497781a | — | 16.18 ms · 1600973B · 200022a |
| closure-counter | 5.35 µs · 64B · 2a | 5.347 µs · 64B · 2a | 934.6 ns · 64B · 2a | 5.72× | — | 40.13 ns · 0B · 0a | 40.04 µs · 92272B · 261a | 12.98 µs · 151B · 3a | 19.17 µs · 1264B · 13a | 80.82 µs · 58312B · 659a | — | 91.37 µs · 35629B · 922a |
| coroutine-gen | 55.02 µs · 240B · 3a | 55.03 µs · 240B · 3a | 9.724 µs · 240B · 3a | 5.66× | — | 42.04 µs · 208B · 7a | — | 329.4 µs · 149936B · 649a | 599.9 µs · 330650B · 6719a | 201.6 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.5 µs · 672B · 6a | 152.2 µs · 688B · 6a | 51.73 µs · 672B · 6a | 2.89× | — | 87.98 µs · 400B · 13a | — | 747.7 µs · 299928B · 1300a | 2.984 ms · 1822978B · 27767a | 1.177 ms · 772901B · 14463a | — | — |
| fannkuch | 672.9 µs · 34608B · 1442a | 639.9 µs · 34608B · 1442a | 186.8 µs · 34608B · 1442a | 3.6× | — | 35.68 µs · 17280B · 720a | 2.075 ms · 456578B · 25621a | 1.552 ms · 443136B · 1460a | 19.52 ms · 14005352B · 164946a | 3.372 ms · 1367677B · 16944a | — | 4.764 ms · 2501422B · 88439a |
| fnv1a64 | 119.2 µs · 16400B · 2049a | 119.2 µs · 16400B · 2049a | 1.126 µs · 16400B · 2049a | 106× | — | 903 ns · 0B · 0a | 161.8 µs · 120808B · 3838a | — | 1.531 ms · 608263B · 18475a | 393.4 µs · 162921B · 7429a | — | 153.3 µs · 17282B · 2074a |
| host-call | 80.62 µs · 0B · 0a | 80.68 µs · 0B · 0a | 80.84 µs · 0B · 0a | 0.997× | — | 3.313 µs · 0B · 0a | 180.2 µs · 139264B · 3073a | 131.6 µs · 22536B · 1079a | 810 µs · 158048B · 14585a | 105.8 µs · 14920B · 1799a | — | 568.3 µs · 340637B · 9231a |
| i64-wide-fib | 27.53 ms · 2913456B · 364178a | 20.88 ms · 1942304B · 242785a | 679.5 µs · 16B · 1a | 40.5× | — | 239.2 µs · 0B · 0a | 23.08 µs · 90520B · 52a | — | 160.1 ms · 64193464B · 1942306a | 348.8 ms · 253472736B · 4248840a | — | 131.8 ms · 98686624B · 2138708a |
| indirect-recursive-fib | 1.014 ms · 0B · 0a | 1.009 ms · 0B · 0a | 60.48 µs · 0B · 0a | 16.8× | 100.1 µs · 8B · 1a | 34.82 µs · 0B · 0a | 2.123 ms · 319346B · 28655a | 1.939 ms · 704B · 2a | 2.553 ms · 4680B · 39a | 11.71 ms · 10158183B · 109494a | — | 24.37 ms · 13061307B · 394061a |
| iterative-fib | 945.1 ns · 0B · 0a | 937.5 ns · 0B · 0a | 90.72 ns · 0B · 0a | 10.4× | 84.34 ns · 8B · 1a | 11.92 ns · 0B · 0a | 23.48 µs · 90592B · 61a | 1.162 µs · 160B · 0a | 4.238 µs · 368B · 20a | 6.147 µs · 2448B · 88a | — | 6.139 µs · 944B · 81a |
| mandelbrot | 236.3 µs · 0B · 0a | 196.6 µs · 0B · 0a | 11.23 µs · 0B · 0a | 21× | — | 6.328 µs · 0B · 0a | 963.5 µs · 292345B · 25008a | 480.9 µs · 169407B · 661a | 8.231 ms · 5558652B · 104191a | 1.507 ms · 324978B · 23643a | — | 1.528 ms · 365399B · 22513a |
| map-churn | 2.498 ms · 786608B · 49a | 2.503 ms · 786608B · 49a | 653.3 µs · 786608B · 49a | 3.82× | — | 685.9 µs · 19024B · 5a | — | 11.73 ms · 7213795B · 6563a | 15.76 ms · 2369298B · 176707a | — | — | 53.09 ms · 24395136B · 725811a |
| map-items | 2.49 ms · 163232B · 4228a | 2.487 ms · 163232B · 4228a | 849.6 µs · 169984B · 4580a | 2.93× | — | 349.9 µs · 57584B · 929a | 6.55 ms · 4080463B · 69972a | — | 101 ms · 82246952B · 954372a | 7.402 ms · 3412834B · 134877a | — | 7.347 ms · 1747196B · 139270a |
| map-iter | 1.871 ms · 58320B · 101a | 1.867 ms · 58320B · 101a | 277.9 µs · 58320B · 101a | 6.73× | — | 536.5 µs · 19024B · 5a | — | 12.6 ms · 6177886B · 26325a | 23.21 ms · 13957139B · 201529a | — | — | 5.977 ms · 972937B · 93724a |
| map-ops | 64.51 µs · 12976B · 4a | 64.56 µs · 12976B · 4a | 11.83 µs · 12976B · 4a | 5.45× | — | 11.08 µs · 4904B · 3a | — | 282.6 µs · 114327B · 198a | 388.3 µs · 66728B · 4078a | — | — | 1.121 ms · 501519B · 15813a |
| map-string | 6.679 ms · 174184B · 9244a | 6.687 ms · 174184B · 9244a | 1.988 ms · 560776B · 11731a | 3.36× | — | 1.116 ms · 52632B · 2112a | 8.401 ms · 1463602B · 126292a | 9.58 ms · 967166B · 9917a | 16.54 ms · 590606B · 59508a | 8.932 ms · 1037307B · 80210a | — | 9.382 ms · 1281218B · 94104a |
| mat-mul | 327.9 µs · 6216B · 6a | 328.3 µs · 6216B · 6a | 8.673 µs · 6216B · 6a | 37.8× | — | 5.722 µs · 6144B · 3a | 1.379 ms · 431714B · 34871a | 669.5 µs · 143168B · 478a | 1.212 ms · 61304B · 537a | 1.468 ms · 90712B · 9350a | — | 923.7 µs · 36615B · 6036a |
| n-body | 514.2 µs · 504B · 14a | 427.6 µs · 504B · 14a | 18.46 µs · 504B · 14a | 27.9× | — | 7.344 µs · 0B · 0a | 1.552 ms · 386898B · 35892a | 1.221 ms · 258914B · 2002a | 3.394 ms · 658435B · 81545a | 2.451 ms · 382714B · 34975a | — | 1.738 ms · 445467B · 20669a |
| n-queens | 289.1 µs · 120B · 6a | 333.3 µs · 120B · 6a | 31.17 µs · 120B · 6a | 9.27× | — | 6.023 µs · 0B · 0a | 967.2 µs · 234865B · 17784a | 569.8 µs · 14423B · 63a | 1.097 ms · 7424B · 35a | 1.447 ms · 410346B · 5147a | — | 2.02 ms · 766008B · 33371a |
| naive-checksum | 194.3 µs · 0B · 0a | 111.4 µs · 0B · 0a | 8.695 µs · 0B · 0a | 22.3× | — | 2.759 µs · 0B · 0a | 623.4 µs · 235753B · 18206a | 478.5 µs · 174768B · 682a | 892.1 µs · 155640B · 19402a | 813.6 µs · 163817B · 20409a | — | 312.1 µs · 8977B · 2071a |
| permutation-flips | 106.7 µs · 7680B · 128a | 106.8 µs · 7680B · 128a | 15.45 µs · 7680B · 128a | 6.9× | — | 1.865 ns · 0B · 0a | 572.7 µs · 292858B · 9856a | 236.9 µs · 78808B · 451a | 532 µs · 122504B · 765a | 503.1 µs · 111976B · 2368a | — | 1.007 µs · 528B · 13a |
| recursive-fib-20 | 609.4 µs · 0B · 0a | 635.9 µs · 0B · 0a | 47.12 µs · 0B · 0a | 12.9× | 42.74 µs · 8B · 1a | 21.56 µs · 0B · 0a | 1.956 ms · 319345B · 28655a | 2.163 ms · 704B · 2a | 2.974 ms · 4680B · 39a | 11.79 ms · 9807910B · 109494a | — | 10.87 ms · 8302675B · 192847a |
| recursive-fib-35 | 829.1 ms · 0B · 0a | 840 ms · 0B · 0a | 63.87 ms · 0B · 0a | 13× | 58.24 ms · 8B · 1a | 29.11 ms · 0B · 0a | 2.592 s · 312797360B · 39088167a | 2.938 s · 971008B · 3793a | 4.041 s · 375360B · 46373a | 15.91 s · 13378022448B · 149350000a | — | — |
| sieve | 15.67 µs · 1048B · 2a | 15.71 µs · 1048B · 2a | 934.2 ns · 1048B · 2a | 16.8× | 1.018 µs · 8B · 1a | 351.1 ns · 0B · 0a | 141 µs · 122504B · 1611a | 51.25 µs · 18416B · 44a | 83.56 µs · 1872B · 25a | 76.94 µs · 5704B · 30a | — | 81.66 µs · 4368B · 795a |
| sort-stress | 393.8 µs · 5136B · 512a | 377.7 µs · 5136B · 512a | 12.64 µs · 5136B · 512a | 31.2× | — | 5.816 µs · 1024B · 2a | 1.308 ms · 270945B · 19965a | 852.7 µs · 36568B · 365a | 1.794 ms · 49104B · 3621a | 1.792 ms · 23448B · 2034a | — | 925.3 µs · 17476B · 1708a |
| spectral-norm | 448.1 µs · 648B · 6a | 354.5 µs · 648B · 6a | 8.427 µs · 648B · 6a | 53.2× | — | 7.046 µs · 576B · 3a | 2.112 ms · 571371B · 54822a | 1.082 ms · 234784B · 925a | 2.476 ms · 275337B · 33729a | 4.724 ms · 2457136B · 52718a | — | 4.159 ms · 2448017B · 74233a |
| string-build | 617.7 µs · 85408B · 4107a | 612.4 µs · 85408B · 4107a | 526.4 µs · 85408B · 4107a | 1.17× | — | 366.2 µs · 855889B · 5001a | 2.44 ms · 2211275B · 36101a | 2.343 ms · 1078112B · 13859a | 3.213 ms · 1147383B · 26883a | 2.516 ms · 1326244B · 24469a | — | 3.131 ms · 2372784B · 41432a |
| string-compare | 1.033 ms · 21136B · 1284a | 1.036 ms · 21136B · 1284a | 206 µs · 21136B · 1284a | 5.01× | — | 62.77 µs · 9632B · 1585a | 1.678 ms · 296282B · 20528a | 1.133 ms · 59712B · 3431a | 2.331 ms · 50744B · 3848a | 1.791 ms · 209521B · 5520a | — | 2.357 ms · 503623B · 31846a |
| struct-tree-walk | 266.9 µs · 768B · 8a | 267.4 µs · 768B · 8a | 110 µs · 768B · 8a | 2.43× | — | 1.877 ns · 0B · 0a | 642.1 µs · 458378B · 5114a | 1.368 ms · 818514B · 11253a | 1.083 ms · 558960B · 6149a | 3.497 ms · 2570663B · 34797a | — | 1.198 µs · 600B · 17a |
| tail-ping-pong | 22.02 µs · 0B · 0a | 21.96 µs · 0B · 0a | 457.7 ns · 0B · 0a | 48.1× | — | 891.8 ns · 0B · 0a | 109.3 µs · 106112B · 2001a | 35.4 µs · 21856B · 85a | 109.1 µs · 13984B · 1726a | 119 µs · 14280B · 1731a | — | 557.8 µs · 348836B · 9016a |
| tail-sum | 21.96 µs · 0B · 0a | 22.02 µs · 0B · 0a | 668.2 ns · 0B · 0a | 32.9× | — | 300.9 ns · 0B · 0a | 107.2 µs · 106112B · 2001a | 35.3 µs · 21856B · 85a | 108.2 µs · 13984B · 1726a | 117.8 µs · 14280B · 1731a | — | 84.43 µs · 4608B · 1017a |
| typed-array-sum | 5.952 µs · 0B · 0a | 5.987 µs · 0B · 0a | 267.8 ns · 0B · 0a | 22.2× | 261 ns · 8B · 1a | 1.894 ns · 0B · 0a | 45.54 µs · 94208B · 513a | 8.272 µs · 4000B · 15a | 26.99 µs · 2080B · 238a | 17.11 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106 µs · 18424B · 2046a | 107 µs · 18424B · 2046a | 1.309 µs · 18424B · 2046a | 81× | — | 360.8 ns · 0B · 0a | 104.4 µs · 107608B · 2188a | — | 1.012 ms · 447258B · 12736a | 424.6 µs · 199937B · 7772a | — | 101.6 µs · 13545B · 1317a |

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
