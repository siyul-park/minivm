# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.564 µs · 0B · 0a | 8.576 µs · 0B · 0a | 5.247 µs · 0B · 0a | 1.63× | — | 2.251 µs · 1024B · 128a | 35.48 µs · 96288B · 388a | 18.28 µs · 14376B · 256a | 79.72 µs · 78016B · 770a | 15.61 µs · 5712B · 266a | — | 31.03 µs · 2308B · 276a |
| any-add-fused | 5.921 ms · 0B · 0a | 5.909 ms · 0B · 0a | 144.4 µs · 0B · 0a | 41× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.74 ms · 1600971B · 200021a |
| any-add-split | 8.324 ms · 0B · 0a | 5.928 ms · 0B · 0a | 145.6 µs · 0B · 0a | 57.2× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.8 ms · 1600953B · 200021a |
| async-gather | 214.6 µs · 107608B · 1132a | 217 µs · 107608B · 1132a | 221 µs · 181600B · 1655a | 0.971× | — | 169.4 µs · 3381B · 66a | — | 1.759 ms · 7219454B · 3249a | 1.364 ms · 777237B · 9707a | 429.7 µs · 186106B · 4529a | — | 334.8 µs · 60319B · 2660a |
| binary-trees | 1.77 ms · 768B · 8a | 1.755 ms · 768B · 8a | 608.4 µs · 768B · 8a | 2.91× | — | 292.3 µs · 201936B · 8414a | 3.868 ms · 1468185B · 62877a | 10.35 ms · 6995687B · 92703a | 9.042 ms · 5198703B · 69052a | 26.88 ms · 19457593B · 280714a | — | 29.91 ms · 15128166B · 446106a |
| branch-tree | 1.018 µs · 0B · 0a | 22.81 ns · 0B · 0a | 114.2 ns · 0B · 0a | 8.91× | 627.9 ns · 16B · 1a | 160.5 ns · 0B · 0a | 44.7 µs · 95384B · 660a | 15.38 µs · 2464B · 9a | 26.7 µs · 1992B · 196a | 24.4 µs · 2168B · 203a | — | 20.61 µs · 1640B · 219a |
| channel-pingpong | 539 µs · 133832B · 5156a | 543.8 µs · 133832B · 5156a | 568.9 µs · 133832B · 5156a | 0.947× | — | 189.3 µs · 259B · 3a | — | — | — | — | — | 397.2 µs · 34963B · 3117a |
| checked-sum | 5.359 ms · 0B · 0a | 4.959 ms · 0B · 0a | 238.8 µs · 0B · 0a | 22.4× | — | 87.94 µs · 0B · 0a | 16.08 ms · 4090056B · 499991a | — | 32.48 ms · 4780619B · 597520a | 18.82 ms · 3982819B · 497781a | — | 16.24 ms · 1601012B · 200022a |
| closure-counter | 5.22 µs · 64B · 2a | 5.214 µs · 64B · 2a | 939.3 ns · 64B · 2a | 5.56× | — | 40.25 ns · 0B · 0a | 40.51 µs · 92272B · 261a | 13.05 µs · 151B · 3a | 19.23 µs · 1264B · 13a | 80.86 µs · 58312B · 659a | — | 92.17 µs · 35628B · 922a |
| coroutine-gen | 55.99 µs · 240B · 3a | 56.08 µs · 240B · 3a | 9.564 µs · 240B · 3a | 5.85× | — | 43.26 µs · 208B · 7a | — | 322.9 µs · 149936B · 649a | 618.3 µs · 330650B · 6719a | 204.3 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.6 µs · 672B · 6a | 151.7 µs · 688B · 6a | 48.09 µs · 672B · 6a | 3.11× | — | 87.93 µs · 400B · 13a | — | 754.7 µs · 299927B · 1300a | 3.022 ms · 1822980B · 27767a | 1.189 ms · 772902B · 14463a | — | — |
| fannkuch | 681.7 µs · 34608B · 1442a | 647.6 µs · 34608B · 1442a | 191.8 µs · 34608B · 1442a | 3.55× | — | 35.54 µs · 17280B · 720a | 2.038 ms · 456579B · 25621a | 1.579 ms · 443138B · 1460a | 19.3 ms · 14005345B · 164946a | 3.381 ms · 1367679B · 16944a | — | 4.845 ms · 2501426B · 88439a |
| fnv1a64 | 119.2 µs · 16400B · 2049a | 116.6 µs · 16400B · 2049a | 1.141 µs · 16400B · 2049a | 104× | — | 902.6 ns · 0B · 0a | 161.9 µs · 120808B · 3838a | — | 1.507 ms · 608277B · 18475a | 398.3 µs · 162921B · 7429a | — | 156.7 µs · 17282B · 2074a |
| host-call | 77.98 µs · 0B · 0a | 77.88 µs · 0B · 0a | 77.95 µs · 0B · 0a | 1× | — | 3.312 µs · 0B · 0a | 180.4 µs · 139264B · 3073a | 131.8 µs · 22536B · 1079a | 818.7 µs · 158048B · 14585a | 107.8 µs · 14920B · 1799a | — | 587.3 µs · 340635B · 9231a |
| i64-wide-fib | 27.6 ms · 2913456B · 364178a | 20.4 ms · 1942304B · 242785a | 679 µs · 16B · 1a | 40.6× | — | 239.3 µs · 0B · 0a | 21.74 µs · 90520B · 52a | — | 159.8 ms · 64193392B · 1942305a | 345.8 ms · 253473088B · 4248841a | — | 131.9 ms · 98686576B · 2138708a |
| indirect-recursive-fib | 1.014 ms · 0B · 0a | 1.013 ms · 0B · 0a | 60.52 µs · 0B · 0a | 16.8× | 99.16 µs · 8B · 1a | 35.1 µs · 0B · 0a | 2.088 ms · 319345B · 28655a | 1.95 ms · 703B · 2a | 2.538 ms · 4680B · 39a | 11.44 ms · 10158182B · 109494a | — | 25.55 ms · 13061301B · 394061a |
| iterative-fib | 932.8 ns · 0B · 0a | 922.1 ns · 0B · 0a | 99.5 ns · 0B · 0a | 9.37× | 86.22 ns · 8B · 1a | 11.9 ns · 0B · 0a | 23.07 µs · 90592B · 61a | 1.162 µs · 159B · 0a | 4.293 µs · 368B · 20a | 6.175 µs · 2448B · 88a | — | 6.253 µs · 944B · 81a |
| mandelbrot | 236.6 µs · 0B · 0a | 195.8 µs · 0B · 0a | 11.27 µs · 0B · 0a | 21× | — | 6.32 µs · 0B · 0a | 972.7 µs · 292345B · 25008a | 486 µs · 169408B · 661a | 8.278 ms · 5558650B · 104191a | 1.525 ms · 324978B · 23643a | — | 1.556 ms · 365407B · 22513a |
| map-churn | 2.543 ms · 786608B · 49a | 2.535 ms · 786608B · 49a | 670.7 µs · 786608B · 49a | 3.79× | — | 690.4 µs · 19024B · 5a | — | 11.46 ms · 7213841B · 6564a | 15.83 ms · 2369294B · 176707a | — | — | 54.31 ms · 24395149B · 725811a |
| map-items | 2.48 ms · 163232B · 4228a | 2.486 ms · 163232B · 4228a | 844.3 µs · 169984B · 4580a | 2.94× | — | 352.6 µs · 57584B · 929a | 6.443 ms · 4080463B · 69972a | — | 99.78 ms · 82247000B · 954373a | 7.351 ms · 3412928B · 134877a | — | 7.428 ms · 1747196B · 139270a |
| map-iter | 1.823 ms · 58320B · 101a | 1.823 ms · 58320B · 101a | 279.5 µs · 58320B · 101a | 6.52× | — | 537.5 µs · 19024B · 5a | — | 12.25 ms · 6177865B · 26325a | 22.53 ms · 13957142B · 201529a | — | — | 5.997 ms · 972948B · 93724a |
| map-ops | 64.3 µs · 12976B · 4a | 64.29 µs · 12976B · 4a | 11.58 µs · 12976B · 4a | 5.55× | — | 11.07 µs · 4904B · 3a | — | 276.6 µs · 114328B · 198a | 385.6 µs · 66728B · 4078a | — | — | 1.174 ms · 501523B · 15813a |
| map-string | 6.68 ms · 174184B · 9244a | 6.673 ms · 174184B · 9244a | 2.011 ms · 790824B · 15598a | 3.32× | — | 1.116 ms · 52632B · 2112a | 8.266 ms · 1463604B · 126292a | 9.535 ms · 967152B · 9917a | 16.09 ms · 590605B · 59508a | 8.93 ms · 1037374B · 80210a | — | 9.359 ms · 1281216B · 94103a |
| mat-mul | 325.5 µs · 6216B · 6a | 325.3 µs · 6216B · 6a | 8.669 µs · 6216B · 6a | 37.5× | — | 5.495 µs · 6144B · 3a | 1.369 ms · 431714B · 34871a | 674.2 µs · 143168B · 478a | 1.22 ms · 61304B · 537a | 1.474 ms · 90712B · 9350a | — | 927.8 µs · 36613B · 6036a |
| n-body | 513.2 µs · 504B · 14a | 430.2 µs · 504B · 14a | 18.4 µs · 504B · 14a | 27.9× | — | 7.357 µs · 0B · 0a | 1.526 ms · 386898B · 35892a | 1.222 ms · 258913B · 2002a | 3.418 ms · 658435B · 81545a | 2.463 ms · 382715B · 34975a | — | 1.781 ms · 445465B · 20669a |
| n-queens | 287.4 µs · 120B · 6a | 332.6 µs · 120B · 6a | 31.14 µs · 120B · 6a | 9.23× | — | 6.014 µs · 0B · 0a | 970.1 µs · 234865B · 17784a | 571.6 µs · 14423B · 63a | 1.095 ms · 7424B · 35a | 1.455 ms · 410346B · 5147a | — | 2.027 ms · 766007B · 33371a |
| naive-checksum | 195.4 µs · 0B · 0a | 111.6 µs · 0B · 0a | 8.707 µs · 0B · 0a | 22.4× | — | 2.758 µs · 0B · 0a | 624.5 µs · 235753B · 18206a | 478.6 µs · 174768B · 682a | 897.2 µs · 155641B · 19402a | 813.8 µs · 163817B · 20409a | — | 313.2 µs · 8977B · 2071a |
| parallel-fanout | 2.458 ms · 29608B · 476a | 2.42 ms · 29624B · 476a | 380.4 µs · 29608B · 474a | 6.46× | — | 258.3 µs · 432B · 10a | 41.65 ms · 10262770B · 1271576a | 29.81 ms · 12562176B · 49071a | 55.43 ms · 10460909B · 1307575a | 47.86 ms · 10461931B · 1307592a | — | 9.938 ms · 1056104B · 262412a |
| permutation-flips | 107.1 µs · 7680B · 128a | 107.1 µs · 7680B · 128a | 15.75 µs · 7680B · 128a | 6.8× | — | 1.876 ns · 0B · 0a | 561.4 µs · 292857B · 9856a | 235.8 µs · 78808B · 451a | 534.3 µs · 122504B · 765a | 505.1 µs · 111976B · 2368a | — | 1.053 µs · 528B · 13a |
| recursive-fib-20 | 615.7 µs · 0B · 0a | 632.8 µs · 0B · 0a | 47.29 µs · 0B · 0a | 13× | 42.7 µs · 8B · 1a | 21.57 µs · 0B · 0a | 1.948 ms · 319345B · 28655a | 2.233 ms · 704B · 2a | 2.967 ms · 4680B · 39a | 11.64 ms · 9807911B · 109494a | — | 11.24 ms · 8302700B · 192848a |
| recursive-fib-35 | 834.6 ms · 0B · 0a | 844.6 ms · 0B · 0a | 63.93 ms · 0B · 0a | 13.1× | 58.22 ms · 8B · 1a | 29.2 ms · 0B · 0a | 2.622 s · 312797408B · 39088167a | 2.964 s · 971008B · 3793a | 4.034 s · 375376B · 46373a | 15.72 s · 13378011040B · 149349916a | — | — |
| sieve | 15.65 µs · 1048B · 2a | 15.98 µs · 1048B · 2a | 941.7 ns · 1048B · 2a | 16.6× | 1.041 µs · 8B · 1a | 350.9 ns · 0B · 0a | 142.4 µs · 122504B · 1611a | 51.06 µs · 18416B · 44a | 84.11 µs · 1872B · 25a | 77.39 µs · 5704B · 30a | — | 82 µs · 4368B · 795a |
| sort-stress | 397.6 µs · 5136B · 512a | 393.2 µs · 5136B · 512a | 12.84 µs · 5136B · 512a | 31× | — | 5.906 µs · 1024B · 2a | 1.328 ms · 270945B · 19965a | 863 µs · 36567B · 365a | 1.832 ms · 49104B · 3621a | 1.782 ms · 23448B · 2034a | — | 931.5 µs · 17473B · 1708a |
| spectral-norm | 437.1 µs · 648B · 6a | 356.3 µs · 648B · 6a | 8.253 µs · 648B · 6a | 53× | — | 7.099 µs · 576B · 3a | 2.128 ms · 571371B · 54822a | 1.088 ms · 234784B · 925a | 2.5 ms · 275337B · 33729a | 4.726 ms · 2457136B · 52718a | — | 4.178 ms · 2447999B · 74233a |
| string-build | 630.9 µs · 85408B · 4107a | 620.8 µs · 85408B · 4107a | 414.4 µs · 85408B · 4107a | 1.52× | — | 369.2 µs · 855888B · 5001a | 2.419 ms · 2211272B · 36101a | 2.303 ms · 1078110B · 13859a | 3.193 ms · 1147382B · 26883a | 2.538 ms · 1326244B · 24469a | — | 3.131 ms · 2372770B · 41432a |
| string-compare | 1.032 ms · 21136B · 1284a | 1.024 ms · 21136B · 1284a | 205.8 µs · 21136B · 1284a | 5.01× | — | 64.6 µs · 9632B · 1585a | 1.699 ms · 296281B · 20528a | 1.143 ms · 59712B · 3431a | 2.33 ms · 50744B · 3848a | 1.836 ms · 209521B · 5520a | — | 2.41 ms · 503603B · 31846a |
| struct-tree-walk | 263.6 µs · 768B · 8a | 263.9 µs · 768B · 8a | 111 µs · 768B · 8a | 2.37× | — | 1.876 ns · 0B · 0a | 648.6 µs · 458378B · 5114a | 1.333 ms · 818511B · 11253a | 1.08 ms · 558961B · 6149a | 3.377 ms · 2570666B · 34797a | — | 1.241 µs · 600B · 17a |
| tail-ping-pong | 22.19 µs · 0B · 0a | 22.21 µs · 0B · 0a | 461.6 ns · 0B · 0a | 48.1× | — | 891.1 ns · 0B · 0a | 106.7 µs · 106112B · 2001a | 35.83 µs · 21856B · 85a | 110.7 µs · 13984B · 1726a | 120.8 µs · 14280B · 1731a | — | 550.8 µs · 348835B · 9016a |
| tail-sum | 22.19 µs · 0B · 0a | 22.17 µs · 0B · 0a | 660.6 ns · 0B · 0a | 33.6× | — | 300.8 ns · 0B · 0a | 106.3 µs · 106112B · 2001a | 35.68 µs · 21856B · 85a | 111 µs · 13984B · 1726a | 120.9 µs · 14280B · 1731a | — | 84.61 µs · 4608B · 1017a |
| typed-array-sum | 5.891 µs · 0B · 0a | 5.947 µs · 0B · 0a | 283.5 ns · 0B · 0a | 20.8× | 262.1 ns · 8B · 1a | 1.9 ns · 0B · 0a | 43.12 µs · 94208B · 513a | 8.393 µs · 4000B · 15a | 27.36 µs · 2080B · 238a | 17.58 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.3 µs · 18424B · 2046a | 108.1 µs · 18424B · 2046a | 1.342 µs · 18424B · 2046a | 80× | — | 360.1 ns · 0B · 0a | 102.7 µs · 107608B · 2188a | — | 1.019 ms · 447265B · 12736a | 434 µs · 199938B · 7772a | — | 102.8 µs · 13545B · 1317a |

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
