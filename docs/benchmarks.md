# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.35 µs · 0B · 0a | 6.317 µs · 0B · 0a | 3.952 µs · 0B · 0a | 1.61× | — | 1.875 µs · 1024B · 128a | 26.09 µs · 96288B · 388a | 13.71 µs · 14376B · 256a | 55.38 µs · 78016B · 770a | 10.53 µs · 5712B · 266a | — | 23.15 µs · 2308B · 276a |
| any-add-fused | 4.638 ms · 0B · 0a | 4.617 ms · 0B · 0a | 118.5 µs · 0B · 0a | 39.2× | — | 31.41 µs · 0B · 0a | — | — | — | — | — | 9.934 ms · 1600913B · 200021a |
| any-add-split | 6.417 ms · 0B · 0a | 4.637 ms · 0B · 0a | 115.3 µs · 0B · 0a | 55.6× | — | 32.86 µs · 0B · 0a | — | — | — | — | — | 9.744 ms · 1600914B · 200021a |
| async-gather | 163.3 µs · 97400B · 429a | 187.3 µs · 97400B · 429a | 173.8 µs · 134944B · 1006a | 0.94× | — | 182.5 µs · 3374B · 66a | — | 1.213 ms · 7219452B · 3249a | 1.041 ms · 777239B · 9707a | 320.7 µs · 186106B · 4529a | — | 320.3 µs · 60319B · 2660a |
| binary-trees | 1.222 ms · 768B · 8a | 1.249 ms · 768B · 8a | 456.5 µs · 768B · 8a | 2.68× | — | 230.5 µs · 201936B · 8414a | 2.986 ms · 1468186B · 62877a | 8.385 ms · 6995681B · 92703a | 6.991 ms · 5198704B · 69052a | 20.53 ms · 19457582B · 280714a | — | 21.74 ms · 15128164B · 446106a |
| branch-tree | 846.7 ns · 0B · 0a | 13.45 ns · 0B · 0a | 73.51 ns · 0B · 0a | 11.5× | 641.9 ns · 16B · 1a | 109.7 ns · 0B · 0a | 33.24 µs · 95384B · 660a | 11.09 µs · 2464B · 9a | 20.28 µs · 1992B · 196a | 17.34 µs · 2168B · 203a | — | 14.55 µs · 1640B · 219a |
| channel-pingpong | 343.1 µs · 60600B · 2081a | 339.3 µs · 60600B · 2081a | 419.2 µs · 60600B · 2081a | 0.818× | — | 175.8 µs · 259B · 3a | — | — | — | — | — | 302.8 µs · 34961B · 3117a |
| checked-sum | 4 ms · 0B · 0a | 3.714 ms · 0B · 0a | 255.8 µs · 0B · 0a | 15.6× | — | 70.33 µs · 0B · 0a | 12.4 ms · 4090060B · 499991a | — | 23.08 ms · 4780621B · 597520a | 13.04 ms · 3982822B · 497781a | — | 10.96 ms · 1600933B · 200021a |
| closure-counter | 4.344 µs · 64B · 2a | 4.353 µs · 64B · 2a | 654 ns · 64B · 2a | 6.64× | — | 43.33 ns · 0B · 0a | 30.02 µs · 92272B · 261a | 11.18 µs · 152B · 3a | 14.1 µs · 1264B · 13a | 58.1 µs · 58312B · 659a | — | 68.78 µs · 35628B · 922a |
| coroutine-gen | 41.35 µs · 240B · 3a | 41.26 µs · 240B · 3a | 6.654 µs · 240B · 3a | 6.21× | — | 43.67 µs · 208B · 7a | — | 233.7 µs · 149936B · 649a | 432 µs · 330650B · 6719a | 143 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 106.4 µs · 672B · 6a | 107.1 µs · 688B · 6a | 36.09 µs · 672B · 6a | 2.95× | — | 89.86 µs · 400B · 13a | — | 535.2 µs · 299928B · 1300a | 2.229 ms · 1822978B · 27767a | 862.4 µs · 772900B · 14463a | — | — |
| fannkuch | 524.4 µs · 34608B · 1442a | 496.6 µs · 34608B · 1442a | 123.7 µs · 34608B · 1442a | 4.24× | — | 25.38 µs · 17280B · 720a | 1.546 ms · 456578B · 25621a | 1.204 ms · 443135B · 1460a | 14.51 ms · 14005357B · 164946a | 2.479 ms · 1367677B · 16944a | — | 3.441 ms · 2501434B · 88439a |
| fnv1a64 | 85.55 µs · 16400B · 2049a | 84.52 µs · 16400B · 2049a | 1.136 µs · 16400B · 2049a | 75.3× | — | 953.5 ns · 0B · 0a | 123.1 µs · 120808B · 3838a | — | 1.071 ms · 608274B · 18475a | 267.8 µs · 162921B · 7429a | — | 105.9 µs · 17282B · 2074a |
| host-call | 61.46 µs · 0B · 0a | 61.46 µs · 0B · 0a | 61.68 µs · 0B · 0a | 0.996× | — | 3.515 µs · 0B · 0a | 126.2 µs · 139264B · 3073a | 93.84 µs · 22536B · 1079a | 571.3 µs · 158048B · 14585a | 77.84 µs · 14920B · 1799a | — | 402.9 µs · 340636B · 9231a |
| i64-wide-fib | 17.88 ms · 2913456B · 364178a | 13.5 ms · 1942288B · 242785a | 447 µs · 16B · 1a | 40× | — | 248.2 µs · 0B · 0a | 17.81 µs · 90520B · 52a | — | 113.8 ms · 64193408B · 1942306a | 256.4 ms · 253473040B · 4248841a | — | 93.3 ms · 98686596B · 2138708a |
| indirect-recursive-fib | 742.2 µs · 0B · 0a | 730.4 µs · 0B · 0a | 43.85 µs · 0B · 0a | 16.9× | 80.65 µs · 8B · 1a | 29.27 µs · 0B · 0a | 1.457 ms · 319345B · 28655a | 1.6 ms · 704B · 2a | 1.812 ms · 4680B · 39a | 8.807 ms · 10158194B · 109494a | — | 17.95 ms · 13061303B · 394061a |
| iterative-fib | 714.1 ns · 0B · 0a | 712.1 ns · 0B · 0a | 68.89 ns · 0B · 0a | 10.4× | 77.36 ns · 8B · 1a | 14.73 ns · 0B · 0a | 18.69 µs · 90592B · 61a | 867.8 ns · 159B · 0a | 3.333 µs · 368B · 20a | 4.448 µs · 2448B · 88a | — | 4.303 µs · 944B · 81a |
| mandelbrot | 191.2 µs · 0B · 0a | 157.9 µs · 0B · 0a | 10.52 µs · 0B · 0a | 18.2× | — | 6.343 µs · 0B · 0a | 760.6 µs · 292345B · 25008a | 472 µs · 169408B · 661a | 6.143 ms · 5558652B · 104191a | 1.204 ms · 324978B · 23643a | — | 959.1 µs · 365395B · 22513a |
| map-churn | 1.98 ms · 786608B · 49a | 1.986 ms · 786608B · 49a | 580.8 µs · 786608B · 49a | 3.41× | — | 536.9 µs · 19024B · 5a | — | 9.026 ms · 7213814B · 6563a | 11.25 ms · 2369304B · 176707a | — | — | 39.04 ms · 24395120B · 725811a |
| map-items | 1.817 ms · 163232B · 4228a | 1.813 ms · 163232B · 4228a | 592.2 µs · 169984B · 4580a | 3.07× | — | 279.4 µs · 57584B · 929a | 5.086 ms · 4080456B · 69972a | — | 73.02 ms · 82246968B · 954372a | 6.007 ms · 3412894B · 134877a | — | 4.929 ms · 1747149B · 139269a |
| map-iter | 1.366 ms · 58320B · 101a | 1.362 ms · 58320B · 101a | 211.7 µs · 58320B · 101a | 6.45× | — | 395.3 µs · 19024B · 5a | — | 9.423 ms · 6177868B · 26325a | 16.39 ms · 13957126B · 201529a | — | — | 4.459 ms · 972921B · 93724a |
| map-ops | 51.41 µs · 12976B · 4a | 51.26 µs · 12976B · 4a | 10.41 µs · 12976B · 4a | 4.94× | — | 8.684 µs · 4904B · 3a | — | 211.4 µs · 114328B · 198a | 281.1 µs · 66728B · 4078a | — | — | 809.2 µs · 501518B · 15813a |
| map-string | 4.875 ms · 174184B · 9244a | 4.889 ms · 174184B · 9244a | 1.43 ms · 563696B · 12905a | 3.41× | — | 845.7 µs · 52632B · 2112a | 6.343 ms · 1463604B · 126292a | 7.509 ms · 967116B · 9917a | 12.04 ms · 590593B · 59508a | 6.239 ms · 1037288B · 80209a | — | 6.581 ms · 1281208B · 94103a |
| mat-mul | 246.7 µs · 6216B · 6a | 246.6 µs · 6216B · 6a | 7.332 µs · 6216B · 6a | 33.6× | — | 5.015 µs · 6144B · 3a | 1.049 ms · 431714B · 34871a | 500.9 µs · 143169B · 478a | 916.6 µs · 61304B · 537a | 1.017 ms · 90712B · 9350a | — | 619.9 µs · 36612B · 6036a |
| n-body | 397.7 µs · 504B · 14a | 334.2 µs · 504B · 14a | 13.76 µs · 504B · 14a | 28.9× | — | 5.804 µs · 0B · 0a | 1.119 ms · 386898B · 35892a | 847.3 µs · 258913B · 2002a | 2.362 ms · 658437B · 81545a | 1.728 ms · 382714B · 34975a | — | 1.182 ms · 445461B · 20669a |
| n-queens | 225.9 µs · 120B · 6a | 258.6 µs · 120B · 6a | 22.48 µs · 120B · 6a | 10× | — | 4.323 µs · 0B · 0a | 751.9 µs · 234865B · 17784a | 433.1 µs · 14423B · 63a | 857.1 µs · 7424B · 35a | 1.058 ms · 410346B · 5147a | — | 1.387 ms · 765997B · 33371a |
| naive-checksum | 162.9 µs · 0B · 0a | 95.13 µs · 0B · 0a | 10.12 µs · 0B · 0a | 16.1× | — | 2.576 µs · 0B · 0a | 476.5 µs · 235753B · 18206a | 385.7 µs · 174768B · 682a | 652 µs · 155640B · 19402a | 577.4 µs · 163817B · 20409a | — | 231 µs · 8977B · 2071a |
| parallel-fanout | 2.006 ms · 30280B · 461a | 2.007 ms · 30280B · 461a | 373.9 µs · 30280B · 461a | 5.37× | — | 269.1 µs · 432B · 10a | 32.37 ms · 10262776B · 1271576a | 24.57 ms · 12562176B · 49071a | 39.44 ms · 10460902B · 1307575a | 34.99 ms · 10461939B · 1307592a | — | 7.246 ms · 1056094B · 262412a |
| permutation-flips | 83.53 µs · 7680B · 128a | 83.69 µs · 7680B · 128a | 13.05 µs · 7680B · 128a | 6.4× | — | 2.065 ns · 0B · 0a | 425 µs · 292857B · 9856a | 178.7 µs · 78808B · 451a | 399.5 µs · 122504B · 765a | 376.9 µs · 111976B · 2368a | — | 740.4 ns · 528B · 13a |
| recursive-fib-20 | 425.2 µs · 0B · 0a | 437.6 µs · 0B · 0a | 30.77 µs · 0B · 0a | 13.8× | 43.15 µs · 8B · 1a | 22.64 µs · 0B · 0a | 1.405 ms · 319345B · 28655a | 1.595 ms · 704B · 2a | 2.003 ms · 4680B · 39a | 8.538 ms · 9807910B · 109494a | — | 7.859 ms · 8302688B · 192848a |
| recursive-fib-35 | 579.6 ms · 0B · 0a | 601 ms · 0B · 0a | 42.16 ms · 0B · 0a | 13.7× | 58.82 ms · 8B · 1a | 30.95 ms · 0B · 0a | 1.895 s · 312797440B · 39088167a | 2.19 s · 971008B · 3793a | 2.8 s · 375360B · 46373a | 11.34 s · 13378017952B · 149349939a | — | — |
| sieve | 12.2 µs · 1048B · 2a | 12.19 µs · 1048B · 2a | 711 ns · 1048B · 2a | 17.2× | 702.5 ns · 8B · 1a | 288.2 ns · 0B · 0a | 101.4 µs · 122504B · 1611a | 39.07 µs · 18416B · 44a | 61.8 µs · 1872B · 25a | 56.65 µs · 5704B · 30a | — | 56.12 µs · 4368B · 795a |
| sort-stress | 321.7 µs · 5136B · 512a | 305.4 µs · 5136B · 512a | 9.326 µs · 5136B · 512a | 34.5× | — | 4.193 µs · 1024B · 2a | 993.2 µs · 270945B · 19965a | 662.4 µs · 36567B · 365a | 1.324 ms · 49104B · 3621a | 1.308 ms · 23448B · 2034a | — | 664.8 µs · 17474B · 1708a |
| spectral-norm | 338.7 µs · 648B · 6a | 287.7 µs · 648B · 6a | 8.699 µs · 648B · 6a | 38.9× | — | 3.925 µs · 576B · 3a | 1.502 ms · 571370B · 54822a | 835.6 µs · 234784B · 925a | 1.886 ms · 275337B · 33729a | 3.377 ms · 2457132B · 52718a | — | 2.967 ms · 2447992B · 74233a |
| string-build | 459.7 µs · 85408B · 4107a | 453.3 µs · 85408B · 4107a | 292.8 µs · 85408B · 4107a | 1.57× | — | 277.8 µs · 855889B · 5001a | 1.689 ms · 2211271B · 36101a | 1.693 ms · 1078110B · 13859a | 2.404 ms · 1147384B · 26883a | 1.765 ms · 1326241B · 24469a | — | 2.191 ms · 2372772B · 41432a |
| string-compare | 786 µs · 21136B · 1284a | 783.7 µs · 21136B · 1284a | 146.1 µs · 21136B · 1284a | 5.38× | — | 53.81 µs · 9632B · 1585a | 1.279 ms · 296281B · 20528a | 869.4 µs · 59712B · 3431a | 1.707 ms · 50744B · 3848a | 1.359 ms · 209521B · 5520a | — | 1.591 ms · 503605B · 31846a |
| struct-tree-walk | 178.5 µs · 768B · 8a | 179.3 µs · 768B · 8a | 81.28 µs · 768B · 8a | 2.2× | — | 2.054 ns · 0B · 0a | 523.4 µs · 458378B · 5114a | 1.063 ms · 818511B · 11253a | 854.1 µs · 558962B · 6149a | 2.549 ms · 2570664B · 34797a | — | 880.4 ns · 600B · 17a |
| tail-ping-pong | 16.88 µs · 0B · 0a | 16.97 µs · 0B · 0a | 408.3 ns · 0B · 0a | 41.3× | — | 788.5 ns · 0B · 0a | 80.63 µs · 106112B · 2001a | 26.41 µs · 21856B · 85a | 87.67 µs · 13984B · 1726a | 90.48 µs · 14280B · 1731a | — | 391.2 µs · 348830B · 9016a |
| tail-sum | 16.96 µs · 0B · 0a | 16.8 µs · 0B · 0a | 575.9 ns · 0B · 0a | 29.5× | — | 323.9 ns · 0B · 0a | 82.23 µs · 106112B · 2001a | 26.36 µs · 21856B · 85a | 87.31 µs · 13984B · 1726a | 90.41 µs · 14280B · 1731a | — | 58.38 µs · 4608B · 1017a |
| typed-array-sum | 4.508 µs · 0B · 0a | 4.551 µs · 0B · 0a | 233.1 ns · 0B · 0a | 19.3× | 185.1 ns · 8B · 1a | 2.069 ns · 0B · 0a | 33.27 µs · 94208B · 513a | 6.067 µs · 3999B · 15a | 20.77 µs · 2080B · 238a | 13.07 µs · 2496B · 246a | — | — |
| xorshift-i64 | 73.98 µs · 18424B · 2046a | 73.7 µs · 18424B · 2046a | 1.158 µs · 18424B · 2046a | 63.9× | — | 355.6 ns · 0B · 0a | 76.94 µs · 107608B · 2188a | — | 699.3 µs · 447265B · 12736a | 290.3 µs · 199937B · 7772a | — | 67.73 µs · 13545B · 1317a |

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
