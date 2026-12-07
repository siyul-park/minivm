# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.562 µs · 0B · 0a | 8.612 µs · 0B · 0a | 5.263 µs · 0B · 0a | 1.63× | — | 2.24 µs · 1024B · 128a | 40.14 µs · 96288B · 388a | 20.79 µs · 14376B · 256a | 78.89 µs · 78016B · 770a | 14.69 µs · 5712B · 266a | — | 31.34 µs · 2308B · 276a |
| any-add-fused | 5.998 ms · 0B · 0a | 5.977 ms · 0B · 0a | 145.3 µs · 0B · 0a | 41.3× | — | 42.88 µs · 0B · 0a | — | — | — | — | — | 14.88 ms · 1600977B · 200021a |
| any-add-split | 8.51 ms · 0B · 0a | 5.97 ms · 0B · 0a | 147 µs · 0B · 0a | 57.9× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.84 ms · 1600975B · 200021a |
| binary-trees | 1.792 ms · 768B · 8a | 1.788 ms · 768B · 8a | 610.2 µs · 768B · 8a | 2.94× | — | 304.8 µs · 201936B · 8414a | 3.99 ms · 1468183B · 62877a | 10.6 ms · 6995682B · 92703a | 9.127 ms · 5198694B · 69052a | 27.66 ms · 19457602B · 280714a | — | 30.85 ms · 15128184B · 446106a |
| branch-tree | 1.02 µs · 0B · 0a | 19.81 ns · 0B · 0a | 99.84 ns · 0B · 0a | 10.2× | 627.8 ns · 16B · 1a | 160.8 ns · 0B · 0a | 45.61 µs · 95384B · 660a | 15.19 µs · 2463B · 9a | 27.19 µs · 1992B · 196a | 25.06 µs · 2168B · 203a | — | 20.93 µs · 1640B · 219a |
| checked-sum | 5.406 ms · 0B · 0a | 5.043 ms · 0B · 0a | 238.9 µs · 0B · 0a | 22.6× | — | 88.08 µs · 0B · 0a | 15.97 ms · 4090053B · 499991a | — | 33.05 ms · 4780616B · 597520a | 18.69 ms · 3982810B · 497781a | — | 16.62 ms · 1601011B · 200022a |
| closure-counter | 5.343 µs · 64B · 2a | 5.354 µs · 64B · 2a | 955.9 ns · 64B · 2a | 5.59× | — | 40.17 ns · 0B · 0a | 39.79 µs · 92272B · 261a | 13.14 µs · 151B · 3a | 19.45 µs · 1264B · 13a | 80.31 µs · 58312B · 659a | — | 94.44 µs · 35628B · 922a |
| coroutine-gen | 55.97 µs · 240B · 3a | 55.8 µs · 240B · 3a | 9.706 µs · 240B · 3a | 5.77× | — | 41.8 µs · 208B · 7a | — | 330 µs · 149936B · 649a | 622.1 µs · 330650B · 6719a | 206.2 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 151.5 µs · 672B · 6a | 153.2 µs · 688B · 6a | 51.83 µs · 672B · 6a | 2.92× | — | 86.77 µs · 400B · 13a | — | 759.2 µs · 299928B · 1300a | 3.082 ms · 1822977B · 27767a | 1.193 ms · 772900B · 14463a | — | — |
| fannkuch | 684.8 µs · 34608B · 1442a | 658.2 µs · 34608B · 1442a | 191.4 µs · 34608B · 1442a | 3.58× | — | 36.03 µs · 17280B · 720a | 2.103 ms · 456578B · 25621a | 1.553 ms · 443136B · 1460a | 19.86 ms · 14005343B · 164946a | 3.44 ms · 1367680B · 16944a | — | 4.927 ms · 2501443B · 88439a |
| fnv1a64 | 123.1 µs · 16400B · 2049a | 122.3 µs · 16400B · 2049a | 1.141 µs · 16400B · 2049a | 108× | — | 903.8 ns · 0B · 0a | 167 µs · 120808B · 3838a | — | 1.536 ms · 608257B · 18475a | 405.8 µs · 162921B · 7429a | — | 158.9 µs · 17282B · 2074a |
| host-call | 80.43 µs · 0B · 0a | 80.6 µs · 0B · 0a | 80.79 µs · 0B · 0a | 0.995× | — | 3.316 µs · 0B · 0a | 182.2 µs · 139264B · 3073a | 132.9 µs · 22536B · 1079a | 833.7 µs · 158048B · 14585a | 108.7 µs · 14920B · 1799a | — | 610.6 µs · 340635B · 9231a |
| i64-wide-fib | 28.22 ms · 2913456B · 364178a | 21.3 ms · 1942304B · 242785a | 680.8 µs · 16B · 1a | 41.5× | — | 239.2 µs · 0B · 0a | 22.26 µs · 90520B · 52a | — | 165.4 ms · 64193232B · 1942305a | 347.2 ms · 253472800B · 4248839a | — | 134.8 ms · 98686714B · 2138709a |
| indirect-recursive-fib | 1.013 ms · 0B · 0a | 1.012 ms · 0B · 0a | 60.6 µs · 0B · 0a | 16.7× | 99.12 µs · 8B · 1a | 35.07 µs · 0B · 0a | 2.143 ms · 319345B · 28655a | 1.947 ms · 704B · 2a | 2.594 ms · 4680B · 39a | 11.84 ms · 10158190B · 109494a | — | 26.04 ms · 13061326B · 394061a |
| iterative-fib | 948.9 ns · 0B · 0a | 935.1 ns · 0B · 0a | 88.5 ns · 0B · 0a | 10.7× | 86.43 ns · 8B · 1a | 11.92 ns · 0B · 0a | 23.89 µs · 90592B · 61a | 1.15 µs · 160B · 0a | 4.312 µs · 368B · 20a | 6.284 µs · 2448B · 88a | — | 6.293 µs · 944B · 81a |
| mandelbrot | 238.5 µs · 0B · 0a | 197.5 µs · 0B · 0a | 11.28 µs · 0B · 0a | 21.1× | — | 6.332 µs · 0B · 0a | 990.1 µs · 292345B · 25008a | 504.2 µs · 169408B · 661a | 8.346 ms · 5558658B · 104191a | 1.569 ms · 324979B · 23643a | — | 1.584 ms · 365398B · 22513a |
| map-churn | 2.537 ms · 786608B · 49a | 2.523 ms · 786608B · 49a | 659.3 µs · 786608B · 49a | 3.85× | — | 687.3 µs · 19024B · 5a | — | 11.52 ms · 7213855B · 6564a | 16.11 ms · 2369294B · 176707a | — | — | 55.86 ms · 24395154B · 725811a |
| map-items | 2.525 ms · 163232B · 4228a | 2.537 ms · 163232B · 4228a | 851.8 µs · 169984B · 4580a | 2.96× | — | 353.3 µs · 57584B · 929a | 6.662 ms · 4080460B · 69972a | — | 105.7 ms · 82246936B · 954372a | 7.535 ms · 3412818B · 134877a | — | 7.661 ms · 1747220B · 139270a |
| map-iter | 1.893 ms · 58320B · 101a | 1.866 ms · 58320B · 101a | 279.3 µs · 58320B · 101a | 6.78× | — | 537.3 µs · 19024B · 5a | — | 12.89 ms · 6177881B · 26325a | 23.46 ms · 13957130B · 201529a | — | — | 6.101 ms · 972973B · 93725a |
| map-ops | 64.43 µs · 12976B · 4a | 64.35 µs · 12976B · 4a | 12.04 µs · 12976B · 4a | 5.35× | — | 11.11 µs · 4904B · 3a | — | 280.2 µs · 114328B · 198a | 394.5 µs · 66728B · 4078a | — | — | 1.197 ms · 501520B · 15813a |
| map-string | 6.713 ms · 174184B · 9244a | 6.707 ms · 174184B · 9244a | 2.016 ms · 388168B · 9464a | 3.33× | — | 1.119 ms · 52632B · 2112a | 8.457 ms · 1463609B · 126292a | 9.528 ms · 967166B · 9917a | 16.36 ms · 590606B · 59508a | 8.927 ms · 1037318B · 80210a | — | 9.524 ms · 1281250B · 94104a |
| mat-mul | 328.8 µs · 6216B · 6a | 328.8 µs · 6216B · 6a | 8.872 µs · 6216B · 6a | 37.1× | — | 5.629 µs · 6144B · 3a | 1.403 ms · 431714B · 34871a | 666.8 µs · 143168B · 478a | 1.219 ms · 61304B · 537a | 1.473 ms · 90712B · 9350a | — | 932.9 µs · 36612B · 6036a |
| n-body | 516.7 µs · 504B · 14a | 432.6 µs · 504B · 14a | 18.75 µs · 504B · 14a | 27.6× | — | 7.364 µs · 0B · 0a | 1.567 ms · 386898B · 35892a | 1.229 ms · 258914B · 2002a | 3.445 ms · 658436B · 81545a | 2.494 ms · 382716B · 34975a | — | 1.813 ms · 445466B · 20669a |
| n-queens | 289.2 µs · 120B · 6a | 334.3 µs · 120B · 6a | 31.29 µs · 120B · 6a | 9.24× | — | 6.011 µs · 0B · 0a | 994 µs · 234865B · 17784a | 571.7 µs · 14423B · 63a | 1.108 ms · 7424B · 35a | 1.466 ms · 410346B · 5147a | — | 2.065 ms · 766002B · 33371a |
| naive-checksum | 194.9 µs · 0B · 0a | 111.9 µs · 0B · 0a | 8.703 µs · 0B · 0a | 22.4× | — | 2.763 µs · 0B · 0a | 645.4 µs · 235753B · 18206a | 485.6 µs · 174767B · 682a | 913.8 µs · 155640B · 19402a | 812.5 µs · 163816B · 20409a | — | 314.3 µs · 8977B · 2071a |
| permutation-flips | 108.2 µs · 7680B · 128a | 108.2 µs · 7680B · 128a | 15.93 µs · 7680B · 128a | 6.79× | — | 1.867 ns · 0B · 0a | 577.1 µs · 292857B · 9856a | 237.2 µs · 78808B · 451a | 533.1 µs · 122504B · 765a | 505.1 µs · 111976B · 2368a | — | 1.028 µs · 528B · 13a |
| recursive-fib-20 | 617.8 µs · 0B · 0a | 627.1 µs · 0B · 0a | 47.33 µs · 0B · 0a | 13.1× | 42.8 µs · 8B · 1a | 21.58 µs · 0B · 0a | 2.01 ms · 319346B · 28655a | 2.185 ms · 704B · 2a | 2.987 ms · 4680B · 39a | 11.94 ms · 9807916B · 109494a | — | 11.58 ms · 8302704B · 192848a |
| recursive-fib-35 | 830.5 ms · 0B · 0a | 838.9 ms · 0B · 0a | 64.19 ms · 0B · 0a | 12.9× | 58.29 ms · 8B · 1a | 29.19 ms · 0B · 0a | 2.688 s · 312797568B · 39088167a | 2.94 s · 971008B · 3793a | 4.066 s · 375360B · 46373a | 16.2 s · 13378017408B · 149349956a | — | — |
| sieve | 15.71 µs · 1048B · 2a | 15.79 µs · 1048B · 2a | 920.6 ns · 1048B · 2a | 17.1× | 1.03 µs · 8B · 1a | 351.5 ns · 0B · 0a | 141.7 µs · 122504B · 1611a | 50.93 µs · 18416B · 44a | 84.63 µs · 1872B · 25a | 76.86 µs · 5704B · 30a | — | 82.07 µs · 4368B · 795a |
| sort-stress | 393.7 µs · 5136B · 512a | 378.5 µs · 5136B · 512a | 12.71 µs · 5136B · 512a | 31× | — | 5.812 µs · 1024B · 2a | 1.32 ms · 270945B · 19965a | 855.2 µs · 36568B · 365a | 1.805 ms · 49104B · 3621a | 1.769 ms · 23448B · 2034a | — | 924.1 µs · 17474B · 1708a |
| spectral-norm | 450.9 µs · 648B · 6a | 364.5 µs · 648B · 6a | 8.319 µs · 648B · 6a | 54.2× | — | 7.094 µs · 576B · 3a | 2.155 ms · 571370B · 54822a | 1.086 ms · 234784B · 925a | 2.558 ms · 275337B · 33729a | 4.759 ms · 2457139B · 52718a | — | 4.36 ms · 2448008B · 74233a |
| string-build | 638.2 µs · 85408B · 4107a | 620.1 µs · 85408B · 4107a | 533.1 µs · 85408B · 4107a | 1.2× | — | 377.7 µs · 855889B · 5001a | 2.453 ms · 2211272B · 36101a | 2.358 ms · 1078112B · 13859a | 3.225 ms · 1147383B · 26883a | 2.497 ms · 1326245B · 24469a | — | 3.164 ms · 2372776B · 41432a |
| string-compare | 1.037 ms · 21136B · 1284a | 1.035 ms · 21136B · 1284a | 207.2 µs · 21136B · 1284a | 5.01× | — | 64.75 µs · 9632B · 1585a | 1.709 ms · 296281B · 20528a | 1.154 ms · 59712B · 3431a | 2.339 ms · 50744B · 3848a | 1.831 ms · 209521B · 5520a | — | 2.465 ms · 503606B · 31846a |
| struct-tree-walk | 267.5 µs · 768B · 8a | 268.4 µs · 768B · 8a | 111 µs · 768B · 8a | 2.41× | — | 1.882 ns · 0B · 0a | 652.3 µs · 458378B · 5114a | 1.39 ms · 818512B · 11253a | 1.106 ms · 558962B · 6149a | 3.594 ms · 2570667B · 34797a | — | 1.256 µs · 600B · 17a |
| tail-ping-pong | 22.16 µs · 0B · 0a | 22.11 µs · 0B · 0a | 464.9 ns · 0B · 0a | 47.7× | — | 892.7 ns · 0B · 0a | 109.8 µs · 106112B · 2001a | 35.81 µs · 21856B · 85a | 115.4 µs · 13984B · 1726a | 119.7 µs · 14280B · 1731a | — | 574.2 µs · 348833B · 9016a |
| tail-sum | 22.06 µs · 0B · 0a | 22.09 µs · 0B · 0a | 667.6 ns · 0B · 0a | 33× | — | 301.8 ns · 0B · 0a | 109.2 µs · 106112B · 2001a | 35.9 µs · 21856B · 85a | 115.6 µs · 13984B · 1726a | 118.6 µs · 14280B · 1731a | — | 85.28 µs · 4608B · 1017a |
| typed-array-sum | 5.958 µs · 0B · 0a | 5.948 µs · 0B · 0a | 267.7 ns · 0B · 0a | 22.3× | 266.6 ns · 8B · 1a | 1.897 ns · 0B · 0a | 46.1 µs · 94208B · 513a | 8.432 µs · 4000B · 15a | 28.03 µs · 2080B · 238a | 17.49 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.9 µs · 18424B · 2046a | 107.9 µs · 18424B · 2046a | 1.383 µs · 18424B · 2046a | 77.3× | — | 361.8 ns · 0B · 0a | 108.2 µs · 107608B · 2188a | — | 1.036 ms · 447258B · 12736a | 449.8 µs · 199937B · 7772a | — | 103.3 µs · 13546B · 1317a |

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
