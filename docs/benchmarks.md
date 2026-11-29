# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.182 µs · 0B · 0a | 8.161 µs · 0B · 0a | 5.387 µs · 0B · 0a | 1.52× | — | 2.211 µs · 1024B · 128a | 36.62 µs · 96288B · 388a | 16.92 µs · 14376B · 256a | 70.01 µs · 78016B · 770a | 14.46 µs · 5712B · 266a | — | 31.23 µs · 2308B · 276a |
| binary-trees | 1.697 ms · 768B · 8a | 1.691 ms · 768B · 8a | 617.4 µs · 768B · 8a | 2.75× | — | 299.3 µs · 201936B · 8414a | 3.908 ms · 1468183B · 62877a | 10.47 ms · 6995679B · 92703a | 8.884 ms · 5198701B · 69052a | 27.51 ms · 19457592B · 280714a | — | 30.14 ms · 15128185B · 446106a |
| branch-tree | 1.003 µs · 0B · 0a | 17.69 ns · 0B · 0a | 88.87 ns · 0B · 0a | 11.3× | 623.6 ns · 16B · 1a | 160.4 ns · 0B · 0a | 47.6 µs · 95384B · 660a | 15.35 µs · 2464B · 9a | 27 µs · 1992B · 196a | 24.79 µs · 2168B · 203a | — | 20.71 µs · 1640B · 219a |
| checked-sum | 5.097 ms · 0B · 0a | 4.71 ms · 0B · 0a | 239 µs · 0B · 0a | 21.3× | — | 87.94 µs · 0B · 0a | 15.81 ms · 4090054B · 499991a | — | 31.66 ms · 4780622B · 597520a | 18.45 ms · 3982814B · 497781a | — | 16.38 ms · 1600980B · 200022a |
| closure-counter | 5.228 µs · 64B · 2a | 5.202 µs · 64B · 2a | 916.1 ns · 64B · 2a | 5.71× | — | 40.49 ns · 0B · 0a | 42 µs · 92272B · 261a | 12.82 µs · 151B · 3a | 19.18 µs · 1264B · 13a | 79.95 µs · 58312B · 659a | — | 95.11 µs · 35629B · 922a |
| coroutine-gen | 58.08 µs · 128B · 2a | 58.37 µs · 128B · 2a | 58.19 µs · 128B · 2a | 0.998× | — | 42.17 µs · 208B · 7a | — | 323 µs · 149936B · 649a | 600.3 µs · 330650B · 6719a | 202.7 µs · 91800B · 3646a | — | — |
| fannkuch | 656.1 µs · 34608B · 1442a | 631.6 µs · 34608B · 1442a | 215.1 µs · 34608B · 1442a | 3.05× | — | 36.26 µs · 17280B · 720a | 2.055 ms · 456578B · 25621a | 1.532 ms · 443136B · 1460a | 19.35 ms · 14005348B · 164946a | 3.364 ms · 1367677B · 16944a | — | 4.687 ms · 2501438B · 88439a |
| fnv1a64 | 111.3 µs · 16400B · 2049a | 111.6 µs · 16400B · 2049a | 1.134 µs · 16400B · 2049a | 98.1× | — | 902.4 ns · 0B · 0a | 162.3 µs · 120808B · 3838a | — | 1.458 ms · 608260B · 18475a | 393.3 µs · 162921B · 7429a | — | 153 µs · 17282B · 2074a |
| host-call | 456.1 µs · 41752B · 3080a | 472.3 µs · 41752B · 3080a | 475.8 µs · 41752B · 3080a | 0.959× | — | 3.32 µs · 0B · 0a | 180.3 µs · 139264B · 3073a | 135.5 µs · 22536B · 1079a | 791.8 µs · 158048B · 14585a | 106.7 µs · 14920B · 1799a | — | 568.6 µs · 340639B · 9231a |
| i64-wide-fib | 26.86 ms · 2913456B · 364178a | 19.8 ms · 1942304B · 242785a | 680 µs · 16B · 1a | 39.5× | — | 238.6 µs · 0B · 0a | 23.72 µs · 90520B · 52a | — | 161.4 ms · 64193248B · 1942305a | 340.5 ms · 253472752B · 4248840a | — | 134.7 ms · 98686576B · 2138708a |
| indirect-recursive-fib | 972.7 µs · 0B · 0a | 972.6 µs · 0B · 0a | 60.47 µs · 0B · 0a | 16.1× | 99.58 µs · 8B · 1a | 34.84 µs · 0B · 0a | 2.098 ms · 319346B · 28655a | 1.938 ms · 704B · 2a | 2.558 ms · 4680B · 39a | 11.48 ms · 10158187B · 109494a | — | 25.99 ms · 13061342B · 394061a |
| iterative-fib | 885.6 ns · 0B · 0a | 881.1 ns · 0B · 0a | 82.26 ns · 0B · 0a | 10.8× | 84.01 ns · 8B · 1a | 12.42 ns · 0B · 0a | 24.24 µs · 90592B · 61a | 1.155 µs · 159B · 0a | 4.231 µs · 368B · 20a | 6.089 µs · 2448B · 88a | — | 6.148 µs · 944B · 81a |
| mandelbrot | 228.6 µs · 0B · 0a | 190.6 µs · 0B · 0a | 11.26 µs · 0B · 0a | 20.3× | — | 6.326 µs · 0B · 0a | 956.5 µs · 292346B · 25008a | 481 µs · 169407B · 661a | 8.074 ms · 5558649B · 104191a | 1.486 ms · 324978B · 23643a | — | 1.519 ms · 365396B · 22513a |
| map-churn | 2.431 ms · 786608B · 49a | 2.432 ms · 786608B · 49a | 651.7 µs · 786608B · 49a | 3.73× | — | 684.4 µs · 19024B · 5a | — | 11.63 ms · 7213829B · 6564a | 15.39 ms · 2369301B · 176707a | — | — | 52.2 ms · 24395128B · 725811a |
| map-iter | 3.045 ms · 249040B · 24645a | 3.022 ms · 249040B · 24645a | 2.967 ms · 249040B · 24645a | 1.03× | — | 535.3 µs · 19024B · 5a | — | 12.49 ms · 6177863B · 26325a | 22.89 ms · 13957128B · 201529a | — | — | 5.938 ms · 972926B · 93724a |
| map-ops | 61.06 µs · 12976B · 4a | 60.94 µs · 12976B · 4a | 11.49 µs · 12976B · 4a | 5.31× | — | 10.88 µs · 4904B · 3a | — | 279.6 µs · 114328B · 198a | 382 µs · 66728B · 4078a | — | — | 1.117 ms · 501519B · 15813a |
| map-string | 6.501 ms · 174184B · 9244a | 6.507 ms · 174184B · 9244a | 2.09 ms · 527920B · 11491a | 3.11× | — | 1.11 ms · 52632B · 2112a | 8.208 ms · 1463606B · 126292a | 9.61 ms · 967136B · 9917a | 16.04 ms · 590607B · 59508a | 8.828 ms · 1037315B · 80210a | — | 9.353 ms · 1281249B · 94104a |
| mat-mul | 310 µs · 6216B · 6a | 308.6 µs · 6216B · 6a | 8.55 µs · 6216B · 6a | 36.3× | — | 5.461 µs · 6144B · 3a | 1.372 ms · 431715B · 34871a | 665.6 µs · 143169B · 478a | 1.201 ms · 61304B · 537a | 1.455 ms · 90712B · 9350a | — | 930.4 µs · 36614B · 6036a |
| n-body | 495.2 µs · 504B · 14a | 414.4 µs · 504B · 14a | 18.82 µs · 504B · 14a | 26.3× | — | 7.36 µs · 0B · 0a | 1.534 ms · 386898B · 35892a | 1.203 ms · 258913B · 2002a | 3.36 ms · 658435B · 81545a | 2.47 ms · 382714B · 34975a | — | 1.748 ms · 445460B · 20669a |
| n-queens | 274.5 µs · 120B · 6a | 274.6 µs · 120B · 6a | 31.77 µs · 120B · 6a | 8.64× | — | 6.047 µs · 0B · 0a | 963 µs · 234865B · 17784a | 566.2 µs · 14423B · 63a | 1.098 ms · 7424B · 35a | 1.446 ms · 410346B · 5147a | — | 2.03 ms · 765999B · 33371a |
| naive-checksum | 189 µs · 0B · 0a | 107.8 µs · 0B · 0a | 8.738 µs · 0B · 0a | 21.6× | — | 2.758 µs · 0B · 0a | 636 µs · 235753B · 18206a | 478.2 µs · 174768B · 682a | 909 µs · 155640B · 19402a | 834.1 µs · 163817B · 20409a | — | 313 µs · 8977B · 2071a |
| permutation-flips | 103.9 µs · 7680B · 128a | 103.5 µs · 7680B · 128a | 17.35 µs · 7680B · 128a | 5.99× | — | 1.876 ns · 0B · 0a | 561.3 µs · 292857B · 9856a | 232.8 µs · 78808B · 451a | 524.9 µs · 122504B · 765a | 489.9 µs · 111976B · 2368a | — | 1.073 µs · 528B · 13a |
| recursive-fib-20 | 575.3 µs · 0B · 0a | 582.8 µs · 0B · 0a | 47.25 µs · 0B · 0a | 12.2× | 42.75 µs · 8B · 1a | 21.39 µs · 0B · 0a | 1.933 ms · 319345B · 28655a | 2.149 ms · 704B · 2a | 2.987 ms · 4680B · 39a | 11.68 ms · 9807911B · 109494a | — | 10.88 ms · 8302679B · 192847a |
| recursive-fib-35 | 797.2 ms · 0B · 0a | 793.6 ms · 0B · 0a | 63.91 ms · 0B · 0a | 12.5× | 58.18 ms · 8B · 1a | 29.22 ms · 0B · 0a | 2.626 s · 312797312B · 39088167a | 2.941 s · 971008B · 3793a | 4.061 s · 375360B · 46373a | 16.08 s · 13378019648B · 149349980a | — | — |
| sieve | 15.07 µs · 1048B · 2a | 15.07 µs · 1048B · 2a | 915.2 ns · 1048B · 2a | 16.5× | 1.04 µs · 8B · 1a | 371.8 ns · 0B · 0a | 139.5 µs · 122504B · 1611a | 50.83 µs · 18416B · 44a | 83.86 µs · 1872B · 25a | 76.8 µs · 5704B · 30a | — | 82.1 µs · 4368B · 795a |
| sort-stress | 390.9 µs · 5136B · 512a | 372.1 µs · 5136B · 512a | 12.71 µs · 5136B · 512a | 30.8× | — | 5.363 µs · 1024B · 2a | 1.299 ms · 270945B · 19965a | 843.6 µs · 36568B · 365a | 1.791 ms · 49104B · 3621a | 1.784 ms · 23448B · 2034a | — | 923.7 µs · 17473B · 1708a |
| spectral-norm | 423.3 µs · 648B · 6a | 346.7 µs · 648B · 6a | 8.35 µs · 648B · 6a | 50.7× | — | 7.048 µs · 576B · 3a | 2.108 ms · 571372B · 54822a | 1.074 ms · 234784B · 925a | 2.495 ms · 275337B · 33729a | 4.697 ms · 2457136B · 52718a | — | 4.297 ms · 2448020B · 74233a |
| string-build | 621.9 µs · 85408B · 4107a | 610.3 µs · 85408B · 4107a | 557.6 µs · 85408B · 4107a | 1.12× | — | 352.5 µs · 855890B · 5001a | 2.37 ms · 2211274B · 36101a | 2.277 ms · 1078111B · 13859a | 3.155 ms · 1147382B · 26883a | 2.467 ms · 1326247B · 24469a | — | 3.127 ms · 2372792B · 41432a |
| string-compare | 1 ms · 21136B · 1284a | 1.001 ms · 21136B · 1284a | 222.6 µs · 21136B · 1284a | 4.49× | — | 65.22 µs · 9632B · 1585a | 1.683 ms · 296282B · 20528a | 1.131 ms · 59712B · 3431a | 2.321 ms · 50744B · 3848a | 1.816 ms · 209521B · 5520a | — | 2.417 ms · 503615B · 31846a |
| struct-tree-walk | 263.1 µs · 768B · 8a | 257.4 µs · 768B · 8a | 110.6 µs · 768B · 8a | 2.38× | — | 1.877 ns · 0B · 0a | 634.5 µs · 458379B · 5114a | 1.349 ms · 818512B · 11253a | 1.073 ms · 558961B · 6149a | 3.429 ms · 2570664B · 34797a | — | 1.25 µs · 600B · 17a |
| tail-ping-pong | 21.77 µs · 0B · 0a | 21.7 µs · 0B · 0a | 476.5 ns · 0B · 0a | 45.7× | — | 890.8 ns · 0B · 0a | 105.8 µs · 106112B · 2001a | 35.5 µs · 21856B · 85a | 111.8 µs · 13984B · 1726a | 121.6 µs · 14280B · 1731a | — | 563.6 µs · 348832B · 9016a |
| tail-sum | 21.76 µs · 0B · 0a | 21.68 µs · 0B · 0a | 669.3 ns · 0B · 0a | 32.5× | — | 302.7 ns · 0B · 0a | 108.2 µs · 106112B · 2001a | 35.72 µs · 21856B · 85a | 109.2 µs · 13984B · 1726a | 118.2 µs · 14280B · 1731a | — | 84.94 µs · 4608B · 1017a |
| typed-array-sum | 5.656 µs · 0B · 0a | 5.683 µs · 0B · 0a | 260.5 ns · 0B · 0a | 21.7× | 261 ns · 8B · 1a | 1.891 ns · 0B · 0a | 43.67 µs · 94208B · 513a | 8.316 µs · 4000B · 15a | 26.87 µs · 2080B · 238a | 17.29 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.7 µs · 18424B · 2046a | 106.1 µs · 18424B · 2046a | 1.272 µs · 18424B · 2046a | 82.3× | — | 356.1 ns · 0B · 0a | 103.7 µs · 107608B · 2188a | — | 981.8 µs · 447254B · 12735a | 431 µs · 199937B · 7772a | — | 102.6 µs · 13545B · 1317a |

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
