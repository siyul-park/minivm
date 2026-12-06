# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.535 µs · 0B · 0a | 8.526 µs · 0B · 0a | 5.243 µs · 0B · 0a | 1.63× | — | 2.367 µs · 1024B · 128a | 43.68 µs · 96288B · 388a | 19.61 µs · 14376B · 256a | 70.95 µs · 78016B · 770a | 14.39 µs · 5712B · 266a | — | 30.81 µs · 2308B · 276a |
| any-add-fused | 5.937 ms · 0B · 0a | 5.866 ms · 0B · 0a | 144.7 µs · 0B · 0a | 41× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.45 ms · 1600963B · 200021a |
| any-add-split | 8.408 ms · 0B · 0a | 5.911 ms · 0B · 0a | 145.5 µs · 0B · 0a | 57.8× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.44 ms · 1600925B · 200021a |
| binary-trees | 1.769 ms · 768B · 8a | 1.76 ms · 768B · 8a | 612.5 µs · 768B · 8a | 2.89× | — | 292.1 µs · 201936B · 8414a | 3.873 ms · 1468184B · 62877a | 10.42 ms · 6995675B · 92703a | 8.999 ms · 5198694B · 69052a | 27.61 ms · 19457601B · 280714a | — | 28.59 ms · 15128170B · 446106a |
| branch-tree | 992.1 ns · 0B · 0a | 17.33 ns · 0B · 0a | 104.6 ns · 0B · 0a | 9.48× | 625.6 ns · 16B · 1a | 160.3 ns · 0B · 0a | 46.01 µs · 95384B · 660a | 15.15 µs · 2464B · 9a | 26.3 µs · 1992B · 196a | 24.27 µs · 2168B · 203a | — | 20.66 µs · 1640B · 219a |
| checked-sum | 5.414 ms · 0B · 0a | 5.014 ms · 0B · 0a | 238.6 µs · 0B · 0a | 22.7× | — | 87.97 µs · 0B · 0a | 15.53 ms · 4090050B · 499991a | — | 31.14 ms · 4780622B · 597520a | 17.22 ms · 3982814B · 497781a | — | 16.05 ms · 1600969B · 200022a |
| closure-counter | 5.316 µs · 64B · 2a | 5.317 µs · 64B · 2a | 907.6 ns · 64B · 2a | 5.86× | — | 40.45 ns · 0B · 0a | 41.15 µs · 92272B · 261a | 13.07 µs · 151B · 3a | 18.93 µs · 1264B · 13a | 80.27 µs · 58312B · 659a | — | 89.01 µs · 35628B · 922a |
| coroutine-gen | 56.04 µs · 224B · 3a | 56.08 µs · 224B · 3a | 55.89 µs · 224B · 3a | 1× | — | 42.29 µs · 208B · 7a | — | 334.2 µs · 149936B · 649a | 599.9 µs · 330649B · 6719a | 200.4 µs · 91800B · 3646a | — | — |
| fannkuch | 672.1 µs · 34608B · 1442a | 638.5 µs · 34608B · 1442a | 181.2 µs · 34608B · 1442a | 3.71× | — | 35.77 µs · 17280B · 720a | 2.011 ms · 456578B · 25621a | 1.55 ms · 443136B · 1460a | 19.4 ms · 14005340B · 164946a | 3.349 ms · 1367681B · 16944a | — | 4.751 ms · 2501436B · 88439a |
| fnv1a64 | 119.7 µs · 16400B · 2049a | 119.5 µs · 16400B · 2049a | 1.141 µs · 16400B · 2049a | 105× | — | 902.4 ns · 0B · 0a | 162.3 µs · 120808B · 3838a | — | 1.462 ms · 608255B · 18475a | 387.6 µs · 162921B · 7429a | — | 153.5 µs · 17282B · 2074a |
| host-call | 78.22 µs · 0B · 0a | 78.2 µs · 0B · 0a | 78.28 µs · 0B · 0a | 0.999× | — | 3.312 µs · 0B · 0a | 180.5 µs · 139264B · 3073a | 130.6 µs · 22536B · 1079a | 791.4 µs · 158048B · 14585a | 106.4 µs · 14920B · 1799a | — | 574.5 µs · 340639B · 9231a |
| i64-wide-fib | 27.52 ms · 2913456B · 364178a | 20.82 ms · 1942304B · 242785a | 679.2 µs · 16B · 1a | 40.5× | — | 239.2 µs · 0B · 0a | 23.48 µs · 90520B · 52a | — | 157.5 ms · 64193312B · 1942306a | 346.9 ms · 253472960B · 4248842a | — | 130.3 ms · 98686602B · 2138708a |
| indirect-recursive-fib | 1.008 ms · 0B · 0a | 1.005 ms · 0B · 0a | 60.49 µs · 0B · 0a | 16.7× | 99.07 µs · 8B · 1a | 34.77 µs · 0B · 0a | 2.075 ms · 319345B · 28655a | 1.961 ms · 704B · 2a | 2.468 ms · 4680B · 39a | 11.56 ms · 10158188B · 109494a | — | 24.42 ms · 13061324B · 394061a |
| iterative-fib | 942 ns · 0B · 0a | 928.4 ns · 0B · 0a | 93.05 ns · 0B · 0a | 10.1× | 84.5 ns · 8B · 1a | 12.47 ns · 0B · 0a | 25.34 µs · 90592B · 61a | 1.156 µs · 160B · 0a | 4.249 µs · 368B · 20a | 6.137 µs · 2448B · 88a | — | 6.197 µs · 944B · 81a |
| mandelbrot | 237.4 µs · 0B · 0a | 196.5 µs · 0B · 0a | 11.19 µs · 0B · 0a | 21.2× | — | 6.327 µs · 0B · 0a | 961.5 µs · 292345B · 25008a | 491.4 µs · 169408B · 661a | 8.19 ms · 5558655B · 104191a | 1.493 ms · 324978B · 23643a | — | 1.543 ms · 365398B · 22513a |
| map-churn | 2.614 ms · 786608B · 49a | 2.596 ms · 786608B · 49a | 688.4 µs · 786608B · 49a | 3.8× | — | 690.1 µs · 19024B · 5a | — | 11.58 ms · 7213799B · 6563a | 15.57 ms · 2369297B · 176707a | — | — | 51.71 ms · 24395141B · 725811a |
| map-iter | 3.281 ms · 252624B · 24677a | 3.263 ms · 252624B · 24677a | 3.228 ms · 252624B · 24677a | 1.02× | — | 538 µs · 19024B · 5a | — | 12.34 ms · 6177856B · 26325a | 23.15 ms · 13957105B · 201529a | — | — | 6.092 ms · 972939B · 93724a |
| map-ops | 64.52 µs · 12976B · 4a | 64.74 µs · 12976B · 4a | 12.22 µs · 12976B · 4a | 5.28× | — | 11.21 µs · 4904B · 3a | — | 280.8 µs · 114327B · 198a | 385 µs · 66728B · 4078a | — | — | 1.129 ms · 501519B · 15813a |
| map-string | 6.657 ms · 174184B · 9244a | 6.682 ms · 174184B · 9244a | 2.025 ms · 663168B · 13484a | 3.29× | — | 1.117 ms · 52632B · 2112a | 8.17 ms · 1463606B · 126292a | 9.463 ms · 967150B · 9917a | 16.32 ms · 590599B · 59508a | 8.75 ms · 1037330B · 80210a | — | 9.435 ms · 1281219B · 94104a |
| mat-mul | 332.1 µs · 6216B · 6a | 335.5 µs · 6216B · 6a | 9.016 µs · 6216B · 6a | 36.8× | — | 5.788 µs · 6144B · 3a | 1.36 ms · 431714B · 34871a | 670.1 µs · 143168B · 478a | 1.211 ms · 61305B · 537a | 1.452 ms · 90712B · 9350a | — | 920.9 µs · 36612B · 6036a |
| n-body | 511.6 µs · 504B · 14a | 431.2 µs · 504B · 14a | 18.3 µs · 504B · 14a | 27.9× | — | 7.356 µs · 0B · 0a | 1.5 ms · 386897B · 35892a | 1.231 ms · 258913B · 2002a | 3.289 ms · 658436B · 81545a | 2.407 ms · 382714B · 34975a | — | 1.798 ms · 445462B · 20669a |
| n-queens | 289.9 µs · 120B · 6a | 333.2 µs · 120B · 6a | 31.22 µs · 120B · 6a | 9.29× | — | 6.013 µs · 0B · 0a | 952.6 µs · 234864B · 17784a | 572 µs · 14423B · 63a | 1.095 ms · 7424B · 35a | 1.431 ms · 410346B · 5147a | — | 2.022 ms · 766002B · 33371a |
| naive-checksum | 194.3 µs · 0B · 0a | 111.1 µs · 0B · 0a | 8.741 µs · 0B · 0a | 22.2× | — | 2.759 µs · 0B · 0a | 613.2 µs · 235753B · 18206a | 481.9 µs · 174768B · 682a | 862.3 µs · 155641B · 19402a | 768.4 µs · 163816B · 20409a | — | 311 µs · 8977B · 2071a |
| permutation-flips | 106.7 µs · 7680B · 128a | 106.7 µs · 7680B · 128a | 15.98 µs · 7680B · 128a | 6.68× | — | 1.865 ns · 0B · 0a | 577.7 µs · 292857B · 9856a | 237 µs · 78808B · 451a | 527.4 µs · 122504B · 765a | 489 µs · 111976B · 2368a | — | 995.3 ns · 528B · 13a |
| recursive-fib-20 | 619.5 µs · 0B · 0a | 617.3 µs · 0B · 0a | 47.19 µs · 0B · 0a | 13.1× | 42.73 µs · 8B · 1a | 21.56 µs · 0B · 0a | 1.92 ms · 319345B · 28655a | 2.189 ms · 704B · 2a | 2.97 ms · 4680B · 39a | 11.77 ms · 9807922B · 109494a | — | 10.63 ms · 8302697B · 192848a |
| recursive-fib-35 | 897.4 ms · 0B · 0a | 840.3 ms · 0B · 0a | 64.36 ms · 0B · 0a | 13.9× | 58.23 ms · 8B · 1a | 29.19 ms · 0B · 0a | 2.58 s · 312797344B · 39088168a | 2.971 s · 971008B · 3793a | 4.044 s · 375360B · 46373a | 16.05 s · 13378018848B · 149349996a | — | — |
| sieve | 15.87 µs · 1048B · 2a | 15.81 µs · 1048B · 2a | 986.5 ns · 1048B · 2a | 16.1× | 1.034 µs · 8B · 1a | 372.1 ns · 0B · 0a | 141.8 µs · 122504B · 1611a | 51.25 µs · 18416B · 44a | 83.72 µs · 1872B · 25a | 77.08 µs · 5704B · 30a | — | 81.53 µs · 4368B · 795a |
| sort-stress | 392 µs · 5136B · 512a | 378.3 µs · 5136B · 512a | 12.75 µs · 5136B · 512a | 30.7× | — | 5.437 µs · 1024B · 2a | 1.287 ms · 270945B · 19965a | 854.3 µs · 36567B · 365a | 1.8 ms · 49104B · 3621a | 1.773 ms · 23448B · 2034a | — | 927.3 µs · 17473B · 1708a |
| spectral-norm | 444.5 µs · 648B · 6a | 360.1 µs · 648B · 6a | 8.532 µs · 648B · 6a | 52.1× | — | 7.092 µs · 576B · 3a | 2.087 ms · 571371B · 54822a | 1.085 ms · 234784B · 925a | 2.472 ms · 275337B · 33729a | 4.695 ms · 2457134B · 52718a | — | 4.178 ms · 2448000B · 74233a |
| string-build | 623.3 µs · 85408B · 4107a | 607.2 µs · 85408B · 4107a | 532 µs · 85408B · 4107a | 1.17× | — | 410.7 µs · 855889B · 5001a | 2.466 ms · 2211272B · 36101a | 2.342 ms · 1078109B · 13859a | 3.213 ms · 1147382B · 26883a | 2.499 ms · 1326242B · 24469a | — | 3.152 ms · 2372775B · 41432a |
| string-compare | 1.033 ms · 21136B · 1284a | 1.031 ms · 21136B · 1284a | 204.3 µs · 21136B · 1284a | 5.06× | — | 66.85 µs · 9632B · 1585a | 1.682 ms · 296281B · 20528a | 1.139 ms · 59712B · 3431a | 2.32 ms · 50744B · 3848a | 1.831 ms · 209521B · 5520a | — | 2.378 ms · 503616B · 31846a |
| struct-tree-walk | 264 µs · 768B · 8a | 263.7 µs · 768B · 8a | 110.7 µs · 768B · 8a | 2.39× | — | 1.869 ns · 0B · 0a | 664 µs · 458379B · 5114a | 1.369 ms · 818511B · 11253a | 1.092 ms · 558960B · 6149a | 3.495 ms · 2570663B · 34797a | — | 1.242 µs · 600B · 17a |
| tail-ping-pong | 22.04 µs · 0B · 0a | 22.06 µs · 0B · 0a | 468.9 ns · 0B · 0a | 47× | — | 891.1 ns · 0B · 0a | 109.9 µs · 106112B · 2001a | 36.16 µs · 21856B · 85a | 112.4 µs · 13984B · 1726a | 117.5 µs · 14280B · 1731a | — | 560.2 µs · 348834B · 9016a |
| tail-sum | 22.06 µs · 0B · 0a | 21.99 µs · 0B · 0a | 671.7 ns · 0B · 0a | 32.8× | — | 302.6 ns · 0B · 0a | 121 µs · 106113B · 2001a | 35.75 µs · 21856B · 85a | 111.8 µs · 13984B · 1726a | 117.9 µs · 14280B · 1731a | — | 84.64 µs · 4608B · 1017a |
| typed-array-sum | 5.96 µs · 0B · 0a | 5.926 µs · 0B · 0a | 270.4 ns · 0B · 0a | 22× | 265.5 ns · 8B · 1a | 1.864 ns · 0B · 0a | 45.46 µs · 94208B · 513a | 8.388 µs · 4000B · 15a | 27.54 µs · 2080B · 238a | 17.37 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108.9 µs · 18424B · 2046a | 109.3 µs · 18424B · 2046a | 1.369 µs · 18424B · 2046a | 79.5× | — | 356.1 ns · 0B · 0a | 105.5 µs · 107608B · 2188a | — | 985.2 µs · 447253B · 12735a | 437.3 µs · 199937B · 7772a | — | 102 µs · 13545B · 1317a |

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
