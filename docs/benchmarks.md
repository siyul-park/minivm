# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.607 µs · 0B · 0a | 8.57 µs · 0B · 0a | 5.305 µs · 0B · 0a | 1.62× | — | 2.201 µs · 1024B · 128a | 39.04 µs · 96289B · 388a | 17.62 µs · 14376B · 256a | 73.96 µs · 78016B · 770a | 13.8 µs · 5712B · 266a | — | 30.97 µs · 2308B · 276a |
| any-add-fused | 5.981 ms · 0B · 0a | 5.946 ms · 0B · 0a | 145.5 µs · 0B · 0a | 41.1× | — | 42.88 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600961B · 200021a |
| any-add-split | 8.332 ms · 0B · 0a | 5.968 ms · 0B · 0a | 145.6 µs · 0B · 0a | 57.2× | — | 42.9 µs · 0B · 0a | — | — | — | — | — | 14.6 ms · 1600943B · 200021a |
| async-gather | 225.6 µs · 107608B · 1132a | 224.1 µs · 107608B · 1132a | 228.7 µs · 176384B · 2277a | 0.987× | — | 159.8 µs · 3378B · 66a | — | 2.661 ms · 7219474B · 3249a | 1.557 ms · 777244B · 9707a | 444.3 µs · 186106B · 4529a | — | 399.8 µs · 60319B · 2660a |
| binary-trees | 1.774 ms · 768B · 8a | 1.773 ms · 768B · 8a | 614.5 µs · 768B · 8a | 2.89× | — | 304 µs · 201936B · 8414a | 3.948 ms · 1468184B · 62877a | 10.85 ms · 6995677B · 92703a | 9.207 ms · 5198717B · 69052a | 28.01 ms · 19457611B · 280714a | — | 28.36 ms · 15128185B · 446106a |
| branch-tree | 1.044 µs · 0B · 0a | 17.76 ns · 0B · 0a | 111 ns · 0B · 0a | 9.41× | 631 ns · 16B · 1a | 160.6 ns · 0B · 0a | 50.07 µs · 95384B · 660a | 15.53 µs · 2464B · 9a | 26.71 µs · 1992B · 196a | 24.22 µs · 2168B · 203a | — | 20.84 µs · 1640B · 219a |
| channel-pingpong | 548.1 µs · 133832B · 5156a | 561.3 µs · 133832B · 5156a | 576.6 µs · 133832B · 5156a | 0.951× | — | 189.8 µs · 261B · 3a | — | — | — | — | — | 415.1 µs · 34961B · 3117a |
| checked-sum | 5.334 ms · 0B · 0a | 4.944 ms · 0B · 0a | 239.3 µs · 0B · 0a | 22.3× | — | 88.12 µs · 0B · 0a | 15.12 ms · 4090058B · 499991a | — | 30.96 ms · 4780624B · 597520a | 17.4 ms · 3982824B · 497781a | — | 16.15 ms · 1600990B · 200022a |
| closure-counter | 5.271 µs · 64B · 2a | 5.253 µs · 64B · 2a | 929.1 ns · 64B · 2a | 5.67× | — | 40.17 ns · 0B · 0a | 42.03 µs · 92272B · 261a | 12.8 µs · 152B · 3a | 19.48 µs · 1264B · 13a | 85.39 µs · 58312B · 659a | — | 89.53 µs · 35628B · 922a |
| coroutine-gen | 56.3 µs · 240B · 3a | 56.47 µs · 240B · 3a | 9.672 µs · 240B · 3a | 5.82× | — | 43.14 µs · 208B · 7a | — | 332.1 µs · 149935B · 649a | 619.6 µs · 330650B · 6719a | 204.6 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 152.1 µs · 672B · 6a | 153 µs · 688B · 6a | 48.78 µs · 672B · 6a | 3.12× | — | 88.97 µs · 400B · 13a | — | 761.4 µs · 299928B · 1300a | 3.052 ms · 1822976B · 27767a | 1.217 ms · 772901B · 14463a | — | — |
| fannkuch | 680.4 µs · 34608B · 1442a | 645.3 µs · 34608B · 1442a | 182.4 µs · 34608B · 1442a | 3.73× | — | 36.39 µs · 17280B · 720a | 1.987 ms · 456578B · 25621a | 1.574 ms · 443135B · 1460a | 20.49 ms · 14005353B · 164946a | 3.354 ms · 1367680B · 16944a | — | 4.801 ms · 2501424B · 88439a |
| fnv1a64 | 114.5 µs · 16400B · 2049a | 113.5 µs · 16400B · 2049a | 1.149 µs · 16400B · 2049a | 99.7× | — | 903.8 ns · 0B · 0a | 165.3 µs · 120808B · 3838a | — | 1.39 ms · 608278B · 18475a | 382.8 µs · 162921B · 7429a | — | 156 µs · 17282B · 2074a |
| host-call | 77.92 µs · 0B · 0a | 78.12 µs · 0B · 0a | 78.01 µs · 0B · 0a | 0.999× | — | 3.321 µs · 0B · 0a | 191.2 µs · 139264B · 3073a | 129.5 µs · 22536B · 1079a | 797.3 µs · 158048B · 14585a | 107.3 µs · 14920B · 1799a | — | 559 µs · 340636B · 9231a |
| i64-wide-fib | 26.7 ms · 2913456B · 364178a | 20.22 ms · 1942304B · 242785a | 685.2 µs · 16B · 1a | 39× | — | 239.3 µs · 0B · 0a | 24.28 µs · 90520B · 52a | — | 152.4 ms · 64193280B · 1942305a | 364.3 ms · 253472880B · 4248840a | — | 121.7 ms · 98686554B · 2138708a |
| indirect-recursive-fib | 1.013 ms · 0B · 0a | 1.011 ms · 0B · 0a | 60.63 µs · 0B · 0a | 16.7× | 100.6 µs · 8B · 1a | 35.08 µs · 0B · 0a | 2.115 ms · 319345B · 28655a | 1.956 ms · 703B · 2a | 2.572 ms · 4680B · 39a | 12.34 ms · 10158198B · 109494a | — | 24.7 ms · 13061298B · 394061a |
| iterative-fib | 935.9 ns · 0B · 0a | 928.3 ns · 0B · 0a | 100.6 ns · 0B · 0a | 9.3× | 86.33 ns · 8B · 1a | 11.92 ns · 0B · 0a | 25.44 µs · 90592B · 61a | 1.184 µs · 160B · 0a | 4.317 µs · 368B · 20a | 6.308 µs · 2448B · 88a | — | 6.197 µs · 944B · 81a |
| mandelbrot | 238.7 µs · 0B · 0a | 197.9 µs · 0B · 0a | 11.31 µs · 0B · 0a | 21.1× | — | 6.355 µs · 0B · 0a | 943.4 µs · 292345B · 25008a | 500.2 µs · 169408B · 661a | 8.512 ms · 5558658B · 104191a | 1.489 ms · 324978B · 23643a | — | 1.537 ms · 365401B · 22513a |
| map-churn | 2.533 ms · 786608B · 49a | 2.55 ms · 786608B · 49a | 682 µs · 786608B · 49a | 3.71× | — | 690.5 µs · 19024B · 5a | — | 12.38 ms · 7213810B · 6563a | 15.62 ms · 2369295B · 176707a | — | — | 52.44 ms · 24395117B · 725811a |
| map-items | 2.465 ms · 163232B · 4228a | 2.474 ms · 163232B · 4228a | 837.5 µs · 169984B · 4580a | 2.94× | — | 354.1 µs · 57584B · 929a | 6.755 ms · 4080461B · 69972a | — | 106.3 ms · 82247058B · 954373a | 7.426 ms · 3412836B · 134877a | — | 7.367 ms · 1747180B · 139270a |
| map-iter | 1.845 ms · 58320B · 101a | 1.833 ms · 58320B · 101a | 280.6 µs · 58320B · 101a | 6.57× | — | 537.7 µs · 19024B · 5a | — | 12.64 ms · 6177862B · 26325a | 23.44 ms · 13957142B · 201529a | — | — | 5.975 ms · 972918B · 93724a |
| map-ops | 64.67 µs · 12976B · 4a | 64.93 µs · 12976B · 4a | 12.2 µs · 12976B · 4a | 5.3× | — | 11.16 µs · 4904B · 3a | — | 285.4 µs · 114328B · 198a | 379.8 µs · 66728B · 4078a | — | — | 1.129 ms · 501523B · 15813a |
| map-string | 6.698 ms · 174184B · 9244a | 6.732 ms · 174184B · 9244a | 2.029 ms · 875080B · 15717a | 3.3× | — | 1.12 ms · 52632B · 2112a | 8.192 ms · 1463604B · 126292a | 9.625 ms · 967159B · 9917a | 16.19 ms · 590597B · 59508a | 8.8 ms · 1037305B · 80209a | — | 9.41 ms · 1281233B · 94104a |
| mat-mul | 326.4 µs · 6216B · 6a | 327.2 µs · 6216B · 6a | 9.051 µs · 6216B · 6a | 36.1× | — | 5.775 µs · 6144B · 3a | 1.341 ms · 431715B · 34871a | 685.8 µs · 143168B · 478a | 1.239 ms · 61304B · 537a | 1.445 ms · 90712B · 9350a | — | 926 µs · 36613B · 6036a |
| n-body | 516.8 µs · 504B · 14a | 429.6 µs · 504B · 14a | 18.75 µs · 504B · 14a | 27.6× | — | 7.369 µs · 0B · 0a | 1.466 ms · 386898B · 35892a | 1.224 ms · 258914B · 2002a | 3.27 ms · 658435B · 81545a | 2.413 ms · 382715B · 34975a | — | 1.751 ms · 445463B · 20669a |
| n-queens | 287.8 µs · 120B · 6a | 332 µs · 120B · 6a | 31.36 µs · 120B · 6a | 9.18× | — | 6.02 µs · 0B · 0a | 959.4 µs · 234865B · 17784a | 574.1 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.456 ms · 410345B · 5147a | — | 2.024 ms · 766002B · 33371a |
| naive-checksum | 195.8 µs · 0B · 0a | 112 µs · 0B · 0a | 8.7 µs · 0B · 0a | 22.5× | — | 2.762 µs · 0B · 0a | 621 µs · 235753B · 18206a | 489.6 µs · 174768B · 682a | 866.5 µs · 155641B · 19402a | 782.4 µs · 163817B · 20409a | — | 313.6 µs · 8977B · 2071a |
| parallel-fanout | 2.496 ms · 29680B · 478a | 2.434 ms · 29624B · 476a | 373.3 µs · 29608B · 476a | 6.69× | — | 261.3 µs · 432B · 10a | 39.47 ms · 10262772B · 1271576a | 30.33 ms · 12562176B · 49071a | 53.17 ms · 10460914B · 1307575a | 45.84 ms · 10461924B · 1307592a | — | 10.38 ms · 1056155B · 262413a |
| permutation-flips | 107.2 µs · 7680B · 128a | 107.4 µs · 7680B · 128a | 15.57 µs · 7680B · 128a | 6.88× | — | 1.872 ns · 0B · 0a | 588.9 µs · 292857B · 9856a | 237.4 µs · 78808B · 451a | 535.8 µs · 122504B · 765a | 504.8 µs · 111976B · 2368a | — | 1 µs · 528B · 13a |
| recursive-fib-20 | 617.5 µs · 0B · 0a | 621.3 µs · 0B · 0a | 47.41 µs · 0B · 0a | 13× | 42.83 µs · 8B · 1a | 21.52 µs · 0B · 0a | 1.963 ms · 319346B · 28655a | 2.163 ms · 704B · 2a | 2.976 ms · 4680B · 39a | 12.31 ms · 9807909B · 109494a | — | 10.85 ms · 8302718B · 192848a |
| recursive-fib-35 | 838.1 ms · 0B · 0a | 841.7 ms · 0B · 0a | 64.03 ms · 0B · 0a | 13.1× | 58.32 ms · 8B · 1a | 29.08 ms · 0B · 0a | 2.614 s · 312797408B · 39088167a | 2.948 s · 971008B · 3793a | 4.045 s · 375360B · 46373a | 16.52 s · 13378025648B · 149350027a | — | — |
| sieve | 15.65 µs · 1048B · 2a | 15.64 µs · 1048B · 2a | 955.6 ns · 1048B · 2a | 16.4× | 1.037 µs · 8B · 1a | 351.7 ns · 0B · 0a | 146 µs · 122504B · 1611a | 55.22 µs · 18416B · 44a | 85.4 µs · 1872B · 25a | 77.39 µs · 5704B · 30a | — | 81.59 µs · 4368B · 795a |
| sort-stress | 398.8 µs · 5136B · 512a | 382.5 µs · 5136B · 512a | 12.73 µs · 5136B · 512a | 31.3× | — | 5.907 µs · 1024B · 2a | 1.282 ms · 270945B · 19965a | 864 µs · 36567B · 365a | 1.805 ms · 49104B · 3621a | 1.799 ms · 23448B · 2034a | — | 929.1 µs · 17473B · 1708a |
| spectral-norm | 441.9 µs · 648B · 6a | 359.9 µs · 648B · 6a | 8.463 µs · 648B · 6a | 52.2× | — | 7.074 µs · 576B · 3a | 2.016 ms · 571370B · 54822a | 1.087 ms · 234783B · 925a | 2.469 ms · 275338B · 33729a | 4.784 ms · 2457143B · 52718a | — | 4.137 ms · 2448012B · 74233a |
| string-build | 620.7 µs · 85408B · 4107a | 608.7 µs · 85408B · 4107a | 408.4 µs · 85408B · 4107a | 1.52× | — | 399.3 µs · 855888B · 5001a | 2.571 ms · 2211273B · 36101a | 2.353 ms · 1078111B · 13859a | 3.31 ms · 1147387B · 26883a | 2.615 ms · 1326248B · 24469a | — | 3.129 ms · 2372768B · 41432a |
| string-compare | 1.031 ms · 21136B · 1284a | 1.028 ms · 21136B · 1284a | 205.1 µs · 21136B · 1284a | 5.03× | — | 63.22 µs · 9632B · 1585a | 1.672 ms · 296281B · 20528a | 1.142 ms · 59712B · 3431a | 2.336 ms · 50744B · 3848a | 1.819 ms · 209521B · 5520a | — | 2.391 ms · 503607B · 31846a |
| struct-tree-walk | 264 µs · 768B · 8a | 265.1 µs · 768B · 8a | 111.6 µs · 768B · 8a | 2.36× | — | 1.897 ns · 0B · 0a | 681.4 µs · 458378B · 5114a | 1.394 ms · 818512B · 11253a | 1.107 ms · 558962B · 6149a | 3.618 ms · 2570670B · 34797a | — | 1.171 µs · 600B · 17a |
| tail-ping-pong | 22.25 µs · 0B · 0a | 22.32 µs · 0B · 0a | 466.7 ns · 0B · 0a | 47.7× | — | 893 ns · 0B · 0a | 111 µs · 106112B · 2001a | 37.47 µs · 21856B · 85a | 113.7 µs · 13984B · 1726a | 116.3 µs · 14280B · 1731a | — | 542.5 µs · 348836B · 9016a |
| tail-sum | 22.2 µs · 0B · 0a | 22.23 µs · 0B · 0a | 674.1 ns · 0B · 0a | 32.9× | — | 301.4 ns · 0B · 0a | 119.3 µs · 106112B · 2001a | 37.62 µs · 21856B · 85a | 113.7 µs · 13984B · 1726a | 118.8 µs · 14280B · 1731a | — | 84.64 µs · 4608B · 1017a |
| typed-array-sum | 5.996 µs · 0B · 0a | 6.074 µs · 0B · 0a | 299.5 ns · 0B · 0a | 20× | 267.9 ns · 8B · 1a | 1.868 ns · 0B · 0a | 49.12 µs · 94208B · 513a | 8.869 µs · 3999B · 15a | 27.82 µs · 2080B · 238a | 17.68 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.7 µs · 18424B · 2046a | 106.9 µs · 18424B · 2046a | 1.439 µs · 18424B · 2046a | 74.2× | — | 360.6 ns · 0B · 0a | 111 µs · 107608B · 2188a | — | 1.018 ms · 447267B · 12736a | 454 µs · 199938B · 7772a | — | 102 µs · 13545B · 1317a |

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
