# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.701 µs · 0B · 0a | 8.683 µs · 0B · 0a | 5.264 µs · 0B · 0a | 1.65× | — | 2.192 µs · 1024B · 128a | 37.78 µs · 96289B · 388a | 17.73 µs · 14376B · 256a | 70.92 µs · 78016B · 770a | 14.52 µs · 5712B · 266a | — | 30.98 µs · 2308B · 276a |
| any-add-fused | 5.919 ms · 0B · 0a | 5.904 ms · 0B · 0a | 144.9 µs · 0B · 0a | 40.9× | — | 42.89 µs · 0B · 0a | — | — | — | — | — | 14.51 ms · 1600952B · 200021a |
| any-add-split | 8.327 ms · 0B · 0a | 5.904 ms · 0B · 0a | 146.1 µs · 0B · 0a | 57× | — | 42.97 µs · 0B · 0a | — | — | — | — | — | 14.57 ms · 1600995B · 200021a |
| async-gather | 207.7 µs · 97400B · 429a | 218.6 µs · 97400B · 429a | 211.2 µs · 168960B · 494a | 0.984× | — | 191.2 µs · 3390B · 66a | — | 1.865 ms · 7219449B · 3249a | 1.509 ms · 777243B · 9707a | 487.1 µs · 186106B · 4529a | — | 391.7 µs · 60319B · 2660a |
| binary-trees | 1.776 ms · 768B · 8a | 1.821 ms · 768B · 8a | 611.6 µs · 768B · 8a | 2.9× | — | 301.2 µs · 201936B · 8414a | 3.916 ms · 1468186B · 62877a | 10.5 ms · 6995676B · 92703a | 9.149 ms · 5198706B · 69052a | 27.16 ms · 19457590B · 280714a | — | 30.09 ms · 15128181B · 446106a |
| branch-tree | 1.058 µs · 0B · 0a | 19.11 ns · 0B · 0a | 105.7 ns · 0B · 0a | 10× | 627.8 ns · 16B · 1a | 160.7 ns · 0B · 0a | 45.27 µs · 95384B · 660a | 15.21 µs · 2464B · 9a | 26.69 µs · 1992B · 196a | 24.67 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| channel-pingpong | 469.4 µs · 60600B · 2081a | 458.3 µs · 60600B · 2081a | 550.9 µs · 60600B · 2081a | 0.852× | — | 190.6 µs · 262B · 3a | — | — | — | — | — | 405.9 µs · 34963B · 3117a |
| checked-sum | 5.346 ms · 0B · 0a | 4.93 ms · 0B · 0a | 239 µs · 0B · 0a | 22.4× | — | 88.17 µs · 0B · 0a | 15.8 ms · 4090057B · 499991a | — | 31.75 ms · 4780622B · 597520a | 17.48 ms · 3982824B · 497781a | — | 16.15 ms · 1600969B · 200022a |
| closure-counter | 5.287 µs · 64B · 2a | 5.264 µs · 64B · 2a | 925.2 ns · 64B · 2a | 5.71× | — | 40.19 ns · 0B · 0a | 41.3 µs · 92272B · 261a | 12.98 µs · 151B · 3a | 19.55 µs · 1264B · 13a | 83.25 µs · 58312B · 659a | — | 89.1 µs · 35627B · 922a |
| coroutine-gen | 57.9 µs · 240B · 3a | 57.91 µs · 240B · 3a | 9.691 µs · 240B · 3a | 5.97× | — | 42.98 µs · 208B · 7a | — | 332.3 µs · 149936B · 649a | 629.7 µs · 330650B · 6719a | 207.9 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.8 µs · 672B · 6a | 155.3 µs · 688B · 6a | 49.11 µs · 672B · 6a | 3.13× | — | 89.73 µs · 400B · 13a | — | 757.5 µs · 299927B · 1300a | 3.09 ms · 1822978B · 27767a | 1.239 ms · 772901B · 14463a | — | — |
| fannkuch | 676.2 µs · 34608B · 1442a | 643.4 µs · 34608B · 1442a | 182.6 µs · 34608B · 1442a | 3.7× | — | 36.49 µs · 17280B · 720a | 2.043 ms · 456579B · 25621a | 1.562 ms · 443136B · 1460a | 20.03 ms · 14005384B · 164946a | 3.461 ms · 1367679B · 16944a | — | 4.706 ms · 2501434B · 88439a |
| fnv1a64 | 115.5 µs · 16400B · 2049a | 115.8 µs · 16400B · 2049a | 1.151 µs · 16400B · 2049a | 100× | — | 904.2 ns · 0B · 0a | 167 µs · 120808B · 3838a | — | 1.491 ms · 608270B · 18475a | 408.4 µs · 162921B · 7429a | — | 153.2 µs · 17282B · 2074a |
| host-call | 82.7 µs · 0B · 0a | 86.03 µs · 0B · 0a | 82.84 µs · 0B · 0a | 0.998× | — | 3.32 µs · 0B · 0a | 188.3 µs · 139264B · 3073a | 131.6 µs · 22536B · 1079a | 810.4 µs · 158049B · 14585a | 107.1 µs · 14920B · 1799a | — | 553.1 µs · 340635B · 9231a |
| i64-wide-fib | 26.79 ms · 2913456B · 364178a | 20.47 ms · 1942304B · 242785a | 680.5 µs · 16B · 1a | 39.4× | — | 239.3 µs · 0B · 0a | 21.84 µs · 90520B · 52a | — | 159.1 ms · 64193488B · 1942306a | 351.7 ms · 253473024B · 4248842a | — | 126.5 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 1.018 ms · 0B · 0a | 1.021 ms · 0B · 0a | 60.62 µs · 0B · 0a | 16.8× | 99.15 µs · 8B · 1a | 35.04 µs · 0B · 0a | 2.074 ms · 319345B · 28655a | 1.952 ms · 703B · 2a | 2.567 ms · 4680B · 39a | 11.9 ms · 10158210B · 109494a | — | 23.99 ms · 13061339B · 394061a |
| iterative-fib | 940.2 ns · 0B · 0a | 924.9 ns · 0B · 0a | 98.13 ns · 0B · 0a | 9.58× | 84.75 ns · 8B · 1a | 11.92 ns · 0B · 0a | 22.95 µs · 90592B · 61a | 1.148 µs · 160B · 0a | 4.233 µs · 368B · 20a | 6.128 µs · 2448B · 88a | — | 6.121 µs · 944B · 81a |
| mandelbrot | 236.4 µs · 0B · 0a | 197.2 µs · 0B · 0a | 11.26 µs · 0B · 0a | 21× | — | 6.351 µs · 0B · 0a | 970.3 µs · 292345B · 25008a | 484.9 µs · 169408B · 661a | 8.503 ms · 5558657B · 104191a | 1.516 ms · 324978B · 23643a | — | 1.531 ms · 365405B · 22513a |
| map-churn | 2.548 ms · 786608B · 49a | 2.556 ms · 786608B · 49a | 668.2 µs · 786608B · 49a | 3.81× | — | 690.2 µs · 19024B · 5a | — | 11.71 ms · 7213792B · 6563a | 15.94 ms · 2369302B · 176707a | — | — | 51.1 ms · 24395138B · 725811a |
| map-items | 2.477 ms · 163232B · 4228a | 2.477 ms · 163232B · 4228a | 842.9 µs · 169984B · 4580a | 2.94× | — | 351.3 µs · 57584B · 929a | 6.57 ms · 4080457B · 69972a | — | 101.8 ms · 82246962B · 954372a | 7.508 ms · 3412847B · 134877a | — | 7.315 ms · 1747195B · 139270a |
| map-iter | 1.92 ms · 58320B · 101a | 1.915 ms · 58320B · 101a | 280.4 µs · 58320B · 101a | 6.85× | — | 538.4 µs · 19024B · 5a | — | 12.46 ms · 6177866B · 26325a | 23.13 ms · 13957165B · 201529a | — | — | 6.108 ms · 972953B · 93724a |
| map-ops | 63.98 µs · 12976B · 4a | 63.71 µs · 12976B · 4a | 11.83 µs · 12976B · 4a | 5.41× | — | 11.12 µs · 4904B · 3a | — | 281.9 µs · 114328B · 198a | 385.6 µs · 66728B · 4078a | — | — | 1.1 ms · 501515B · 15813a |
| map-string | 6.737 ms · 174184B · 9244a | 6.698 ms · 174184B · 9244a | 1.984 ms · 536632B · 13267a | 3.4× | — | 1.12 ms · 52632B · 2112a | 8.278 ms · 1463610B · 126292a | 9.546 ms · 967169B · 9917a | 16.52 ms · 590605B · 59508a | 8.893 ms · 1037407B · 80210a | — | 9.34 ms · 1281248B · 94104a |
| mat-mul | 326.9 µs · 6216B · 6a | 327.2 µs · 6216B · 6a | 8.863 µs · 6216B · 6a | 36.9× | — | 5.608 µs · 6144B · 3a | 1.373 ms · 431715B · 34871a | 667 µs · 143168B · 478a | 1.219 ms · 61304B · 537a | 1.481 ms · 90712B · 9350a | — | 925.7 µs · 36613B · 6036a |
| n-body | 515.6 µs · 504B · 14a | 430.2 µs · 504B · 14a | 18.62 µs · 504B · 14a | 27.7× | — | 7.371 µs · 0B · 0a | 1.502 ms · 386898B · 35892a | 1.213 ms · 258913B · 2002a | 3.348 ms · 658439B · 81545a | 2.446 ms · 382714B · 34975a | — | 1.737 ms · 445467B · 20669a |
| n-queens | 288.6 µs · 120B · 6a | 335.4 µs · 120B · 6a | 31.23 µs · 120B · 6a | 9.24× | — | 6.023 µs · 0B · 0a | 948.3 µs · 234865B · 17784a | 568.7 µs · 14423B · 63a | 1.106 ms · 7424B · 35a | 1.427 ms · 410347B · 5147a | — | 2.008 ms · 766001B · 33371a |
| naive-checksum | 195.5 µs · 0B · 0a | 112 µs · 0B · 0a | 8.734 µs · 0B · 0a | 22.4× | — | 2.762 µs · 0B · 0a | 625.7 µs · 235754B · 18206a | 478.4 µs · 174768B · 682a | 879 µs · 155640B · 19402a | 790.5 µs · 163817B · 20409a | — | 312.6 µs · 8977B · 2071a |
| parallel-fanout | 2.498 ms · 30448B · 462a | 2.445 ms · 30280B · 461a | 374.9 µs · 30280B · 461a | 6.66× | — | 258.7 µs · 432B · 10a | 40.28 ms · 10262774B · 1271576a | 29.82 ms · 12562176B · 49071a | 54.22 ms · 10460914B · 1307575a | 47.59 ms · 10461942B · 1307592a | — | 9.83 ms · 1056111B · 262412a |
| permutation-flips | 106.9 µs · 7680B · 128a | 106.9 µs · 7680B · 128a | 15.67 µs · 7680B · 128a | 6.82× | — | 1.872 ns · 0B · 0a | 569.5 µs · 292857B · 9856a | 235.9 µs · 78808B · 451a | 538.2 µs · 122504B · 765a | 503.2 µs · 111976B · 2368a | — | 980.5 ns · 528B · 13a |
| recursive-fib-20 | 625.1 µs · 0B · 0a | 621.1 µs · 0B · 0a | 47.29 µs · 0B · 0a | 13.2× | 42.81 µs · 8B · 1a | 21.53 µs · 0B · 0a | 1.924 ms · 319345B · 28655a | 2.234 ms · 704B · 2a | 2.995 ms · 4680B · 39a | 11.68 ms · 9807909B · 109494a | — | 10.68 ms · 8302708B · 192848a |
| recursive-fib-35 | 837.9 ms · 0B · 0a | 842.2 ms · 0B · 0a | 64 ms · 0B · 0a | 13.1× | 58.3 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.566 s · 312797280B · 39088167a | 2.972 s · 971008B · 3793a | 4.065 s · 375360B · 46373a | 15.88 s · 13378020688B · 149349979a | — | — |
| sieve | 15.57 µs · 1048B · 2a | 15.71 µs · 1048B · 2a | 917.1 ns · 1048B · 2a | 17× | 1.05 µs · 8B · 1a | 351.3 ns · 0B · 0a | 141.2 µs · 122504B · 1611a | 50.75 µs · 18416B · 44a | 84.75 µs · 1872B · 25a | 77.36 µs · 5704B · 30a | — | 81.92 µs · 4368B · 795a |
| sort-stress | 397.7 µs · 5136B · 512a | 382.9 µs · 5136B · 512a | 12.66 µs · 5136B · 512a | 31.4× | — | 5.847 µs · 1024B · 2a | 1.276 ms · 270945B · 19965a | 845.4 µs · 36567B · 365a | 1.799 ms · 49104B · 3621a | 1.777 ms · 23448B · 2034a | — | 931.6 µs · 17474B · 1708a |
| spectral-norm | 444.4 µs · 648B · 6a | 359.1 µs · 648B · 6a | 8.212 µs · 648B · 6a | 54.1× | — | 7.048 µs · 576B · 3a | 2.082 ms · 571371B · 54822a | 1.077 ms · 234784B · 925a | 2.481 ms · 275338B · 33729a | 4.803 ms · 2457136B · 52718a | — | 4.031 ms · 2447999B · 74233a |
| string-build | 621.4 µs · 85408B · 4107a | 612.8 µs · 85408B · 4107a | 410.3 µs · 85408B · 4107a | 1.51× | — | 359.9 µs · 855888B · 5001a | 2.437 ms · 2211274B · 36101a | 2.311 ms · 1078111B · 13859a | 3.194 ms · 1147383B · 26883a | 2.541 ms · 1326245B · 24469a | — | 3.135 ms · 2372789B · 41432a |
| string-compare | 1.029 ms · 21136B · 1284a | 1.027 ms · 21136B · 1284a | 205 µs · 21136B · 1284a | 5.02× | — | 63.27 µs · 9632B · 1585a | 1.663 ms · 296282B · 20528a | 1.133 ms · 59712B · 3431a | 2.328 ms · 50744B · 3848a | 1.843 ms · 209521B · 5520a | — | 2.357 ms · 503619B · 31846a |
| struct-tree-walk | 267.4 µs · 768B · 8a | 267.7 µs · 768B · 8a | 111.2 µs · 768B · 8a | 2.4× | — | 1.896 ns · 0B · 0a | 646.4 µs · 458379B · 5114a | 1.37 ms · 818512B · 11253a | 1.102 ms · 558961B · 6149a | 3.418 ms · 2570662B · 34797a | — | 1.154 µs · 600B · 17a |
| tail-ping-pong | 22.23 µs · 0B · 0a | 22.13 µs · 0B · 0a | 474.9 ns · 0B · 0a | 46.8× | — | 892.4 ns · 0B · 0a | 108.3 µs · 106112B · 2001a | 35.69 µs · 21855B · 85a | 110.1 µs · 13984B · 1726a | 118.8 µs · 14280B · 1731a | — | 539.3 µs · 348835B · 9016a |
| tail-sum | 22.21 µs · 0B · 0a | 22.21 µs · 0B · 0a | 673.1 ns · 0B · 0a | 33× | — | 301.8 ns · 0B · 0a | 108 µs · 106112B · 2001a | 35.41 µs · 21856B · 85a | 111.3 µs · 13984B · 1726a | 119.1 µs · 14280B · 1731a | — | 84.68 µs · 4608B · 1017a |
| typed-array-sum | 5.956 µs · 0B · 0a | 5.986 µs · 0B · 0a | 280.2 ns · 0B · 0a | 21.3× | 266 ns · 8B · 1a | 1.869 ns · 0B · 0a | 44.41 µs · 94208B · 513a | 8.298 µs · 4000B · 15a | 27.12 µs · 2080B · 238a | 17.44 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.4 µs · 18424B · 2046a | 105.9 µs · 18424B · 2046a | 1.322 µs · 18424B · 2046a | 80.5× | — | 360.6 ns · 0B · 0a | 104 µs · 107608B · 2188a | — | 999.3 µs · 447273B · 12736a | 430.9 µs · 199938B · 7772a | — | 101.6 µs · 13545B · 1317a |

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
