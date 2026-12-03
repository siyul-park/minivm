# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.317 µs · 0B · 0a | 8.359 µs · 0B · 0a | 5.484 µs · 0B · 0a | 1.52× | — | 2.193 µs · 1024B · 128a | 37.18 µs · 96288B · 388a | 17.06 µs · 14376B · 256a | 70.81 µs · 78016B · 770a | 14.38 µs · 5712B · 266a | — | 30.91 µs · 2308B · 276a |
| any-add-fused | 5.815 ms · 0B · 0a | 5.765 ms · 0B · 0a | 146.6 µs · 0B · 0a | 39.7× | — | 42.95 µs · 0B · 0a | — | — | — | — | — | 14.57 ms · 1600953B · 200021a |
| any-add-split | 8.187 ms · 0B · 0a | 5.78 ms · 0B · 0a | 147.4 µs · 0B · 0a | 55.5× | — | 42.96 µs · 0B · 0a | — | — | — | — | — | 14.63 ms · 1600996B · 200021a |
| binary-trees | 1.73 ms · 768B · 8a | 1.73 ms · 768B · 8a | 619.6 µs · 768B · 8a | 2.79× | — | 312.8 µs · 201937B · 8414a | 4.031 ms · 1468187B · 62877a | 10.53 ms · 6995671B · 92703a | 8.855 ms · 5198699B · 69052a | 27.67 ms · 19457609B · 280714a | — | 27.89 ms · 15128169B · 446106a |
| branch-tree | 942.2 ns · 0B · 0a | 16.79 ns · 0B · 0a | 93.3 ns · 0B · 0a | 10.1× | 629.8 ns · 16B · 1a | 160.5 ns · 0B · 0a | 48.72 µs · 95384B · 660a | 15.4 µs · 2464B · 9a | 26.76 µs · 1992B · 196a | 24.22 µs · 2168B · 203a | — | 20.57 µs · 1640B · 219a |
| checked-sum | 5.103 ms · 0B · 0a | 4.725 ms · 0B · 0a | 239 µs · 0B · 0a | 21.4× | — | 88.07 µs · 0B · 0a | 15.65 ms · 4090058B · 499991a | — | 31.26 ms · 4780619B · 597520a | 17.9 ms · 3982825B · 497781a | — | 16.32 ms · 1600947B · 200021a |
| closure-counter | 5.193 µs · 64B · 2a | 5.31 µs · 64B · 2a | 934.3 ns · 64B · 2a | 5.56× | — | 40.22 ns · 0B · 0a | 41.54 µs · 92272B · 261a | 13.06 µs · 151B · 3a | 19.46 µs · 1264B · 13a | 80.86 µs · 58312B · 659a | — | 89.6 µs · 35628B · 922a |
| coroutine-gen | 57.38 µs · 128B · 2a | 56.43 µs · 128B · 2a | 56.85 µs · 128B · 2a | 1.01× | — | 42.21 µs · 208B · 7a | — | 342.4 µs · 149935B · 649a | 601 µs · 330649B · 6719a | 202.5 µs · 91800B · 3646a | — | — |
| fannkuch | 660.5 µs · 34608B · 1442a | 626.5 µs · 34608B · 1442a | 210.8 µs · 34608B · 1442a | 3.13× | — | 35.6 µs · 17280B · 720a | 2.006 ms · 456579B · 25621a | 1.564 ms · 443136B · 1460a | 19.47 ms · 14005338B · 164946a | 3.323 ms · 1367677B · 16944a | — | 4.705 ms · 2501429B · 88439a |
| fnv1a64 | 115.1 µs · 16400B · 2049a | 114.9 µs · 16400B · 2049a | 1.152 µs · 16400B · 2049a | 99.9× | — | 903.8 ns · 0B · 0a | 161.7 µs · 120808B · 3838a | — | 1.425 ms · 608256B · 18475a | 388 µs · 162921B · 7429a | — | 153.8 µs · 17282B · 2074a |
| host-call | 482.4 µs · 41752B · 3080a | 474.5 µs · 41752B · 3080a | 470.5 µs · 41752B · 3080a | 1.03× | — | 3.317 µs · 0B · 0a | 179.4 µs · 139264B · 3073a | 128.4 µs · 22536B · 1079a | 806.6 µs · 158049B · 14585a | 108 µs · 14920B · 1799a | — | 552.9 µs · 340639B · 9231a |
| i64-wide-fib | 26.69 ms · 2913456B · 364178a | 20.34 ms · 1942304B · 242785a | 680.8 µs · 16B · 1a | 39.2× | — | 239.6 µs · 0B · 0a | 22.93 µs · 90520B · 52a | — | 156.9 ms · 64193232B · 1942305a | 342.2 ms · 253473456B · 4248845a | — | 123.5 ms · 98686656B · 2138708a |
| indirect-recursive-fib | 983.9 µs · 0B · 0a | 971.1 µs · 0B · 0a | 60.63 µs · 0B · 0a | 16.2× | 99.34 µs · 8B · 1a | 34.82 µs · 0B · 0a | 2.037 ms · 319345B · 28655a | 1.948 ms · 703B · 2a | 2.561 ms · 4680B · 39a | 11.23 ms · 10158183B · 109494a | — | 24.09 ms · 13061322B · 394061a |
| iterative-fib | 889.4 ns · 0B · 0a | 881.1 ns · 0B · 0a | 85 ns · 0B · 0a | 10.5× | 85.69 ns · 8B · 1a | 11.91 ns · 0B · 0a | 24.89 µs · 90592B · 61a | 1.156 µs · 159B · 0a | 4.252 µs · 368B · 20a | 6.112 µs · 2448B · 88a | — | 6.135 µs · 944B · 81a |
| mandelbrot | 229.7 µs · 0B · 0a | 190.3 µs · 0B · 0a | 11.28 µs · 0B · 0a | 20.4× | — | 6.326 µs · 0B · 0a | 938.3 µs · 292345B · 25008a | 490.2 µs · 169408B · 661a | 8.176 ms · 5558654B · 104191a | 1.485 ms · 324978B · 23643a | — | 1.528 ms · 365398B · 22513a |
| map-churn | 2.446 ms · 786608B · 49a | 2.454 ms · 786608B · 49a | 674.2 µs · 786608B · 49a | 3.63× | — | 687.4 µs · 19024B · 5a | — | 11.58 ms · 7213784B · 6563a | 15.72 ms · 2369300B · 176707a | — | — | 51.57 ms · 24395133B · 725811a |
| map-iter | 3.035 ms · 249040B · 24645a | 3.034 ms · 249040B · 24645a | 2.976 ms · 249040B · 24645a | 1.02× | — | 536.6 µs · 19024B · 5a | — | 12.51 ms · 6177860B · 26325a | 22.94 ms · 13957122B · 201529a | — | — | 5.959 ms · 972943B · 93724a |
| map-ops | 61.55 µs · 12976B · 4a | 61.44 µs · 12976B · 4a | 11.79 µs · 12976B · 4a | 5.22× | — | 10.93 µs · 4904B · 3a | — | 281 µs · 114328B · 198a | 385.1 µs · 66728B · 4078a | — | — | 1.15 ms · 501523B · 15813a |
| map-string | 6.558 ms · 174184B · 9244a | 6.584 ms · 174184B · 9244a | 2.092 ms · 624520B · 13086a | 3.13× | — | 1.117 ms · 52632B · 2112a | 8.232 ms · 1463603B · 126292a | 9.463 ms · 967104B · 9916a | 16.17 ms · 590605B · 59508a | 8.685 ms · 1037335B · 80210a | — | 9.342 ms · 1281220B · 94104a |
| mat-mul | 313 µs · 6216B · 6a | 315.6 µs · 6216B · 6a | 8.601 µs · 6216B · 6a | 36.4× | — | 5.613 µs · 6144B · 3a | 1.387 ms · 431714B · 34871a | 680.1 µs · 143168B · 478a | 1.207 ms · 61304B · 537a | 1.469 ms · 90712B · 9350a | — | 917.4 µs · 36615B · 6036a |
| n-body | 500.3 µs · 504B · 14a | 413.3 µs · 504B · 14a | 18.91 µs · 504B · 14a | 26.5× | — | 7.358 µs · 0B · 0a | 1.522 ms · 386898B · 35892a | 1.213 ms · 258913B · 2002a | 3.302 ms · 658436B · 81545a | 2.428 ms · 382715B · 34975a | — | 1.771 ms · 445463B · 20669a |
| n-queens | 279.3 µs · 120B · 6a | 320.4 µs · 120B · 6a | 31.52 µs · 120B · 6a | 8.86× | — | 6.001 µs · 0B · 0a | 955.7 µs · 234865B · 17784a | 572.7 µs · 14423B · 63a | 1.102 ms · 7424B · 35a | 1.441 ms · 410346B · 5147a | — | 2.011 ms · 766005B · 33371a |
| naive-checksum | 191.8 µs · 0B · 0a | 108.7 µs · 0B · 0a | 8.757 µs · 0B · 0a | 21.9× | — | 2.763 µs · 0B · 0a | 620.4 µs · 235753B · 18206a | 479.7 µs · 174768B · 682a | 881.4 µs · 155640B · 19402a | 812 µs · 163817B · 20409a | — | 310.4 µs · 8977B · 2071a |
| permutation-flips | 104.4 µs · 7680B · 128a | 104.3 µs · 7680B · 128a | 17.07 µs · 7680B · 128a | 6.11× | — | 1.877 ns · 0B · 0a | 562.5 µs · 292857B · 9856a | 237.6 µs · 78808B · 451a | 531.6 µs · 122504B · 765a | 493.8 µs · 111976B · 2368a | — | 997.4 ns · 528B · 13a |
| recursive-fib-20 | 576.4 µs · 0B · 0a | 579.5 µs · 0B · 0a | 47.43 µs · 0B · 0a | 12.2× | 42.79 µs · 8B · 1a | 21.47 µs · 0B · 0a | 1.924 ms · 319346B · 28655a | 2.312 ms · 704B · 2a | 2.977 ms · 4680B · 39a | 11.44 ms · 9807915B · 109494a | — | 10.55 ms · 8302706B · 192848a |
| recursive-fib-35 | 786.4 ms · 0B · 0a | 788.7 ms · 0B · 0a | 64.13 ms · 0B · 0a | 12.3× | 58.26 ms · 8B · 1a | 29.23 ms · 0B · 0a | 2.547 s · 312797632B · 39088169a | 2.953 s · 971008B · 3793a | 4.047 s · 375360B · 46373a | 15.63 s · 13378022096B · 149350006a | — | — |
| sieve | 15.35 µs · 1048B · 2a | 15.31 µs · 1048B · 2a | 933.7 ns · 1048B · 2a | 16.4× | 1.039 µs · 8B · 1a | 351.6 ns · 0B · 0a | 141.3 µs · 122504B · 1611a | 51.76 µs · 18416B · 44a | 84.82 µs · 1872B · 25a | 77.34 µs · 5704B · 30a | — | 81.25 µs · 4368B · 795a |
| sort-stress | 388.6 µs · 5136B · 512a | 371.8 µs · 5136B · 512a | 12.93 µs · 5136B · 512a | 30× | — | 5.825 µs · 1024B · 2a | 1.272 ms · 270945B · 19965a | 856.9 µs · 36567B · 365a | 1.797 ms · 49104B · 3621a | 1.783 ms · 23448B · 2034a | — | 927 µs · 17473B · 1708a |
| spectral-norm | 434.4 µs · 648B · 6a | 344.6 µs · 648B · 6a | 8.344 µs · 648B · 6a | 52.1× | — | 7.05 µs · 576B · 3a | 2.004 ms · 571370B · 54822a | 1.082 ms · 234784B · 925a | 2.427 ms · 275337B · 33729a | 4.691 ms · 2457135B · 52718a | — | 4.084 ms · 2448010B · 74233a |
| string-build | 602.6 µs · 85408B · 4107a | 595.3 µs · 85408B · 4107a | 552.6 µs · 85408B · 4107a | 1.09× | — | 360.7 µs · 855889B · 5001a | 2.415 ms · 2211271B · 36101a | 2.333 ms · 1078112B · 13859a | 3.168 ms · 1147382B · 26883a | 2.514 ms · 1326242B · 24469a | — | 3.172 ms · 2372776B · 41432a |
| string-compare | 1.013 ms · 21136B · 1284a | 1.012 ms · 21136B · 1284a | 220.7 µs · 21136B · 1284a | 4.59× | — | 62.15 µs · 9632B · 1585a | 1.659 ms · 296281B · 20528a | 1.136 ms · 59712B · 3431a | 2.335 ms · 50744B · 3848a | 1.831 ms · 209521B · 5520a | — | 2.376 ms · 503612B · 31846a |
| struct-tree-walk | 259.1 µs · 768B · 8a | 259.8 µs · 768B · 8a | 112.4 µs · 768B · 8a | 2.31× | — | 1.877 ns · 0B · 0a | 649.2 µs · 458379B · 5114a | 1.356 ms · 818512B · 11253a | 1.076 ms · 558960B · 6149a | 3.47 ms · 2570662B · 34797a | — | 1.153 µs · 600B · 17a |
| tail-ping-pong | 21.6 µs · 0B · 0a | 21.64 µs · 0B · 0a | 482.4 ns · 0B · 0a | 44.8× | — | 892.8 ns · 0B · 0a | 109.8 µs · 106112B · 2001a | 36.51 µs · 21856B · 85a | 109 µs · 13984B · 1726a | 117.7 µs · 14280B · 1731a | — | 540.8 µs · 348835B · 9016a |
| tail-sum | 21.57 µs · 0B · 0a | 21.56 µs · 0B · 0a | 680.1 ns · 0B · 0a | 31.7× | — | 301.2 ns · 0B · 0a | 107.9 µs · 106112B · 2001a | 35.61 µs · 21856B · 85a | 109.1 µs · 13984B · 1726a | 117.8 µs · 14280B · 1731a | — | 84.49 µs · 4608B · 1017a |
| typed-array-sum | 5.648 µs · 0B · 0a | 5.647 µs · 0B · 0a | 270.7 ns · 0B · 0a | 20.9× | 266.5 ns · 8B · 1a | 1.878 ns · 0B · 0a | 45.27 µs · 94208B · 513a | 8.411 µs · 4000B · 15a | 27.37 µs · 2080B · 238a | 17.21 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.9 µs · 18424B · 2046a | 107.8 µs · 18424B · 2046a | 1.333 µs · 18424B · 2046a | 79.4× | — | 360.7 ns · 0B · 0a | 104 µs · 107608B · 2188a | — | 986.5 µs · 447254B · 12735a | 425.8 µs · 199937B · 7772a | — | 101.8 µs · 13545B · 1317a |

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
