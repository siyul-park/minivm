# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.32 µs · 0B · 0a | 8.339 µs · 0B · 0a | 5.336 µs · 0B · 0a | 1.56× | — | 2.119 µs · 1024B · 128a | 39.23 µs · 96288B · 388a | 17.51 µs · 14376B · 256a | 73.49 µs · 78016B · 770a | 13.91 µs · 5712B · 266a | — | 31.04 µs · 2308B · 276a |
| any-add-fused | 6.219 ms · 0B · 0a | 6.148 ms · 0B · 0a | 435 µs · 0B · 0a | 14.3× | — | 42.94 µs · 0B · 0a | — | — | — | — | — | 14.6 ms · 1600952B · 200021a |
| any-add-split | 8.821 ms · 0B · 0a | 8.79 ms · 0B · 0a | 441.4 µs · 0B · 0a | 20× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.48 ms · 1600981B · 200021a |
| binary-trees | 1.719 ms · 768B · 8a | 1.713 ms · 768B · 8a | 615.9 µs · 768B · 8a | 2.79× | — | 292.8 µs · 201936B · 8414a | 3.752 ms · 1468183B · 62877a | 10.58 ms · 6995679B · 92703a | 9.108 ms · 5198846B · 69052a | 27.49 ms · 19457617B · 280714a | — | 27.88 ms · 15128172B · 446106a |
| branch-tree | 944.1 ns · 0B · 0a | 19.17 ns · 0B · 0a | 85.29 ns · 0B · 0a | 11.1× | 625.4 ns · 16B · 1a | 160.3 ns · 0B · 0a | 47.73 µs · 95384B · 660a | 15.12 µs · 2464B · 9a | 26.64 µs · 1992B · 196a | 24.46 µs · 2168B · 203a | — | 20.51 µs · 1640B · 219a |
| checked-sum | 5.092 ms · 0B · 0a | 4.719 ms · 0B · 0a | 238.9 µs · 0B · 0a | 21.3× | — | 87.94 µs · 0B · 0a | 15.13 ms · 4090056B · 499991a | — | 31.04 ms · 4780616B · 597520a | 17.39 ms · 3982812B · 497781a | — | 16.21 ms · 1601002B · 200022a |
| closure-counter | 5.224 µs · 64B · 2a | 5.233 µs · 64B · 2a | 910.5 ns · 64B · 2a | 5.74× | — | 40.13 ns · 0B · 0a | 43.87 µs · 92272B · 261a | 13.15 µs · 151B · 3a | 19.22 µs · 1264B · 13a | 79.55 µs · 58312B · 659a | — | 89.93 µs · 35629B · 922a |
| coroutine-gen | 58.11 µs · 128B · 2a | 58.32 µs · 128B · 2a | 58.3 µs · 128B · 2a | 0.997× | — | 42.34 µs · 208B · 7a | — | 330.6 µs · 149936B · 649a | 588.9 µs · 330649B · 6719a | 197.7 µs · 91800B · 3646a | — | — |
| fannkuch | 656.4 µs · 34608B · 1442a | 621.7 µs · 34608B · 1442a | 208.4 µs · 34608B · 1442a | 3.15× | — | 35.6 µs · 17280B · 720a | 1.995 ms · 456578B · 25621a | 1.562 ms · 443135B · 1460a | 19.64 ms · 14005335B · 164946a | 3.351 ms · 1367679B · 16944a | — | 4.705 ms · 2501425B · 88439a |
| fnv1a64 | 112.6 µs · 16400B · 2049a | 113.1 µs · 16400B · 2049a | 1.143 µs · 16400B · 2049a | 98.5× | — | 902.4 ns · 0B · 0a | 161.7 µs · 120808B · 3838a | — | 1.395 ms · 608254B · 18475a | 376.1 µs · 162921B · 7429a | — | 154 µs · 17282B · 2074a |
| host-call | 456.5 µs · 41752B · 3080a | 473.7 µs · 41752B · 3080a | 469.3 µs · 41752B · 3080a | 0.973× | — | 3.312 µs · 0B · 0a | 181.6 µs · 139264B · 3073a | 131.3 µs · 22536B · 1079a | 779.1 µs · 158048B · 14585a | 107.9 µs · 14920B · 1799a | — | 559.4 µs · 340634B · 9231a |
| i64-wide-fib | 26.27 ms · 2913456B · 364178a | 19.75 ms · 1942304B · 242785a | 679.9 µs · 16B · 1a | 38.6× | — | 239.6 µs · 0B · 0a | 24.94 µs · 90520B · 52a | — | 147.5 ms · 64193440B · 1942306a | 343.6 ms · 253472752B · 4248841a | — | 124.2 ms · 98686608B · 2138708a |
| indirect-recursive-fib | 972.8 µs · 0B · 0a | 972.3 µs · 0B · 0a | 60.51 µs · 0B · 0a | 16.1× | 98.98 µs · 8B · 1a | 35.05 µs · 0B · 0a | 2.053 ms · 319345B · 28655a | 1.945 ms · 704B · 2a | 2.555 ms · 4680B · 39a | 11.6 ms · 10158187B · 109494a | — | 24.46 ms · 13061336B · 394061a |
| iterative-fib | 891.1 ns · 0B · 0a | 883.5 ns · 0B · 0a | 75.43 ns · 0B · 0a | 11.8× | 83.99 ns · 8B · 1a | 11.9 ns · 0B · 0a | 24.42 µs · 90592B · 61a | 1.162 µs · 159B · 0a | 4.253 µs · 368B · 20a | 5.903 µs · 2448B · 88a | — | 6.14 µs · 944B · 81a |
| mandelbrot | 227.7 µs · 0B · 0a | 190.7 µs · 0B · 0a | 11.27 µs · 0B · 0a | 20.2× | — | 6.323 µs · 0B · 0a | 911 µs · 292345B · 25008a | 484.9 µs · 169408B · 661a | 7.95 ms · 5558648B · 104191a | 1.465 ms · 324978B · 23643a | — | 1.55 ms · 365401B · 22513a |
| map-churn | 2.475 ms · 786608B · 49a | 2.462 ms · 786608B · 49a | 662.9 µs · 786608B · 49a | 3.73× | — | 687.1 µs · 19024B · 5a | — | 11.93 ms · 7213810B · 6563a | 15.28 ms · 2369293B · 176707a | — | — | 52.1 ms · 24395149B · 725811a |
| map-iter | 3.028 ms · 249040B · 24645a | 3.034 ms · 249040B · 24645a | 2.967 ms · 249040B · 24645a | 1.02× | — | 535.6 µs · 19024B · 5a | — | 12.55 ms · 6177856B · 26325a | 22.51 ms · 13957138B · 201529a | — | — | 6.137 ms · 972941B · 93724a |
| map-ops | 61.43 µs · 12976B · 4a | 61.98 µs · 12976B · 4a | 12.15 µs · 12976B · 4a | 5.06× | — | 11.05 µs · 4904B · 3a | — | 289.9 µs · 114328B · 198a | 377 µs · 66728B · 4078a | — | — | 1.124 ms · 501519B · 15813a |
| map-string | 6.565 ms · 174184B · 9244a | 6.55 ms · 174184B · 9244a | 2.1 ms · 699144B · 13863a | 3.13× | — | 1.115 ms · 52632B · 2112a | 8.173 ms · 1463606B · 126292a | 9.522 ms · 967179B · 9917a | 16.26 ms · 590596B · 59508a | 8.667 ms · 1037357B · 80210a | — | 9.374 ms · 1281243B · 94104a |
| mat-mul | 311.7 µs · 6216B · 6a | 311.5 µs · 6216B · 6a | 8.945 µs · 6216B · 6a | 34.8× | — | 5.787 µs · 6144B · 3a | 1.314 ms · 431714B · 34871a | 666.1 µs · 143168B · 478a | 1.204 ms · 61304B · 537a | 1.466 ms · 90712B · 9350a | — | 922.9 µs · 36615B · 6036a |
| n-body | 495.3 µs · 504B · 14a | 413.8 µs · 504B · 14a | 19.21 µs · 504B · 14a | 25.8× | — | 7.345 µs · 0B · 0a | 1.46 ms · 386897B · 35892a | 1.235 ms · 258913B · 2002a | 3.283 ms · 658436B · 81545a | 2.41 ms · 382714B · 34975a | — | 1.768 ms · 445469B · 20669a |
| n-queens | 274.2 µs · 120B · 6a | 316.8 µs · 120B · 6a | 31.83 µs · 120B · 6a | 8.61× | — | 6.005 µs · 0B · 0a | 924.3 µs · 234865B · 17784a | 567.9 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.39 ms · 410346B · 5147a | — | 2.038 ms · 766003B · 33371a |
| naive-checksum | 189.3 µs · 0B · 0a | 108.2 µs · 0B · 0a | 8.71 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 591 µs · 235753B · 18206a | 501.1 µs · 174768B · 682a | 858 µs · 155640B · 19402a | 781.7 µs · 163817B · 20409a | — | 312.2 µs · 8977B · 2071a |
| permutation-flips | 104.5 µs · 7680B · 128a | 104.6 µs · 7680B · 128a | 16.83 µs · 7680B · 128a | 6.21× | — | 1.88 ns · 0B · 0a | 547.5 µs · 292857B · 9856a | 235.1 µs · 78808B · 451a | 528 µs · 122504B · 765a | 485.4 µs · 111976B · 2368a | — | 1.015 µs · 528B · 13a |
| recursive-fib-20 | 575.2 µs · 0B · 0a | 580.1 µs · 0B · 0a | 47.2 µs · 0B · 0a | 12.2× | 42.76 µs · 8B · 1a | 21.51 µs · 0B · 0a | 1.912 ms · 319346B · 28655a | 2.163 ms · 704B · 2a | 2.982 ms · 4680B · 39a | 11.34 ms · 9807918B · 109494a | — | 10.83 ms · 8302712B · 192848a |
| recursive-fib-35 | 814.5 ms · 0B · 0a | 791.1 ms · 0B · 0a | 64.37 ms · 0B · 0a | 12.7× | 58.24 ms · 8B · 1a | 29.12 ms · 0B · 0a | 2.58 s · 312797488B · 39088170a | 2.951 s · 971008B · 3793a | 4.054 s · 375360B · 46373a | 15.72 s · 13378021888B · 149349994a | — | — |
| sieve | 15.07 µs · 1048B · 2a | 15.02 µs · 1048B · 2a | 931.7 ns · 1048B · 2a | 16.2× | 1.024 µs · 8B · 1a | 351.6 ns · 0B · 0a | 139 µs · 122504B · 1611a | 51.56 µs · 18416B · 44a | 83.96 µs · 1872B · 25a | 76.85 µs · 5704B · 30a | — | 82.37 µs · 4368B · 795a |
| sort-stress | 391.4 µs · 5136B · 512a | 372 µs · 5136B · 512a | 12.71 µs · 5136B · 512a | 30.8× | — | 5.831 µs · 1024B · 2a | 1.253 ms · 270945B · 19965a | 852.3 µs · 36568B · 365a | 1.799 ms · 49104B · 3621a | 1.772 ms · 23448B · 2034a | — | 924.5 µs · 17475B · 1708a |
| spectral-norm | 427.1 µs · 648B · 6a | 343.2 µs · 648B · 6a | 8.387 µs · 648B · 6a | 50.9× | — | 7.054 µs · 576B · 3a | 1.988 ms · 571370B · 54822a | 1.07 ms · 234784B · 925a | 2.437 ms · 275337B · 33729a | 4.573 ms · 2457134B · 52718a | — | 4.036 ms · 2448007B · 74233a |
| string-build | 601.7 µs · 85408B · 4107a | 587.6 µs · 85408B · 4107a | 537.4 µs · 85408B · 4107a | 1.12× | — | 392.4 µs · 855888B · 5001a | 2.501 ms · 2211273B · 36101a | 2.319 ms · 1078112B · 13859a | 3.185 ms · 1147384B · 26883a | 2.453 ms · 1326242B · 24469a | — | 3.107 ms · 2372773B · 41432a |
| string-compare | 1 ms · 21136B · 1284a | 996 µs · 21136B · 1284a | 218.5 µs · 21136B · 1284a | 4.58× | — | 62.17 µs · 9632B · 1585a | 1.655 ms · 296281B · 20528a | 1.134 ms · 59712B · 3431a | 2.326 ms · 50744B · 3848a | 1.852 ms · 209521B · 5520a | — | 2.364 ms · 503615B · 31846a |
| struct-tree-walk | 258.7 µs · 768B · 8a | 259 µs · 768B · 8a | 111.5 µs · 768B · 8a | 2.32× | — | 1.899 ns · 0B · 0a | 661.2 µs · 458379B · 5114a | 1.337 ms · 818511B · 11253a | 1.074 ms · 558960B · 6149a | 3.443 ms · 2570664B · 34797a | — | 1.176 µs · 600B · 17a |
| tail-ping-pong | 21.57 µs · 0B · 0a | 21.7 µs · 0B · 0a | 477.2 ns · 0B · 0a | 45.2× | — | 891.1 ns · 0B · 0a | 112.9 µs · 106112B · 2001a | 37.71 µs · 21856B · 85a | 111.7 µs · 13984B · 1726a | 119 µs · 14280B · 1731a | — | 533.5 µs · 348834B · 9016a |
| tail-sum | 21.7 µs · 0B · 0a | 21.75 µs · 0B · 0a | 673.2 ns · 0B · 0a | 32.2× | — | 300.8 ns · 0B · 0a | 108.8 µs · 106112B · 2001a | 37.13 µs · 21856B · 85a | 110.9 µs · 13984B · 1726a | 118.1 µs · 14280B · 1731a | — | 84.75 µs · 4608B · 1017a |
| typed-array-sum | 5.651 µs · 0B · 0a | 5.688 µs · 0B · 0a | 259.7 ns · 0B · 0a | 21.8× | 265.6 ns · 8B · 1a | 1.876 ns · 0B · 0a | 46.54 µs · 94208B · 513a | 8.399 µs · 4000B · 15a | 27.18 µs · 2080B · 238a | 16.94 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.8 µs · 18424B · 2046a | 103.2 µs · 18424B · 2046a | 1.357 µs · 18424B · 2046a | 76.5× | — | 361.5 ns · 0B · 0a | 105.4 µs · 107608B · 2188a | — | 899.4 µs · 447259B · 12736a | 401.8 µs · 199938B · 7772a | — | 101 µs · 13545B · 1317a |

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
