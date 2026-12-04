# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.293 µs · 0B · 0a | 6.285 µs · 0B · 0a | 3.87 µs · 0B · 0a | 1.63× | — | 1.877 µs · 1024B · 128a | 26.05 µs · 96288B · 388a | 13.6 µs · 14376B · 256a | 55.36 µs · 78016B · 770a | 10.68 µs · 5712B · 266a | — | 22.75 µs · 2308B · 276a |
| any-add-fused | 4.479 ms · 0B · 0a | 4.478 ms · 0B · 0a | 118.4 µs · 0B · 0a | 37.8× | — | 31.42 µs · 0B · 0a | — | — | — | — | — | 9.997 ms · 1600896B · 200020a |
| any-add-split | 6.191 ms · 0B · 0a | 4.471 ms · 0B · 0a | 116.3 µs · 0B · 0a | 53.2× | — | 33.44 µs · 0B · 0a | — | — | — | — | — | 9.933 ms · 1600923B · 200021a |
| binary-trees | 1.192 ms · 768B · 8a | 1.19 ms · 768B · 8a | 447.9 µs · 768B · 8a | 2.66× | — | 231.6 µs · 201936B · 8414a | 2.966 ms · 1468182B · 62877a | 8.396 ms · 6995671B · 92703a | 7.087 ms · 5198702B · 69052a | 21.37 ms · 19457620B · 280714a | — | 21.13 ms · 15128181B · 446106a |
| branch-tree | 817.8 ns · 0B · 0a | 11.95 ns · 0B · 0a | 71.09 ns · 0B · 0a | 11.5× | 642.4 ns · 16B · 1a | 110 ns · 0B · 0a | 34.1 µs · 95384B · 660a | 11.09 µs · 2463B · 9a | 19.43 µs · 1992B · 196a | 17.25 µs · 2168B · 203a | — | 14.5 µs · 1640B · 219a |
| checked-sum | 3.934 ms · 0B · 0a | 3.68 ms · 0B · 0a | 255.4 µs · 0B · 0a | 15.4× | — | 70.35 µs · 0B · 0a | 12.68 ms · 4090059B · 499991a | — | 23.4 ms · 4780627B · 597520a | 12.92 ms · 3982822B · 497781a | — | 10.91 ms · 1600935B · 200021a |
| closure-counter | 4.466 µs · 64B · 2a | 4.438 µs · 64B · 2a | 667.8 ns · 64B · 2a | 6.69× | — | 42.91 ns · 0B · 0a | 30.54 µs · 92272B · 261a | 11.19 µs · 151B · 3a | 14.96 µs · 1264B · 13a | 58.22 µs · 58312B · 659a | — | 68.09 µs · 35628B · 922a |
| coroutine-gen | 43.1 µs · 128B · 2a | 43.22 µs · 128B · 2a | 43.15 µs · 128B · 2a | 0.999× | — | 42.85 µs · 208B · 7a | — | 235.7 µs · 149936B · 649a | 430.7 µs · 330649B · 6719a | 145.6 µs · 91800B · 3646a | — | — |
| fannkuch | 520 µs · 34608B · 1442a | 488.3 µs · 34608B · 1442a | 147.2 µs · 34608B · 1442a | 3.53× | — | 25.9 µs · 17280B · 720a | 1.576 ms · 456579B · 25621a | 1.213 ms · 443137B · 1460a | 14.56 ms · 14005348B · 164946a | 2.478 ms · 1367677B · 16944a | — | 3.381 ms · 2501446B · 88439a |
| fnv1a64 | 86.44 µs · 16400B · 2049a | 85.68 µs · 16400B · 2049a | 1.119 µs · 16400B · 2049a | 77.2× | — | 953.5 ns · 0B · 0a | 123.6 µs · 120808B · 3838a | — | 1.079 ms · 608254B · 18475a | 277.6 µs · 162921B · 7429a | — | 105.5 µs · 17282B · 2074a |
| host-call | 59.69 µs · 0B · 0a | 59.69 µs · 0B · 0a | 59.63 µs · 0B · 0a | 1× | — | 3.516 µs · 0B · 0a | 127.5 µs · 139264B · 3073a | 98.61 µs · 22536B · 1079a | 560 µs · 158048B · 14585a | 78.06 µs · 14920B · 1799a | — | 406.8 µs · 340638B · 9231a |
| i64-wide-fib | 18.02 ms · 2913440B · 364178a | 13.66 ms · 1942304B · 242785a | 456.9 µs · 16B · 1a | 39.4× | — | 246.1 µs · 0B · 0a | 18.51 µs · 90520B · 52a | — | 112.4 ms · 64193386B · 1942306a | 262.1 ms · 253472896B · 4248840a | — | 95.21 ms · 98686604B · 2138708a |
| indirect-recursive-fib | 738.6 µs · 0B · 0a | 741.3 µs · 0B · 0a | 42.57 µs · 0B · 0a | 17.4× | 80.27 µs · 8B · 1a | 29.22 µs · 0B · 0a | 1.454 ms · 319345B · 28655a | 1.596 ms · 704B · 2a | 1.878 ms · 4680B · 39a | 8.846 ms · 10158197B · 109494a | — | 17.56 ms · 13061346B · 394061a |
| iterative-fib | 703.1 ns · 0B · 0a | 698.6 ns · 0B · 0a | 64.62 ns · 0B · 0a | 10.9× | 76.92 ns · 8B · 1a | 12.3 ns · 0B · 0a | 18.96 µs · 90592B · 61a | 867.6 ns · 160B · 0a | 3.278 µs · 368B · 20a | 4.428 µs · 2448B · 88a | — | 4.25 µs · 944B · 81a |
| mandelbrot | 183.5 µs · 0B · 0a | 153.4 µs · 0B · 0a | 10.5 µs · 0B · 0a | 17.5× | — | 6.346 µs · 0B · 0a | 741.8 µs · 292345B · 25008a | 371.2 µs · 169408B · 661a | 5.918 ms · 5558655B · 104191a | 1.084 ms · 324978B · 23643a | — | 958.7 µs · 365399B · 22513a |
| map-churn | 1.948 ms · 786608B · 49a | 1.943 ms · 786608B · 49a | 565.8 µs · 786608B · 49a | 3.44× | — | 536.2 µs · 19024B · 5a | — | 8.923 ms · 7213821B · 6563a | 11.75 ms · 2369293B · 176707a | — | — | 39.49 ms · 24395194B · 725811a |
| map-iter | 2.204 ms · 249040B · 24645a | 2.213 ms · 249040B · 24645a | 2.187 ms · 249040B · 24645a | 1.01× | — | 391.4 µs · 19024B · 5a | — | 9.156 ms · 6177856B · 26325a | 16.06 ms · 13957104B · 201529a | — | — | 4.366 ms · 972921B · 93724a |
| map-ops | 50.57 µs · 12976B · 4a | 50.64 µs · 12976B · 4a | 10.46 µs · 12976B · 4a | 4.83× | — | 8.581 µs · 4904B · 3a | — | 210.2 µs · 114328B · 198a | 278.1 µs · 66728B · 4078a | — | — | 808.8 µs · 501519B · 15813a |
| map-string | 4.973 ms · 174184B · 9244a | 4.963 ms · 174184B · 9244a | 1.435 ms · 634976B · 11734a | 3.47× | — | 836.6 µs · 52632B · 2112a | 6.499 ms · 1463606B · 126292a | 7.398 ms · 967115B · 9917a | 12.04 ms · 590594B · 59508a | 6.349 ms · 1037323B · 80210a | — | 6.452 ms · 1281197B · 94103a |
| mat-mul | 244.1 µs · 6216B · 6a | 243.7 µs · 6216B · 6a | 7.249 µs · 6216B · 6a | 33.7× | — | 4.279 µs · 6144B · 3a | 1.039 ms · 431715B · 34871a | 497.5 µs · 143168B · 478a | 867 µs · 61304B · 537a | 1.039 ms · 90712B · 9350a | — | 617.6 µs · 36612B · 6036a |
| n-body | 388.7 µs · 504B · 14a | 325.5 µs · 504B · 14a | 13.7 µs · 504B · 14a | 28.4× | — | 5.808 µs · 0B · 0a | 1.103 ms · 386897B · 35892a | 855.4 µs · 258913B · 2002a | 2.354 ms · 658436B · 81545a | 1.733 ms · 382714B · 34975a | — | 1.16 ms · 445457B · 20669a |
| n-queens | 221.8 µs · 120B · 6a | 251.9 µs · 120B · 6a | 22.74 µs · 120B · 6a | 9.75× | — | 4.332 µs · 0B · 0a | 739.4 µs · 234865B · 17784a | 432.4 µs · 14423B · 63a | 858.8 µs · 7424B · 35a | 1.047 ms · 410346B · 5147a | — | 1.364 ms · 766002B · 33371a |
| naive-checksum | 153.3 µs · 0B · 0a | 90.26 µs · 0B · 0a | 10.16 µs · 0B · 0a | 15.1× | — | 2.576 µs · 0B · 0a | 469.4 µs · 235753B · 18206a | 387 µs · 174768B · 682a | 663.5 µs · 155640B · 19402a | 673.5 µs · 163817B · 20409a | — | 229.6 µs · 8976B · 2071a |
| permutation-flips | 83.31 µs · 7680B · 128a | 82.53 µs · 7680B · 128a | 14.12 µs · 7680B · 128a | 5.9× | — | 2.065 ns · 0B · 0a | 425.3 µs · 292857B · 9856a | 177.4 µs · 78808B · 451a | 381.6 µs · 122504B · 765a | 369.9 µs · 111976B · 2368a | — | 749.2 ns · 528B · 13a |
| recursive-fib-20 | 423 µs · 0B · 0a | 435.5 µs · 0B · 0a | 31.21 µs · 0B · 0a | 13.6× | 43.18 µs · 8B · 1a | 22.65 µs · 0B · 0a | 1.403 ms · 319345B · 28655a | 1.593 ms · 704B · 2a | 2.028 ms · 4680B · 39a | 8.72 ms · 9807927B · 109494a | — | 7.602 ms · 8302672B · 192847a |
| recursive-fib-35 | 569.9 ms · 0B · 0a | 585.8 ms · 0B · 0a | 43.05 ms · 0B · 0a | 13.2× | 58.78 ms · 8B · 1a | 31.08 ms · 0B · 0a | 1.885 s · 312797328B · 39088168a | 2.174 s · 971008B · 3793a | 2.67 s · 375360B · 46373a | 11.83 s · 13378025200B · 149350001a | — | — |
| sieve | 12.26 µs · 1048B · 2a | 12.23 µs · 1048B · 2a | 723.4 ns · 1048B · 2a | 16.9× | 706.7 ns · 8B · 1a | 288.3 ns · 0B · 0a | 104.2 µs · 122504B · 1611a | 39.35 µs · 18416B · 44a | 63.93 µs · 1872B · 25a | 56.55 µs · 5704B · 30a | — | 56.28 µs · 4368B · 795a |
| sort-stress | 310.6 µs · 5136B · 512a | 294.3 µs · 5136B · 512a | 9.368 µs · 5136B · 512a | 33.2× | — | 4.778 µs · 1024B · 2a | 993.1 µs · 270945B · 19965a | 659.6 µs · 36567B · 365a | 1.261 ms · 49104B · 3621a | 1.302 ms · 23448B · 2034a | — | 666.2 µs · 17474B · 1708a |
| spectral-norm | 330.9 µs · 648B · 6a | 276.5 µs · 648B · 6a | 8.906 µs · 648B · 6a | 37.2× | — | 3.921 µs · 576B · 3a | 1.506 ms · 571371B · 54822a | 831.1 µs · 234784B · 925a | 1.92 ms · 275337B · 33729a | 3.48 ms · 2457136B · 52718a | — | 2.975 ms · 2448003B · 74233a |
| string-build | 454.4 µs · 85408B · 4107a | 445.1 µs · 85408B · 4107a | 365.7 µs · 85408B · 4107a | 1.24× | — | 304.2 µs · 855891B · 5001a | 1.748 ms · 2211271B · 36101a | 1.709 ms · 1078111B · 13859a | 2.301 ms · 1147382B · 26883a | 1.742 ms · 1326243B · 24469a | — | 2.132 ms · 2372767B · 41432a |
| string-compare | 780.3 µs · 21136B · 1284a | 779.9 µs · 21136B · 1284a | 152.8 µs · 21136B · 1284a | 5.11× | — | 53.21 µs · 9632B · 1585a | 1.277 ms · 296281B · 20528a | 865 µs · 59712B · 3431a | 1.761 ms · 50744B · 3848a | 1.338 ms · 209521B · 5520a | — | 1.596 ms · 503609B · 31846a |
| struct-tree-walk | 175.8 µs · 768B · 8a | 176.1 µs · 768B · 8a | 82.27 µs · 768B · 8a | 2.14× | — | 2.06 ns · 0B · 0a | 529.3 µs · 458378B · 5114a | 1.076 ms · 818512B · 11253a | 856.5 µs · 558961B · 6149a | 2.632 ms · 2570668B · 34797a | — | 862.1 ns · 600B · 17a |
| tail-ping-pong | 16.29 µs · 0B · 0a | 16.44 µs · 0B · 0a | 436.3 ns · 0B · 0a | 37.3× | — | 788.3 ns · 0B · 0a | 83.29 µs · 106112B · 2001a | 26.95 µs · 21855B · 85a | 82.03 µs · 13984B · 1726a | 90.21 µs · 14280B · 1731a | — | 384.5 µs · 348832B · 9016a |
| tail-sum | 16.21 µs · 0B · 0a | 16.46 µs · 0B · 0a | 586.9 ns · 0B · 0a | 27.6× | — | 323.9 ns · 0B · 0a | 82.19 µs · 106112B · 2001a | 26.76 µs · 21856B · 85a | 82.24 µs · 13984B · 1726a | 90.2 µs · 14280B · 1731a | — | 58.04 µs · 4608B · 1017a |
| typed-array-sum | 4.398 µs · 0B · 0a | 4.441 µs · 0B · 0a | 220.7 ns · 0B · 0a | 19.9× | 185.1 ns · 8B · 1a | 2.063 ns · 0B · 0a | 34.27 µs · 94208B · 513a | 6.132 µs · 4000B · 15a | 19.98 µs · 2080B · 238a | 13.06 µs · 2496B · 246a | — | — |
| xorshift-i64 | 75.12 µs · 18424B · 2046a | 74.76 µs · 18424B · 2046a | 1.141 µs · 18424B · 2046a | 65.8× | — | 349.7 ns · 0B · 0a | 79.58 µs · 107608B · 2188a | — | 719 µs · 447255B · 12735a | 300 µs · 199937B · 7772a | — | 67.53 µs · 13545B · 1317a |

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
