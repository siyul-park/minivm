# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.19 µs · 0B · 0a | 8.205 µs · 0B · 0a | 5.389 µs · 0B · 0a | 1.52× | — | 2.296 µs · 1024B · 128a | 37.1 µs · 96288B · 388a | 17.27 µs · 14376B · 256a | 70.55 µs · 78017B · 770a | 14.57 µs · 5712B · 266a | — | 31.18 µs · 2308B · 276a |
| binary-trees | 1.653 ms · 768B · 8a | 1.654 ms · 768B · 8a | 558.6 µs · 768B · 8a | 2.96× | — | 337.8 µs · 201937B · 8414a | 4.161 ms · 1468197B · 62877a | 10.53 ms · 6995673B · 92703a | 9.012 ms · 5198705B · 69052a | 27.63 ms · 19457585B · 280714a | — | 30.74 ms · 15128168B · 446106a |
| branch-tree | 1.006 µs · 0B · 0a | 19.26 ns · 0B · 0a | 81.8 ns · 0B · 0a | 12.3× | 624.6 ns · 16B · 1a | 160.6 ns · 0B · 0a | 45.47 µs · 95384B · 660a | 15.2 µs · 2463B · 9a | 26.82 µs · 1992B · 196a | 24.65 µs · 2168B · 203a | — | 20.76 µs · 1640B · 219a |
| closure-counter | 5.137 µs · 64B · 2a | 5.179 µs · 64B · 2a | 920.5 ns · 64B · 2a | 5.58× | — | 40.49 ns · 0B · 0a | 41.59 µs · 92272B · 261a | 13.12 µs · 152B · 3a | 19.37 µs · 1264B · 13a | 80.1 µs · 58312B · 659a | — | 96.15 µs · 35629B · 922a |
| coroutine-gen | 57.85 µs · 128B · 2a | 58.06 µs · 128B · 2a | 58 µs · 128B · 2a | 0.997× | — | 42.6 µs · 208B · 7a | — | 334.5 µs · 149936B · 649a | 603.6 µs · 330649B · 6719a | 202.5 µs · 91800B · 3646a | — | — |
| fannkuch | 662.2 µs · 34608B · 1442a | 642.2 µs · 34608B · 1442a | 223 µs · 34608B · 1442a | 2.97× | — | 35.28 µs · 17280B · 720a | 2.056 ms · 456578B · 25621a | 1.53 ms · 443136B · 1460a | 19.35 ms · 14005360B · 164946a | 3.37 ms · 1367678B · 16944a | — | 4.918 ms · 2501450B · 88439a |
| fnv1a64 | 119 µs · 16400B · 2049a | 118.4 µs · 16400B · 2049a | 1.148 µs · 16400B · 2049a | 104× | — | 902.6 ns · 0B · 0a | 162.2 µs · 120808B · 3838a | — | 1.5 ms · 608260B · 18475a | 407.3 µs · 162921B · 7429a | — | 157 µs · 17282B · 2074a |
| host-call | 467.1 µs · 41752B · 3080a | 481.6 µs · 41752B · 3080a | 477.2 µs · 41752B · 3080a | 0.979× | — | 3.312 µs · 0B · 0a | 179.7 µs · 139264B · 3073a | 132 µs · 22536B · 1079a | 822.3 µs · 158048B · 14585a | 108.5 µs · 14920B · 1799a | — | 597.5 µs · 340638B · 9231a |
| i64-wide-fib | 27.24 ms · 2913456B · 364178a | 20.88 ms · 1942304B · 242785a | 680.1 µs · 16B · 1a | 40.1× | — | 238.5 µs · 0B · 0a | 23.47 µs · 90520B · 52a | — | 159.1 ms · 64193344B · 1942306a | 349.3 ms · 253472448B · 4248839a | — | 136.1 ms · 98686576B · 2138708a |
| indirect-recursive-fib | 973.6 µs · 0B · 0a | 982.7 µs · 0B · 0a | 60.47 µs · 0B · 0a | 16.1× | 99.24 µs · 8B · 1a | 34.84 µs · 0B · 0a | 2.07 ms · 319345B · 28655a | 1.944 ms · 704B · 2a | 2.58 ms · 4680B · 39a | 11.53 ms · 10158185B · 109494a | — | 26.45 ms · 13061310B · 394061a |
| iterative-fib | 884.6 ns · 0B · 0a | 877.8 ns · 0B · 0a | 79.68 ns · 0B · 0a | 11.1× | 84.42 ns · 8B · 1a | 12.41 ns · 0B · 0a | 24.07 µs · 90592B · 61a | 1.153 µs · 160B · 0a | 4.236 µs · 368B · 20a | 6.243 µs · 2448B · 88a | — | 6.259 µs · 944B · 81a |
| mandelbrot | 228.4 µs · 0B · 0a | 190.7 µs · 0B · 0a | 11.27 µs · 0B · 0a | 20.3× | — | 6.324 µs · 0B · 0a | 967.7 µs · 292345B · 25008a | 494.8 µs · 169408B · 661a | 8.138 ms · 5558666B · 104191a | 1.516 ms · 324979B · 23643a | — | 1.574 ms · 365401B · 22513a |
| map-churn | 2.414 ms · 786608B · 49a | 2.416 ms · 786608B · 49a | 618 µs · 786608B · 49a | 3.91× | — | 684.3 µs · 19024B · 5a | — | 11.6 ms · 7213814B · 6563a | 16.36 ms · 2369299B · 176707a | — | — | 56.12 ms · 24395109B · 725811a |
| map-iter | 3.065 ms · 249040B · 24645a | 3.06 ms · 249040B · 24645a | 3.014 ms · 249040B · 24645a | 1.02× | — | 534.9 µs · 19024B · 5a | — | 12.37 ms · 6177856B · 26325a | 22.79 ms · 13957126B · 201529a | — | — | 6.114 ms · 972933B · 93724a |
| map-ops | 60.33 µs · 12976B · 4a | 60.54 µs · 12976B · 4a | 11.35 µs · 12976B · 4a | 5.31× | — | 10.83 µs · 4904B · 3a | — | 280.8 µs · 114327B · 198a | 389.4 µs · 66728B · 4078a | — | — | 1.191 ms · 501519B · 15813a |
| map-string | 6.506 ms · 174184B · 9244a | 6.501 ms · 174184B · 9244a | 2.124 ms · 593656B · 12668a | 3.06× | — | 1.113 ms · 52632B · 2112a | 8.398 ms · 1463607B · 126292a | 9.485 ms · 967109B · 9916a | 16.55 ms · 590607B · 59508a | 8.763 ms · 1037307B · 80209a | — | 9.319 ms · 1281252B · 94104a |
| mat-mul | 313.6 µs · 6216B · 6a | 310.4 µs · 6216B · 6a | 8.778 µs · 6216B · 6a | 35.7× | — | 5.586 µs · 6144B · 3a | 1.379 ms · 431715B · 34871a | 663.8 µs · 143168B · 478a | 1.23 ms · 61304B · 537a | 1.445 ms · 90712B · 9350a | — | 928.6 µs · 36614B · 6036a |
| n-body | 499.7 µs · 504B · 14a | 413.1 µs · 504B · 14a | 18.81 µs · 504B · 14a | 26.6× | — | 7.355 µs · 0B · 0a | 1.513 ms · 386897B · 35892a | 1.205 ms · 258913B · 2002a | 3.437 ms · 658436B · 81545a | 2.494 ms · 382714B · 34975a | — | 1.783 ms · 445466B · 20669a |
| n-queens | 279.3 µs · 120B · 6a | 279.2 µs · 120B · 6a | 31.71 µs · 120B · 6a | 8.81× | — | 6.009 µs · 0B · 0a | 989.1 µs · 234865B · 17784a | 571.9 µs · 14423B · 63a | 1.124 ms · 7424B · 35a | 1.463 ms · 410345B · 5147a | — | 2.038 ms · 765999B · 33371a |
| naive-checksum | 189.6 µs · 0B · 0a | 107.6 µs · 0B · 0a | 8.819 µs · 0B · 0a | 21.5× | — | 2.782 µs · 0B · 0a | 629.9 µs · 235753B · 18206a | 480.8 µs · 174768B · 682a | 907.7 µs · 155641B · 19402a | 821.6 µs · 163817B · 20409a | — | 313.5 µs · 8977B · 2071a |
| permutation-flips | 104.7 µs · 7680B · 128a | 106 µs · 7680B · 128a | 17.58 µs · 7680B · 128a | 5.95× | — | 1.898 ns · 0B · 0a | 567.7 µs · 292857B · 9856a | 234.5 µs · 78808B · 451a | 535 µs · 122504B · 765a | 496.3 µs · 111976B · 2368a | — | 1.026 µs · 528B · 13a |
| recursive-fib-20 | 576.1 µs · 0B · 0a | 582.8 µs · 0B · 0a | 47.14 µs · 0B · 0a | 12.2× | 42.74 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.961 ms · 319345B · 28655a | 2.201 ms · 703B · 2a | 2.973 ms · 4680B · 39a | 11.87 ms · 9807928B · 109494a | — | 11.56 ms · 8302716B · 192848a |
| recursive-fib-35 | 787.5 ms · 0B · 0a | 793.9 ms · 0B · 0a | 63.9 ms · 0B · 0a | 12.3× | 58.22 ms · 8B · 1a | 29.15 ms · 0B · 0a | 2.682 s · 312797808B · 39088170a | 2.954 s · 971008B · 3793a | 4.052 s · 375360B · 46373a | 15.97 s · 13378020640B · 149349988a | — | — |
| sieve | 15.14 µs · 1048B · 2a | 15.16 µs · 1048B · 2a | 933 ns · 1048B · 2a | 16.2× | 1.018 µs · 8B · 1a | 372 ns · 0B · 0a | 141.1 µs · 122504B · 1611a | 50.62 µs · 18416B · 44a | 84.22 µs · 1872B · 25a | 75.91 µs · 5704B · 30a | — | 81.48 µs · 4368B · 795a |
| sort-stress | 388.5 µs · 5136B · 512a | 370.4 µs · 5136B · 512a | 12.81 µs · 5136B · 512a | 30.3× | — | 5.333 µs · 1024B · 2a | 1.26 ms · 270945B · 19965a | 841.6 µs · 36568B · 365a | 1.803 ms · 49104B · 3621a | 1.769 ms · 23448B · 2034a | — | 927.3 µs · 17473B · 1708a |
| spectral-norm | 439.2 µs · 648B · 6a | 342.9 µs · 648B · 6a | 8.302 µs · 648B · 6a | 52.9× | — | 7.066 µs · 576B · 3a | 2.127 ms · 571370B · 54822a | 1.075 ms · 234784B · 925a | 2.513 ms · 275338B · 33729a | 4.686 ms · 2457137B · 52718a | — | 4.352 ms · 2448020B · 74233a |
| string-build | 618.6 µs · 85408B · 4107a | 610 µs · 85408B · 4107a | 483.4 µs · 85408B · 4107a | 1.28× | — | 363.8 µs · 855889B · 5001a | 2.429 ms · 2211274B · 36101a | 2.33 ms · 1078110B · 13859a | 3.149 ms · 1147381B · 26883a | 2.481 ms · 1326244B · 24469a | — | 3.137 ms · 2372786B · 41432a |
| string-compare | 1.002 ms · 21136B · 1284a | 1.003 ms · 21136B · 1284a | 217.9 µs · 21136B · 1284a | 4.6× | — | 64.46 µs · 9632B · 1585a | 1.667 ms · 296281B · 20528a | 1.123 ms · 59712B · 3431a | 2.338 ms · 50744B · 3848a | 1.792 ms · 209521B · 5520a | — | 2.361 ms · 503608B · 31846a |
| struct-tree-walk | 248.7 µs · 768B · 8a | 248.8 µs · 768B · 8a | 103 µs · 768B · 8a | 2.42× | — | 1.9 ns · 0B · 0a | 649.3 µs · 458379B · 5114a | 1.372 ms · 818512B · 11253a | 1.097 ms · 558961B · 6149a | 3.489 ms · 2570665B · 34797a | — | 1.239 µs · 600B · 17a |
| tail-ping-pong | 21.73 µs · 0B · 0a | 21.71 µs · 0B · 0a | 484.4 ns · 0B · 0a | 44.9× | — | 890.8 ns · 0B · 0a | 109 µs · 106112B · 2001a | 35.77 µs · 21856B · 85a | 113.6 µs · 13984B · 1726a | 116.9 µs · 14280B · 1731a | — | 569.9 µs · 348835B · 9016a |
| tail-sum | 21.68 µs · 0B · 0a | 21.77 µs · 0B · 0a | 664.1 ns · 0B · 0a | 32.7× | — | 302.7 ns · 0B · 0a | 109 µs · 106112B · 2001a | 36.03 µs · 21856B · 85a | 113.8 µs · 13984B · 1726a | 117.7 µs · 14280B · 1731a | — | 85.29 µs · 4608B · 1017a |
| typed-array-sum | 5.639 µs · 0B · 0a | 5.583 µs · 0B · 0a | 263.4 ns · 0B · 0a | 21.4× | 265.2 ns · 8B · 1a | 1.877 ns · 0B · 0a | 44.9 µs · 94208B · 513a | 8.392 µs · 4000B · 15a | 27.65 µs · 2080B · 238a | 17.53 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108.3 µs · 18424B · 2046a | 108.3 µs · 18424B · 2046a | 1.367 µs · 18424B · 2046a | 79.2× | — | 357.1 ns · 0B · 0a | 104.5 µs · 107608B · 2188a | — | 1.021 ms · 447254B · 12735a | 436.6 µs · 199937B · 7772a | — | 102.7 µs · 13545B · 1317a |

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
