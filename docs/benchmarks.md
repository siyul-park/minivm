# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.241 µs · 0B · 0a | 8.194 µs · 0B · 0a | 5.277 µs · 0B · 0a | 1.56× | — | 2.201 µs · 1024B · 128a | 36.66 µs · 96288B · 388a | 17.03 µs · 14376B · 256a | 69.27 µs · 78016B · 770a | 14.3 µs · 5712B · 266a | — | 30.68 µs · 2308B · 276a |
| binary-trees | 1.713 ms · 768B · 8a | 1.697 ms · 768B · 8a | 611.5 µs · 768B · 8a | 2.8× | — | 296.2 µs · 201936B · 8414a | 3.965 ms · 1468185B · 62877a | 10.47 ms · 6995691B · 92703a | 8.845 ms · 5198702B · 69052a | 27.27 ms · 19457617B · 280714a | — | 29.77 ms · 15128184B · 446106a |
| branch-tree | 1.01 µs · 0B · 0a | 16.53 ns · 0B · 0a | 82.36 ns · 0B · 0a | 12.3× | 625.5 ns · 16B · 1a | 160.4 ns · 0B · 0a | 46.81 µs · 95385B · 660a | 15.36 µs · 2463B · 9a | 27.41 µs · 1992B · 196a | 25.28 µs · 2168B · 203a | — | 20.93 µs · 1640B · 219a |
| checked-sum | 5.126 ms · 0B · 0a | 4.698 ms · 0B · 0a | 239.4 µs · 0B · 0a | 21.4× | — | 87.94 µs · 0B · 0a | 15.85 ms · 4090059B · 499991a | — | 32.18 ms · 4780619B · 597520a | 18.57 ms · 3982813B · 497781a | — | 16.25 ms · 1601001B · 200022a |
| closure-counter | 5.246 µs · 64B · 2a | 5.183 µs · 64B · 2a | 903.6 ns · 64B · 2a | 5.81× | — | 40.88 ns · 0B · 0a | 40.72 µs · 92272B · 261a | 13.04 µs · 151B · 3a | 19.55 µs · 1264B · 13a | 79.51 µs · 58312B · 659a | — | 92.58 µs · 35628B · 922a |
| coroutine-gen | 58.1 µs · 128B · 2a | 58.21 µs · 128B · 2a | 58.12 µs · 128B · 2a | 1× | — | 42.76 µs · 208B · 7a | — | 333.2 µs · 149936B · 649a | 597.3 µs · 330649B · 6719a | 201.9 µs · 91800B · 3646a | — | — |
| fannkuch | 661.9 µs · 34608B · 1442a | 624.3 µs · 34608B · 1442a | 217.6 µs · 34608B · 1442a | 3.04× | — | 36.01 µs · 17280B · 720a | 2.067 ms · 456578B · 25621a | 1.534 ms · 443136B · 1460a | 19.15 ms · 14005336B · 164946a | 3.378 ms · 1367677B · 16944a | — | 4.862 ms · 2501428B · 88439a |
| fnv1a64 | 115.7 µs · 16400B · 2049a | 115.1 µs · 16400B · 2049a | 1.128 µs · 16400B · 2049a | 103× | — | 902.6 ns · 0B · 0a | 161.2 µs · 120808B · 3838a | — | 1.503 ms · 608250B · 18475a | 397.1 µs · 162921B · 7429a | — | 154.4 µs · 17282B · 2074a |
| host-call | 468.3 µs · 41752B · 3080a | 485.7 µs · 41752B · 3080a | 493.6 µs · 41752B · 3080a | 0.949× | — | 3.312 µs · 0B · 0a | 181.2 µs · 139264B · 3073a | 134.4 µs · 22536B · 1079a | 815.4 µs · 158048B · 14585a | 107.5 µs · 14920B · 1799a | — | 592.5 µs · 340634B · 9231a |
| i64-wide-fib | 27.08 ms · 2913456B · 364178a | 20.35 ms · 1942304B · 242785a | 681.5 µs · 16B · 1a | 39.7× | — | 238.9 µs · 0B · 0a | 23.05 µs · 90520B · 52a | — | 156.6 ms · 64193320B · 1942305a | 348.7 ms · 253472880B · 4248841a | — | 131.7 ms · 98686688B · 2138708a |
| indirect-recursive-fib | 975.2 µs · 0B · 0a | 974.2 µs · 0B · 0a | 60.49 µs · 0B · 0a | 16.1× | 99.26 µs · 8B · 1a | 35.12 µs · 0B · 0a | 2.115 ms · 319345B · 28655a | 1.945 ms · 704B · 2a | 2.571 ms · 4680B · 39a | 11.2 ms · 10158205B · 109494a | — | 25.54 ms · 13061352B · 394061a |
| iterative-fib | 886.5 ns · 0B · 0a | 876.8 ns · 0B · 0a | 89.93 ns · 0B · 0a | 9.86× | 84.78 ns · 8B · 1a | 12.41 ns · 0B · 0a | 24.06 µs · 90592B · 61a | 1.147 µs · 159B · 0a | 4.273 µs · 368B · 20a | 6.155 µs · 2448B · 88a | — | 6.174 µs · 944B · 81a |
| mandelbrot | 228.2 µs · 0B · 0a | 190.3 µs · 0B · 0a | 11.27 µs · 0B · 0a | 20.3× | — | 6.322 µs · 0B · 0a | 969 µs · 292345B · 25008a | 476.8 µs · 169408B · 661a | 7.956 ms · 5558654B · 104191a | 1.488 ms · 324978B · 23643a | — | 1.535 ms · 365402B · 22513a |
| map-churn | 2.421 ms · 786608B · 49a | 2.42 ms · 786608B · 49a | 642.7 µs · 786608B · 49a | 3.77× | — | 684.8 µs · 19024B · 5a | — | 11.55 ms · 7213822B · 6564a | 16 ms · 2369300B · 176707a | — | — | 55.54 ms · 24395125B · 725811a |
| map-iter | 3.043 ms · 249040B · 24645a | 3.042 ms · 249040B · 24645a | 2.987 ms · 249040B · 24645a | 1.02× | — | 536.8 µs · 19024B · 5a | — | 12.55 ms · 6177884B · 26325a | 22.37 ms · 13957123B · 201529a | — | — | 5.959 ms · 972951B · 93724a |
| map-ops | 60.67 µs · 12976B · 4a | 60.57 µs · 12976B · 4a | 11.27 µs · 12976B · 4a | 5.38× | — | 10.8 µs · 4904B · 3a | — | 275.8 µs · 114328B · 198a | 388.5 µs · 66728B · 4078a | — | — | 1.212 ms · 501525B · 15813a |
| map-string | 6.509 ms · 174184B · 9244a | 6.503 ms · 174184B · 9244a | 2.105 ms · 734416B · 12734a | 3.09× | — | 1.113 ms · 52632B · 2112a | 8.276 ms · 1463602B · 126292a | 9.428 ms · 967122B · 9917a | 16.16 ms · 590601B · 59508a | 8.836 ms · 1037373B · 80210a | — | 9.306 ms · 1281231B · 94104a |
| mat-mul | 311.3 µs · 6216B · 6a | 310.6 µs · 6216B · 6a | 8.552 µs · 6216B · 6a | 36.4× | — | 5.419 µs · 6144B · 3a | 1.364 ms · 431715B · 34871a | 655.9 µs · 143169B · 478a | 1.218 ms · 61304B · 537a | 1.46 ms · 90713B · 9350a | — | 931.3 µs · 36615B · 6036a |
| n-body | 497.5 µs · 504B · 14a | 414.2 µs · 504B · 14a | 18.84 µs · 504B · 14a | 26.4× | — | 7.355 µs · 0B · 0a | 1.528 ms · 386898B · 35892a | 1.212 ms · 258913B · 2002a | 3.41 ms · 658435B · 81545a | 2.431 ms · 382714B · 34975a | — | 1.742 ms · 445466B · 20669a |
| n-queens | 274 µs · 120B · 6a | 317.1 µs · 120B · 6a | 31.65 µs · 120B · 6a | 8.66× | — | 6.008 µs · 0B · 0a | 968.7 µs · 234865B · 17784a | 567.6 µs · 14423B · 63a | 1.103 ms · 7424B · 35a | 1.442 ms · 410346B · 5147a | — | 2.022 ms · 766001B · 33371a |
| naive-checksum | 189.8 µs · 0B · 0a | 108.4 µs · 0B · 0a | 8.773 µs · 0B · 0a | 21.6× | — | 2.758 µs · 0B · 0a | 618.9 µs · 235753B · 18206a | 471.3 µs · 174768B · 682a | 901.9 µs · 155640B · 19402a | 822.3 µs · 163817B · 20409a | — | 312.7 µs · 8977B · 2071a |
| permutation-flips | 103.8 µs · 7680B · 128a | 103.3 µs · 7680B · 128a | 17.05 µs · 7680B · 128a | 6.09× | — | 1.875 ns · 0B · 0a | 560.8 µs · 292858B · 9856a | 232.9 µs · 78808B · 451a | 527.6 µs · 122504B · 765a | 496.4 µs · 111976B · 2368a | — | 1.053 µs · 528B · 13a |
| recursive-fib-20 | 575.4 µs · 0B · 0a | 581.1 µs · 0B · 0a | 47.25 µs · 0B · 0a | 12.2× | 42.73 µs · 8B · 1a | 21.67 µs · 0B · 0a | 1.976 ms · 319345B · 28655a | 2.214 ms · 704B · 2a | 2.994 ms · 4680B · 39a | 11.15 ms · 9807916B · 109494a | — | 10.84 ms · 8302701B · 192848a |
| recursive-fib-35 | 784.2 ms · 0B · 0a | 789.4 ms · 0B · 0a | 63.98 ms · 0B · 0a | 12.3× | 58.19 ms · 8B · 1a | 29.16 ms · 0B · 0a | 2.661 s · 312797344B · 39088167a | 2.946 s · 971008B · 3793a | 4.072 s · 375376B · 46373a | 15.34 s · 13378016816B · 149349948a | — | — |
| sieve | 15.14 µs · 1048B · 2a | 15.13 µs · 1048B · 2a | 920.2 ns · 1048B · 2a | 16.5× | 1.03 µs · 8B · 1a | 372 ns · 0B · 0a | 137.6 µs · 122504B · 1611a | 50.27 µs · 18416B · 44a | 84.6 µs · 1872B · 25a | 76.39 µs · 5704B · 30a | — | 81.75 µs · 4368B · 795a |
| sort-stress | 389.7 µs · 5136B · 512a | 372.3 µs · 5136B · 512a | 12.72 µs · 5136B · 512a | 30.6× | — | 5.317 µs · 1024B · 2a | 1.304 ms · 270945B · 19965a | 841.9 µs · 36568B · 365a | 1.798 ms · 49104B · 3621a | 1.777 ms · 23448B · 2034a | — | 918.7 µs · 17475B · 1708a |
| spectral-norm | 428.2 µs · 648B · 6a | 342.9 µs · 648B · 6a | 8.32 µs · 648B · 6a | 51.5× | — | 7.058 µs · 576B · 3a | 2.122 ms · 571371B · 54822a | 1.073 ms · 234785B · 925a | 2.567 ms · 275337B · 33729a | 4.57 ms · 2457138B · 52718a | — | 4.34 ms · 2448020B · 74233a |
| string-build | 628.9 µs · 85408B · 4107a | 607.4 µs · 85408B · 4107a | 556.1 µs · 85408B · 4107a | 1.13× | — | 348.6 µs · 855891B · 5001a | 2.398 ms · 2211274B · 36101a | 2.299 ms · 1078110B · 13859a | 3.143 ms · 1147382B · 26883a | 2.463 ms · 1326242B · 24469a | — | 3.072 ms · 2372789B · 41432a |
| string-compare | 1.004 ms · 21136B · 1284a | 1.002 ms · 21136B · 1284a | 221.8 µs · 21136B · 1284a | 4.53× | — | 68.27 µs · 9632B · 1585a | 1.693 ms · 296281B · 20528a | 1.132 ms · 59712B · 3431a | 2.334 ms · 50744B · 3848a | 1.813 ms · 209521B · 5520a | — | 2.388 ms · 503604B · 31846a |
| struct-tree-walk | 256.8 µs · 768B · 8a | 257.2 µs · 768B · 8a | 110.5 µs · 768B · 8a | 2.32× | — | 1.877 ns · 0B · 0a | 632.4 µs · 458378B · 5114a | 1.339 ms · 818512B · 11253a | 1.071 ms · 558960B · 6149a | 3.378 ms · 2570662B · 34797a | — | 1.266 µs · 600B · 17a |
| tail-ping-pong | 21.73 µs · 0B · 0a | 21.63 µs · 0B · 0a | 472.1 ns · 0B · 0a | 46× | — | 890.6 ns · 0B · 0a | 106.5 µs · 106112B · 2001a | 34.62 µs · 21856B · 85a | 114.7 µs · 13984B · 1726a | 117.6 µs · 14280B · 1731a | — | 564.6 µs · 348835B · 9016a |
| tail-sum | 21.76 µs · 0B · 0a | 21.75 µs · 0B · 0a | 671.7 ns · 0B · 0a | 32.4× | — | 302.5 ns · 0B · 0a | 107.4 µs · 106112B · 2001a | 34.68 µs · 21856B · 85a | 114.8 µs · 13984B · 1726a | 117.6 µs · 14280B · 1731a | — | 84.58 µs · 4608B · 1017a |
| typed-array-sum | 5.651 µs · 0B · 0a | 5.677 µs · 0B · 0a | 259.4 ns · 0B · 0a | 21.8× | 264.9 ns · 8B · 1a | 1.89 ns · 0B · 0a | 42.85 µs · 94208B · 513a | 8.118 µs · 4000B · 15a | 27.71 µs · 2080B · 238a | 17.38 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.2 µs · 18424B · 2046a | 106.8 µs · 18424B · 2046a | 1.266 µs · 18424B · 2046a | 83.9× | — | 356 ns · 0B · 0a | 101.5 µs · 107608B · 2188a | — | 981.7 µs · 447254B · 12735a | 434.6 µs · 199938B · 7772a | — | 102.3 µs · 13545B · 1317a |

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
