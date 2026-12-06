# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.801 µs · 0B · 0a | 8.773 µs · 0B · 0a | 5.34 µs · 0B · 0a | 1.65× | — | 2.275 µs · 1024B · 128a | 39.02 µs · 96288B · 388a | 17.42 µs · 14375B · 256a | 71.09 µs · 78016B · 770a | 14.57 µs · 5712B · 266a | — | 30.62 µs · 2308B · 276a |
| any-add-fused | 5.933 ms · 0B · 0a | 5.899 ms · 0B · 0a | 145.4 µs · 0B · 0a | 40.8× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.66 ms · 1600980B · 200021a |
| any-add-split | 8.388 ms · 0B · 0a | 5.905 ms · 0B · 0a | 145.7 µs · 0B · 0a | 57.6× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.68 ms · 1600935B · 200021a |
| binary-trees | 1.774 ms · 768B · 8a | 1.776 ms · 768B · 8a | 613.3 µs · 768B · 8a | 2.89× | — | 295.5 µs · 201936B · 8414a | 3.92 ms · 1468183B · 62877a | 10.37 ms · 6995670B · 92703a | 8.968 ms · 5198698B · 69052a | 27.66 ms · 19457596B · 280714a | — | 29.01 ms · 15128161B · 446106a |
| branch-tree | 988.7 ns · 0B · 0a | 17.65 ns · 0B · 0a | 93.54 ns · 0B · 0a | 10.6× | 628.5 ns · 16B · 1a | 160.6 ns · 0B · 0a | 47.36 µs · 95384B · 660a | 15.23 µs · 2464B · 9a | 26.69 µs · 1992B · 196a | 24.3 µs · 2168B · 203a | — | 20.86 µs · 1640B · 219a |
| checked-sum | 5.405 ms · 0B · 0a | 5.025 ms · 0B · 0a | 239 µs · 0B · 0a | 22.6× | — | 88.06 µs · 0B · 0a | 15.71 ms · 4090060B · 499991a | — | 31.4 ms · 4780619B · 597520a | 17.87 ms · 3982826B · 497781a | — | 16.22 ms · 1600991B · 200022a |
| closure-counter | 5.323 µs · 64B · 2a | 5.32 µs · 64B · 2a | 915.1 ns · 64B · 2a | 5.82× | — | 40.35 ns · 0B · 0a | 47.61 µs · 92272B · 261a | 13.05 µs · 151B · 3a | 19.21 µs · 1264B · 13a | 80.36 µs · 58312B · 659a | — | 90.11 µs · 35629B · 922a |
| coroutine-gen | 55.6 µs · 240B · 3a | 55.63 µs · 240B · 3a | 55.64 µs · 240B · 3a | 0.999× | — | 42.35 µs · 208B · 7a | — | 344.7 µs · 149936B · 649a | 607.7 µs · 330649B · 6719a | 203 µs · 91800B · 3646a | — | — |
| fannkuch | 674.7 µs · 34608B · 1442a | 643.3 µs · 34608B · 1442a | 193.9 µs · 34608B · 1442a | 3.48× | — | 36.07 µs · 17280B · 720a | 2.009 ms · 456578B · 25621a | 1.566 ms · 443136B · 1460a | 19.64 ms · 14005346B · 164946a | 3.446 ms · 1367679B · 16944a | — | 4.881 ms · 2501432B · 88439a |
| fnv1a64 | 122.3 µs · 16400B · 2049a | 122.3 µs · 16400B · 2049a | 1.14 µs · 16400B · 2049a | 107× | — | 904.8 ns · 0B · 0a | 167 µs · 120808B · 3838a | — | 1.513 ms · 608256B · 18475a | 405 µs · 162921B · 7429a | — | 156.2 µs · 17282B · 2074a |
| host-call | 81.75 µs · 0B · 0a | 81.8 µs · 0B · 0a | 81.95 µs · 0B · 0a | 0.997× | — | 3.319 µs · 0B · 0a | 184.5 µs · 139264B · 3073a | 134.6 µs · 22536B · 1079a | 814.4 µs · 158048B · 14585a | 108 µs · 14920B · 1799a | — | 599.9 µs · 340637B · 9231a |
| i64-wide-fib | 27.93 ms · 2913456B · 364178a | 21.01 ms · 1942304B · 242785a | 681.2 µs · 16B · 1a | 41× | — | 239.7 µs · 0B · 0a | 23.27 µs · 90520B · 52a | — | 163.3 ms · 64193344B · 1942305a | 349.6 ms · 253473088B · 4248843a | — | 131.2 ms · 98686576B · 2138708a |
| indirect-recursive-fib | 1.018 ms · 0B · 0a | 1.01 ms · 0B · 0a | 60.6 µs · 0B · 0a | 16.8× | 99.17 µs · 8B · 1a | 35.05 µs · 0B · 0a | 2.124 ms · 319345B · 28655a | 1.955 ms · 703B · 2a | 2.554 ms · 4680B · 39a | 11.71 ms · 10158181B · 109494a | — | 24.93 ms · 13061364B · 394062a |
| iterative-fib | 944.8 ns · 0B · 0a | 938.6 ns · 0B · 0a | 94.86 ns · 0B · 0a | 9.96× | 85.81 ns · 8B · 1a | 11.93 ns · 0B · 0a | 23.49 µs · 90592B · 61a | 1.15 µs · 160B · 0a | 4.29 µs · 368B · 20a | 6.139 µs · 2448B · 88a | — | 6.283 µs · 944B · 81a |
| mandelbrot | 237.4 µs · 0B · 0a | 197.8 µs · 0B · 0a | 11.27 µs · 0B · 0a | 21.1× | — | 6.336 µs · 0B · 0a | 971.3 µs · 292345B · 25008a | 483.4 µs · 169408B · 661a | 8.078 ms · 5558666B · 104191a | 1.501 ms · 324978B · 23643a | — | 1.547 ms · 365399B · 22513a |
| map-churn | 2.565 ms · 786608B · 49a | 2.558 ms · 786608B · 49a | 660.6 µs · 786608B · 49a | 3.88× | — | 688.7 µs · 19024B · 5a | — | 11.64 ms · 7213826B · 6564a | 15.9 ms · 2369302B · 176707a | — | — | 53.4 ms · 24395162B · 725811a |
| map-items | 2.514 ms · 163232B · 4228a | 2.514 ms · 163232B · 4228a | 856.8 µs · 169984B · 4580a | 2.93× | — | 354.1 µs · 57584B · 929a | 6.58 ms · 4080467B · 69972a | — | 104.7 ms · 82246962B · 954372a | 7.458 ms · 3412817B · 134876a | — | 7.394 ms · 1747182B · 139270a |
| map-iter | 1.932 ms · 58320B · 101a | 1.933 ms · 58320B · 101a | 280.9 µs · 58320B · 101a | 6.88× | — | 537.4 µs · 19024B · 5a | — | 12.49 ms · 6177856B · 26325a | 23.44 ms · 13957117B · 201529a | — | — | 5.994 ms · 972953B · 93724a |
| map-ops | 64.3 µs · 12976B · 4a | 64.27 µs · 12976B · 4a | 11.62 µs · 12976B · 4a | 5.53× | — | 10.94 µs · 4904B · 3a | — | 281.2 µs · 114328B · 198a | 389.5 µs · 66728B · 4078a | — | — | 1.155 ms · 501521B · 15813a |
| map-string | 6.704 ms · 174184B · 9244a | 6.695 ms · 174184B · 9244a | 2.006 ms · 795192B · 13109a | 3.34× | — | 1.118 ms · 52632B · 2112a | 8.39 ms · 1463606B · 126292a | 9.49 ms · 967167B · 9917a | 16.12 ms · 590606B · 59508a | 8.833 ms · 1037332B · 80210a | — | 9.398 ms · 1281249B · 94104a |
| mat-mul | 330.7 µs · 6216B · 6a | 330 µs · 6216B · 6a | 8.645 µs · 6216B · 6a | 38.2× | — | 5.516 µs · 6144B · 3a | 1.376 ms · 431716B · 34871a | 664.8 µs · 143168B · 478a | 1.213 ms · 61304B · 537a | 1.437 ms · 90713B · 9350a | — | 932.1 µs · 36614B · 6036a |
| n-body | 518.2 µs · 504B · 14a | 429.9 µs · 504B · 14a | 18.07 µs · 504B · 14a | 28.7× | — | 7.356 µs · 0B · 0a | 1.51 ms · 386899B · 35892a | 1.223 ms · 258913B · 2002a | 3.433 ms · 658435B · 81545a | 2.457 ms · 382714B · 34975a | — | 1.763 ms · 445466B · 20669a |
| n-queens | 290.2 µs · 120B · 6a | 334.3 µs · 120B · 6a | 31.16 µs · 120B · 6a | 9.31× | — | 6.023 µs · 0B · 0a | 956.5 µs · 234865B · 17784a | 568.6 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.441 ms · 410346B · 5147a | — | 2.029 ms · 766009B · 33371a |
| naive-checksum | 195.5 µs · 0B · 0a | 112.2 µs · 0B · 0a | 8.717 µs · 0B · 0a | 22.4× | — | 2.762 µs · 0B · 0a | 621.2 µs · 235753B · 18206a | 482.9 µs · 174767B · 682a | 913.4 µs · 155640B · 19402a | 801.5 µs · 163816B · 20409a | — | 313.7 µs · 8977B · 2071a |
| permutation-flips | 106.9 µs · 7680B · 128a | 106.8 µs · 7680B · 128a | 15.88 µs · 7680B · 128a | 6.73× | — | 1.873 ns · 0B · 0a | 597.5 µs · 292857B · 9856a | 237.4 µs · 78808B · 451a | 530.4 µs · 122504B · 765a | 501.5 µs · 111976B · 2368a | — | 1.05 µs · 528B · 13a |
| recursive-fib-20 | 625 µs · 0B · 0a | 617.1 µs · 0B · 0a | 47.4 µs · 0B · 0a | 13.2× | 42.82 µs · 8B · 1a | 21.52 µs · 0B · 0a | 1.959 ms · 319346B · 28655a | 2.189 ms · 704B · 2a | 2.99 ms · 4680B · 39a | 11.91 ms · 9807928B · 109494a | — | 10.95 ms · 8302675B · 192847a |
| recursive-fib-35 | 835.2 ms · 0B · 0a | 840.8 ms · 0B · 0a | 64.03 ms · 0B · 0a | 13× | 58.3 ms · 8B · 1a | 29.05 ms · 0B · 0a | 2.592 s · 312797472B · 39088168a | 2.973 s · 971008B · 3793a | 4.025 s · 375360B · 46373a | 16.21 s · 13378022544B · 149349995a | — | — |
| sieve | 15.61 µs · 1048B · 2a | 15.69 µs · 1048B · 2a | 928.1 ns · 1048B · 2a | 16.8× | 1.033 µs · 8B · 1a | 351.7 ns · 0B · 0a | 140.9 µs · 122504B · 1611a | 50.88 µs · 18415B · 44a | 84.14 µs · 1872B · 25a | 76.5 µs · 5704B · 30a | — | 82.11 µs · 4368B · 795a |
| sort-stress | 396 µs · 5136B · 512a | 382.3 µs · 5136B · 512a | 12.67 µs · 5136B · 512a | 31.3× | — | 5.844 µs · 1024B · 2a | 1.302 ms · 270945B · 19965a | 846.2 µs · 36567B · 365a | 1.806 ms · 49104B · 3621a | 1.778 ms · 23448B · 2034a | — | 933.2 µs · 17474B · 1708a |
| spectral-norm | 449 µs · 648B · 6a | 359.3 µs · 648B · 6a | 8.601 µs · 648B · 6a | 52.2× | — | 7.052 µs · 576B · 3a | 2.1 ms · 571370B · 54822a | 1.087 ms · 234783B · 925a | 2.51 ms · 275337B · 33729a | 4.698 ms · 2457134B · 52718a | — | 4.196 ms · 2448025B · 74233a |
| string-build | 628.6 µs · 85408B · 4107a | 620.7 µs · 85408B · 4107a | 524.8 µs · 85408B · 4107a | 1.2× | — | 367.2 µs · 855889B · 5001a | 2.443 ms · 2211275B · 36101a | 2.331 ms · 1078111B · 13859a | 3.166 ms · 1147382B · 26883a | 2.481 ms · 1326242B · 24469a | — | 3.131 ms · 2372782B · 41432a |
| string-compare | 1.041 ms · 21136B · 1284a | 1.038 ms · 21136B · 1284a | 203.9 µs · 21136B · 1284a | 5.11× | — | 63.2 µs · 9632B · 1585a | 1.682 ms · 296281B · 20528a | 1.136 ms · 59712B · 3431a | 2.341 ms · 50744B · 3848a | 1.828 ms · 209521B · 5520a | — | 2.399 ms · 503615B · 31846a |
| struct-tree-walk | 268.7 µs · 768B · 8a | 268.5 µs · 768B · 8a | 111.6 µs · 768B · 8a | 2.41× | — | 1.896 ns · 0B · 0a | 648.9 µs · 458378B · 5114a | 1.37 ms · 818512B · 11253a | 1.084 ms · 558960B · 6149a | 3.491 ms · 2570661B · 34797a | — | 1.212 µs · 600B · 17a |
| tail-ping-pong | 22.12 µs · 0B · 0a | 22.29 µs · 0B · 0a | 461.4 ns · 0B · 0a | 47.9× | — | 892.5 ns · 0B · 0a | 108.4 µs · 106112B · 2001a | 35.79 µs · 21856B · 85a | 111.9 µs · 13984B · 1726a | 116.6 µs · 14280B · 1731a | — | 570.1 µs · 348834B · 9016a |
| tail-sum | 22.19 µs · 0B · 0a | 22.27 µs · 0B · 0a | 659.7 ns · 0B · 0a | 33.6× | — | 301.9 ns · 0B · 0a | 108.4 µs · 106112B · 2001a | 35.69 µs · 21856B · 85a | 114.2 µs · 13984B · 1726a | 116.6 µs · 14280B · 1731a | — | 84.83 µs · 4608B · 1017a |
| typed-array-sum | 5.986 µs · 0B · 0a | 5.984 µs · 0B · 0a | 271.2 ns · 0B · 0a | 22.1× | 267 ns · 8B · 1a | 1.867 ns · 0B · 0a | 46.57 µs · 94208B · 513a | 8.814 µs · 3999B · 15a | 27.62 µs · 2080B · 238a | 17.37 µs · 2496B · 246a | — | — |
| xorshift-i64 | 111 µs · 18424B · 2046a | 107.4 µs · 18424B · 2046a | 1.322 µs · 18424B · 2046a | 84× | — | 361.1 ns · 0B · 0a | 104.3 µs · 107608B · 2188a | — | 998.9 µs · 447254B · 12735a | 431.2 µs · 199937B · 7772a | — | 101.9 µs · 13546B · 1317a |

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
