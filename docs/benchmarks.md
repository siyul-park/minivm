# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.664 µs · 0B · 0a | 8.44 µs · 0B · 0a | 5.402 µs · 0B · 0a | 1.6× | — | 2.238 µs · 1024B · 128a | 37.89 µs · 96288B · 388a | 17.55 µs · 14375B · 256a | 72.07 µs · 78016B · 770a | 14.55 µs · 5712B · 266a | — | 30.98 µs · 2308B · 276a |
| any-add-fused | 5.779 ms · 0B · 0a | 5.765 ms · 0B · 0a | 146.6 µs · 0B · 0a | 39.4× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.51 ms · 1600974B · 200021a |
| any-add-split | 8.128 ms · 0B · 0a | 5.774 ms · 0B · 0a | 146.4 µs · 0B · 0a | 55.5× | — | 42.92 µs · 0B · 0a | — | — | — | — | — | 14.53 ms · 1600994B · 200021a |
| binary-trees | 1.731 ms · 768B · 8a | 1.733 ms · 768B · 8a | 613.9 µs · 768B · 8a | 2.82× | — | 291.7 µs · 201936B · 8414a | 3.802 ms · 1468185B · 62877a | 10.92 ms · 6995676B · 92703a | 10.19 ms · 5198720B · 69052a | 29.19 ms · 19457824B · 280716a | — | 28.39 ms · 15128165B · 446106a |
| branch-tree | 923.3 ns · 0B · 0a | 17.97 ns · 0B · 0a | 92.16 ns · 0B · 0a | 10× | 630.4 ns · 16B · 1a | 160.9 ns · 0B · 0a | 49.2 µs · 95384B · 660a | 15.43 µs · 2464B · 9a | 26.58 µs · 1992B · 196a | 24.51 µs · 2168B · 203a | — | 20.9 µs · 1640B · 219a |
| checked-sum | 5.076 ms · 0B · 0a | 4.7 ms · 0B · 0a | 239.2 µs · 0B · 0a | 21.2× | — | 88.06 µs · 0B · 0a | 15.09 ms · 4090054B · 499991a | — | 30.99 ms · 4780620B · 597520a | 17.33 ms · 3982814B · 497781a | — | 16.2 ms · 1600970B · 200022a |
| closure-counter | 5.217 µs · 64B · 2a | 5.194 µs · 64B · 2a | 940.5 ns · 64B · 2a | 5.55× | — | 40.19 ns · 0B · 0a | 41.12 µs · 92272B · 261a | 13.21 µs · 151B · 3a | 19.31 µs · 1264B · 13a | 80.95 µs · 58312B · 659a | — | 89.29 µs · 35628B · 922a |
| coroutine-gen | 56.41 µs · 128B · 2a | 56.24 µs · 128B · 2a | 56.37 µs · 128B · 2a | 1× | — | 42.2 µs · 208B · 7a | — | 331.4 µs · 149936B · 649a | 606 µs · 330650B · 6719a | 203.7 µs · 91800B · 3646a | — | — |
| fannkuch | 690.4 µs · 34608B · 1442a | 624.7 µs · 34608B · 1442a | 200.8 µs · 34608B · 1442a | 3.44× | — | 35.68 µs · 17280B · 720a | 2.001 ms · 456578B · 25621a | 1.562 ms · 443136B · 1460a | 19.28 ms · 14005339B · 164946a | 3.271 ms · 1367677B · 16944a | — | 4.713 ms · 2501425B · 88439a |
| fnv1a64 | 115.1 µs · 16400B · 2049a | 115.1 µs · 16400B · 2049a | 1.147 µs · 16400B · 2049a | 100× | — | 903.7 ns · 0B · 0a | 163 µs · 120809B · 3838a | — | 1.445 ms · 608256B · 18475a | 377.9 µs · 162921B · 7429a | — | 153.7 µs · 17282B · 2074a |
| host-call | 79.88 µs · 0B · 0a | 79.86 µs · 0B · 0a | 81.19 µs · 0B · 0a | 0.984× | — | 3.316 µs · 0B · 0a | 182 µs · 139264B · 3073a | 128.2 µs · 22536B · 1079a | 774.6 µs · 158048B · 14585a | 106.1 µs · 14920B · 1799a | — | 549.3 µs · 340640B · 9231a |
| i64-wide-fib | 26.69 ms · 2913456B · 364178a | 20.29 ms · 1942304B · 242785a | 682.2 µs · 16B · 1a | 39.1× | — | 239.4 µs · 0B · 0a | 23.75 µs · 90520B · 52a | — | 159.3 ms · 64193472B · 1942306a | 348.1 ms · 253473120B · 4248843a | — | 133.6 ms · 98686549B · 2138708a |
| indirect-recursive-fib | 976.1 µs · 0B · 0a | 1.027 ms · 0B · 0a | 60.59 µs · 0B · 0a | 16.1× | 99.32 µs · 8B · 1a | 35.2 µs · 0B · 0a | 2.093 ms · 319346B · 28655a | 1.949 ms · 703B · 2a | 2.577 ms · 4680B · 39a | 11.58 ms · 10158185B · 109494a | — | 24.32 ms · 13061308B · 394061a |
| iterative-fib | 885 ns · 0B · 0a | 879.8 ns · 0B · 0a | 84.36 ns · 0B · 0a | 10.5× | 85.62 ns · 8B · 1a | 11.92 ns · 0B · 0a | 24.65 µs · 90592B · 61a | 1.16 µs · 160B · 0a | 4.263 µs · 368B · 20a | 6.142 µs · 2448B · 88a | — | 6.179 µs · 944B · 81a |
| mandelbrot | 228.8 µs · 0B · 0a | 192.2 µs · 0B · 0a | 11.28 µs · 0B · 0a | 20.3× | — | 6.325 µs · 0B · 0a | 969.9 µs · 292345B · 25008a | 487.1 µs · 169408B · 661a | 8.307 ms · 5558646B · 104191a | 1.526 ms · 324979B · 23643a | — | 1.538 ms · 365396B · 22513a |
| map-churn | 2.533 ms · 786608B · 49a | 2.581 ms · 786608B · 49a | 706.5 µs · 786608B · 49a | 3.58× | — | 692.1 µs · 19024B · 5a | — | 11.61 ms · 7213814B · 6563a | 15.86 ms · 2369296B · 176707a | — | — | 51.63 ms · 24395189B · 725811a |
| map-iter | 3.062 ms · 249040B · 24645a | 3.061 ms · 249040B · 24645a | 3.011 ms · 249040B · 24645a | 1.02× | — | 540.8 µs · 19024B · 5a | — | 12.78 ms · 6177869B · 26325a | 23.19 ms · 13957105B · 201529a | — | — | 5.989 ms · 972944B · 93724a |
| map-ops | 62.96 µs · 12976B · 4a | 62.16 µs · 12976B · 4a | 11.9 µs · 12976B · 4a | 5.29× | — | 11.29 µs · 4904B · 3a | — | 284.2 µs · 114328B · 198a | 392.4 µs · 66728B · 4078a | — | — | 1.112 ms · 501523B · 15813a |
| map-string | 6.584 ms · 174184B · 9244a | 6.589 ms · 174184B · 9244a | 2.056 ms · 731528B · 13914a | 3.2× | — | 1.126 ms · 52632B · 2112a | 8.317 ms · 1463605B · 126292a | 9.562 ms · 967177B · 9917a | 16.48 ms · 590607B · 59508a | 8.888 ms · 1037324B · 80210a | — | 9.416 ms · 1281250B · 94104a |
| mat-mul | 315.9 µs · 6216B · 6a | 313.7 µs · 6216B · 6a | 8.669 µs · 6216B · 6a | 36.4× | — | 5.731 µs · 6144B · 3a | 1.392 ms · 431715B · 34871a | 675 µs · 143168B · 478a | 1.214 ms · 61304B · 537a | 1.47 ms · 90712B · 9350a | — | 925.8 µs · 36614B · 6036a |
| n-body | 503 µs · 504B · 14a | 418.1 µs · 504B · 14a | 18.89 µs · 504B · 14a | 26.6× | — | 7.357 µs · 0B · 0a | 1.519 ms · 386897B · 35892a | 1.233 ms · 258913B · 2002a | 3.393 ms · 658436B · 81545a | 2.469 ms · 382714B · 34975a | — | 1.758 ms · 445465B · 20669a |
| n-queens | 277.9 µs · 120B · 6a | 320.4 µs · 120B · 6a | 31.37 µs · 120B · 6a | 8.86× | — | 6.004 µs · 0B · 0a | 966.2 µs · 234865B · 17784a | 571.1 µs · 14423B · 63a | 1.103 ms · 7424B · 35a | 1.456 ms · 410345B · 5147a | — | 2.036 ms · 766005B · 33371a |
| naive-checksum | 189.6 µs · 0B · 0a | 108.4 µs · 0B · 0a | 8.751 µs · 0B · 0a | 21.7× | — | 2.762 µs · 0B · 0a | 623.3 µs · 235753B · 18206a | 481.4 µs · 174768B · 682a | 883 µs · 155641B · 19402a | 799 µs · 163817B · 20409a | — | 312.6 µs · 8977B · 2071a |
| permutation-flips | 104.5 µs · 7680B · 128a | 104.5 µs · 7680B · 128a | 16.98 µs · 7680B · 128a | 6.16× | — | 1.867 ns · 0B · 0a | 577.4 µs · 292858B · 9856a | 240.1 µs · 78808B · 451a | 539.6 µs · 122504B · 765a | 503.9 µs · 111976B · 2368a | — | 1.015 µs · 528B · 13a |
| recursive-fib-20 | 602.4 µs · 0B · 0a | 585.1 µs · 0B · 0a | 47.16 µs · 0B · 0a | 12.8× | 42.79 µs · 8B · 1a | 21.59 µs · 0B · 0a | 1.95 ms · 319345B · 28655a | 2.169 ms · 704B · 2a | 2.999 ms · 4680B · 39a | 11.57 ms · 9807909B · 109494a | — | 10.74 ms · 8302677B · 192847a |
| recursive-fib-35 | 786.9 ms · 0B · 0a | 810.1 ms · 0B · 0a | 64.17 ms · 0B · 0a | 12.3× | 58.22 ms · 8B · 1a | 29.14 ms · 0B · 0a | 2.6 s · 312797392B · 39088167a | 3.049 s · 971008B · 3793a | 4.08 s · 375376B · 46373a | 16.22 s · 13378021616B · 149350026a | — | — |
| sieve | 15.23 µs · 1048B · 2a | 16.47 µs · 1048B · 2a | 940.3 ns · 1048B · 2a | 16.2× | 1.034 µs · 8B · 1a | 351.4 ns · 0B · 0a | 143.8 µs · 122504B · 1611a | 52 µs · 18416B · 44a | 84.39 µs · 1872B · 25a | 77.62 µs · 5704B · 30a | — | 81.91 µs · 4368B · 795a |
| sort-stress | 392 µs · 5136B · 512a | 375.6 µs · 5136B · 512a | 12.95 µs · 5136B · 512a | 30.3× | — | 5.916 µs · 1024B · 2a | 1.297 ms · 270945B · 19965a | 860 µs · 36568B · 365a | 1.813 ms · 49104B · 3621a | 1.782 ms · 23448B · 2034a | — | 931.2 µs · 17473B · 1708a |
| spectral-norm | 427.5 µs · 648B · 6a | 345.5 µs · 648B · 6a | 8.36 µs · 648B · 6a | 51.1× | — | 7.061 µs · 576B · 3a | 2.056 ms · 571370B · 54822a | 1.09 ms · 234783B · 925a | 2.484 ms · 275337B · 33729a | 4.699 ms · 2457135B · 52718a | — | 4.139 ms · 2447980B · 74233a |
| string-build | 612.3 µs · 85408B · 4107a | 599 µs · 85408B · 4107a | 431.5 µs · 85408B · 4107a | 1.42× | — | 389.9 µs · 855889B · 5001a | 2.555 ms · 2211276B · 36101a | 2.389 ms · 1078112B · 13859a | 3.256 ms · 1147382B · 26883a | 2.542 ms · 1326244B · 24469a | — | 3.161 ms · 2372781B · 41432a |
| string-compare | 1.002 ms · 21136B · 1284a | 997.3 µs · 21136B · 1284a | 212.7 µs · 21136B · 1284a | 4.71× | — | 62.95 µs · 9632B · 1585a | 1.693 ms · 296282B · 20528a | 1.157 ms · 59712B · 3431a | 2.34 ms · 50744B · 3848a | 1.859 ms · 209521B · 5520a | — | 2.381 ms · 503619B · 31846a |
| struct-tree-walk | 260.5 µs · 768B · 8a | 259.9 µs · 768B · 8a | 112.1 µs · 768B · 8a | 2.32× | — | 1.867 ns · 0B · 0a | 671.8 µs · 458379B · 5114a | 1.348 ms · 818512B · 11253a | 1.099 ms · 558960B · 6149a | 3.491 ms · 2570664B · 34797a | — | 1.183 µs · 600B · 17a |
| tail-ping-pong | 21.58 µs · 0B · 0a | 21.71 µs · 0B · 0a | 482.6 ns · 0B · 0a | 44.7× | — | 892.2 ns · 0B · 0a | 111.9 µs · 106112B · 2001a | 36.06 µs · 21856B · 85a | 110.4 µs · 13984B · 1726a | 118.8 µs · 14280B · 1731a | — | 544.2 µs · 348834B · 9016a |
| tail-sum | 21.61 µs · 0B · 0a | 21.61 µs · 0B · 0a | 693.7 ns · 0B · 0a | 31.2× | — | 301.4 ns · 0B · 0a | 112.3 µs · 106112B · 2001a | 35.79 µs · 21856B · 85a | 111.5 µs · 13984B · 1726a | 118.8 µs · 14280B · 1731a | — | 85.68 µs · 4608B · 1017a |
| typed-array-sum | 5.681 µs · 0B · 0a | 5.671 µs · 0B · 0a | 263.7 ns · 0B · 0a | 21.5× | 268 ns · 8B · 1a | 1.867 ns · 0B · 0a | 45.52 µs · 94208B · 513a | 8.363 µs · 4000B · 15a | 26.95 µs · 2080B · 238a | 17.32 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.7 µs · 18424B · 2046a | 104.3 µs · 18424B · 2046a | 1.37 µs · 18424B · 2046a | 76.5× | — | 361.7 ns · 0B · 0a | 106.6 µs · 107608B · 2188a | — | 999.9 µs · 447252B · 12735a | 435 µs · 199938B · 7772a | — | 101.7 µs · 13545B · 1317a |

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
