# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.782 µs · 0B · 0a | 8.812 µs · 0B · 0a | 5.322 µs · 0B · 0a | 1.65× | — | 2.175 µs · 1024B · 128a | 38.04 µs · 96288B · 388a | 17.46 µs · 14376B · 256a | 72.26 µs · 78016B · 770a | 14.53 µs · 5712B · 266a | — | 30.97 µs · 2308B · 276a |
| any-add-fused | 5.938 ms · 0B · 0a | 5.885 ms · 0B · 0a | 144.7 µs · 0B · 0a | 41× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.51 ms · 1600975B · 200021a |
| any-add-split | 8.331 ms · 0B · 0a | 5.92 ms · 0B · 0a | 145.4 µs · 0B · 0a | 57.3× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.46 ms · 1600943B · 200021a |
| binary-trees | 1.785 ms · 768B · 8a | 1.787 ms · 768B · 8a | 609.8 µs · 768B · 8a | 2.93× | — | 297.6 µs · 201936B · 8414a | 3.904 ms · 1468183B · 62877a | 10.78 ms · 6995669B · 92703a | 9.077 ms · 5198708B · 69052a | 27.94 ms · 19457593B · 280714a | — | 28.91 ms · 15128173B · 446106a |
| branch-tree | 1.032 µs · 0B · 0a | 16.66 ns · 0B · 0a | 104 ns · 0B · 0a | 9.92× | 627 ns · 16B · 1a | 160.5 ns · 0B · 0a | 46.82 µs · 95384B · 660a | 15.21 µs · 2464B · 9a | 26.84 µs · 1992B · 196a | 24.25 µs · 2168B · 203a | — | 20.55 µs · 1640B · 219a |
| checked-sum | 5.41 ms · 0B · 0a | 5.03 ms · 0B · 0a | 238.7 µs · 0B · 0a | 22.7× | — | 87.96 µs · 0B · 0a | 15.37 ms · 4090054B · 499991a | — | 31.1 ms · 4780619B · 597520a | 17.45 ms · 3982812B · 497781a | — | 16.2 ms · 1601024B · 200022a |
| closure-counter | 5.316 µs · 64B · 2a | 5.311 µs · 64B · 2a | 920.8 ns · 64B · 2a | 5.77× | — | 40.1 ns · 0B · 0a | 43.13 µs · 92272B · 261a | 13.06 µs · 151B · 3a | 19.34 µs · 1264B · 13a | 81.2 µs · 58312B · 659a | — | 88.44 µs · 35628B · 922a |
| coroutine-gen | 56.18 µs · 240B · 3a | 56.19 µs · 240B · 3a | 56.32 µs · 240B · 3a | 0.997× | — | 43.32 µs · 208B · 7a | — | 333.1 µs · 149936B · 649a | 614.6 µs · 330650B · 6719a | 202 µs · 91800B · 3646a | — | — |
| fannkuch | 671.9 µs · 34608B · 1442a | 638.8 µs · 34608B · 1442a | 182.8 µs · 34608B · 1442a | 3.68× | — | 35.57 µs · 17280B · 720a | 1.978 ms · 456578B · 25621a | 1.563 ms · 443136B · 1460a | 20 ms · 14005356B · 164946a | 3.374 ms · 1367680B · 16944a | — | 4.735 ms · 2501430B · 88439a |
| fnv1a64 | 117.6 µs · 16400B · 2049a | 118.5 µs · 16400B · 2049a | 1.144 µs · 16400B · 2049a | 103× | — | 902.4 ns · 0B · 0a | 163.9 µs · 120808B · 3838a | — | 1.502 ms · 608258B · 18475a | 397.7 µs · 162921B · 7429a | — | 154 µs · 17282B · 2074a |
| host-call | 79.51 µs · 0B · 0a | 79.75 µs · 0B · 0a | 79.65 µs · 0B · 0a | 0.998× | — | 3.312 µs · 0B · 0a | 182.8 µs · 139264B · 3073a | 129.9 µs · 22536B · 1079a | 789.9 µs · 158048B · 14585a | 105.5 µs · 14920B · 1799a | — | 558.1 µs · 340637B · 9231a |
| i64-wide-fib | 27.34 ms · 2913456B · 364178a | 20.49 ms · 1942304B · 242785a | 679.5 µs · 16B · 1a | 40.2× | — | 238.8 µs · 0B · 0a | 24.35 µs · 90520B · 52a | — | 162.6 ms · 64193280B · 1942305a | 352.6 ms · 253473088B · 4248844a | — | 123.4 ms · 98686602B · 2138708a |
| indirect-recursive-fib | 1.008 ms · 0B · 0a | 1.007 ms · 0B · 0a | 60.45 µs · 0B · 0a | 16.7× | 100.2 µs · 8B · 1a | 34.79 µs · 0B · 0a | 2.088 ms · 319345B · 28655a | 1.945 ms · 704B · 2a | 2.578 ms · 4680B · 39a | 11.88 ms · 10158189B · 109494a | — | 24.21 ms · 13061288B · 394061a |
| iterative-fib | 940.1 ns · 0B · 0a | 938.5 ns · 0B · 0a | 89.62 ns · 0B · 0a | 10.5× | 84.08 ns · 8B · 1a | 11.91 ns · 0B · 0a | 24.99 µs · 90592B · 61a | 1.155 µs · 159B · 0a | 4.269 µs · 368B · 20a | 5.985 µs · 2448B · 88a | — | 6.21 µs · 944B · 81a |
| mandelbrot | 236.4 µs · 0B · 0a | 197.6 µs · 0B · 0a | 11.27 µs · 0B · 0a | 21× | — | 6.349 µs · 0B · 0a | 938.5 µs · 292345B · 25008a | 490.4 µs · 169408B · 661a | 8.318 ms · 5558652B · 104191a | 1.458 ms · 324979B · 23643a | — | 1.529 ms · 365401B · 22513a |
| map-churn | 2.649 ms · 786608B · 49a | 2.589 ms · 786608B · 49a | 695 µs · 786608B · 49a | 3.81× | — | 687.1 µs · 19024B · 5a | — | 11.54 ms · 7213825B · 6564a | 15.48 ms · 2369298B · 176707a | — | — | 51.16 ms · 24395189B · 725811a |
| map-items | 2.495 ms · 163232B · 4228a | 2.515 ms · 163232B · 4228a | 844.6 µs · 169984B · 4580a | 2.95× | — | 355.4 µs · 57584B · 929a | 7.069 ms · 4080468B · 69972a | — | 107.3 ms · 82247101B · 954374a | 7.599 ms · 3412860B · 134877a | — | 7.28 ms · 1747209B · 139270a |
| map-iter | 1.909 ms · 58320B · 101a | 1.896 ms · 58320B · 101a | 284.5 µs · 58320B · 101a | 6.71× | — | 537.5 µs · 19024B · 5a | — | 12.95 ms · 6177881B · 26325a | 23.7 ms · 13957107B · 201529a | — | — | 6.012 ms · 972954B · 93724a |
| map-ops | 65.3 µs · 12976B · 4a | 64.92 µs · 12976B · 4a | 12.28 µs · 12976B · 4a | 5.32× | — | 11.33 µs · 4904B · 3a | — | 285.3 µs · 114328B · 198a | 385.8 µs · 66728B · 4078a | — | — | 1.117 ms · 501522B · 15813a |
| map-string | 6.663 ms · 174184B · 9244a | 6.68 ms · 174184B · 9244a | 2.01 ms · 669488B · 13711a | 3.31× | — | 1.117 ms · 52632B · 2112a | 8.252 ms · 1463609B · 126292a | 9.492 ms · 967193B · 9917a | 16.2 ms · 590599B · 59508a | 8.74 ms · 1037317B · 80210a | — | 9.371 ms · 1281241B · 94104a |
| mat-mul | 330 µs · 6216B · 6a | 328.2 µs · 6216B · 6a | 8.971 µs · 6216B · 6a | 36.8× | — | 5.877 µs · 6144B · 3a | 1.361 ms · 431715B · 34871a | 666.5 µs · 143168B · 478a | 1.227 ms · 61304B · 537a | 1.438 ms · 90713B · 9350a | — | 926 µs · 36614B · 6036a |
| n-body | 513.9 µs · 504B · 14a | 431.2 µs · 504B · 14a | 18.22 µs · 504B · 14a | 28.2× | — | 7.344 µs · 0B · 0a | 1.466 ms · 386897B · 35892a | 1.217 ms · 258914B · 2002a | 3.302 ms · 658435B · 81545a | 2.376 ms · 382716B · 34975a | — | 1.744 ms · 445468B · 20669a |
| n-queens | 288.8 µs · 120B · 6a | 333.8 µs · 120B · 6a | 31.21 µs · 120B · 6a | 9.25× | — | 6.045 µs · 0B · 0a | 932.3 µs · 234865B · 17784a | 567.4 µs · 14423B · 63a | 1.116 ms · 7424B · 35a | 1.432 ms · 410346B · 5147a | — | 2.01 ms · 766007B · 33371a |
| naive-checksum | 193.7 µs · 0B · 0a | 112.2 µs · 0B · 0a | 8.706 µs · 0B · 0a | 22.2× | — | 2.76 µs · 0B · 0a | 593 µs · 235753B · 18206a | 480.5 µs · 174768B · 682a | 864.3 µs · 155640B · 19402a | 766 µs · 163816B · 20409a | — | 313.6 µs · 8977B · 2071a |
| permutation-flips | 106.6 µs · 7680B · 128a | 106.7 µs · 7680B · 128a | 15.47 µs · 7680B · 128a | 6.89× | — | 1.869 ns · 0B · 0a | 568 µs · 292858B · 9856a | 236.6 µs · 78808B · 451a | 532.5 µs · 122504B · 765a | 485.9 µs · 111977B · 2368a | — | 1.007 µs · 528B · 13a |
| recursive-fib-20 | 609.2 µs · 0B · 0a | 616.1 µs · 0B · 0a | 47.19 µs · 0B · 0a | 12.9× | 42.74 µs · 8B · 1a | 21.52 µs · 0B · 0a | 1.928 ms · 319345B · 28655a | 2.167 ms · 704B · 2a | 2.986 ms · 4680B · 39a | 12.07 ms · 9807915B · 109494a | — | 10.62 ms · 8302674B · 192847a |
| recursive-fib-35 | 835.3 ms · 0B · 0a | 840.8 ms · 0B · 0a | 63.88 ms · 0B · 0a | 13.1× | 58.22 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.623 s · 312797472B · 39088168a | 3.099 s · 971008B · 3793a | 4.087 s · 375360B · 46373a | 16.29 s · 13378022656B · 149350003a | — | — |
| sieve | 15.65 µs · 1048B · 2a | 15.6 µs · 1048B · 2a | 939.2 ns · 1048B · 2a | 16.7× | 1.035 µs · 8B · 1a | 351.1 ns · 0B · 0a | 142.4 µs · 122504B · 1611a | 50.75 µs · 18416B · 44a | 84.11 µs · 1872B · 25a | 75.75 µs · 5704B · 30a | — | 81.44 µs · 4368B · 795a |
| sort-stress | 394.9 µs · 5136B · 512a | 380.3 µs · 5136B · 512a | 12.61 µs · 5136B · 512a | 31.3× | — | 5.828 µs · 1024B · 2a | 1.271 ms · 270945B · 19965a | 841.8 µs · 36568B · 365a | 1.807 ms · 49104B · 3621a | 1.772 ms · 23448B · 2034a | — | 926.8 µs · 17474B · 1708a |
| spectral-norm | 446.1 µs · 648B · 6a | 352.1 µs · 648B · 6a | 8.394 µs · 648B · 6a | 53.1× | — | 7.046 µs · 576B · 3a | 2.078 ms · 571370B · 54822a | 1.079 ms · 234784B · 925a | 2.483 ms · 275337B · 33729a | 4.717 ms · 2457135B · 52718a | — | 4.171 ms · 2448015B · 74233a |
| string-build | 617.9 µs · 85408B · 4107a | 608.5 µs · 85408B · 4107a | 414.2 µs · 85408B · 4107a | 1.49× | — | 370.4 µs · 855889B · 5001a | 2.458 ms · 2211273B · 36101a | 2.311 ms · 1078113B · 13859a | 3.174 ms · 1147382B · 26883a | 2.5 ms · 1326241B · 24469a | — | 3.123 ms · 2372776B · 41432a |
| string-compare | 1.034 ms · 21136B · 1284a | 1.034 ms · 21136B · 1284a | 203.4 µs · 21136B · 1284a | 5.08× | — | 62.52 µs · 9632B · 1585a | 1.678 ms · 296281B · 20528a | 1.124 ms · 59712B · 3431a | 2.321 ms · 50744B · 3848a | 1.797 ms · 209521B · 5520a | — | 2.366 ms · 503611B · 31846a |
| struct-tree-walk | 266.2 µs · 768B · 8a | 265.4 µs · 768B · 8a | 110.6 µs · 768B · 8a | 2.41× | — | 1.894 ns · 0B · 0a | 660 µs · 458378B · 5114a | 1.402 ms · 818512B · 11253a | 1.096 ms · 558961B · 6149a | 3.549 ms · 2570669B · 34797a | — | 1.202 µs · 600B · 17a |
| tail-ping-pong | 22 µs · 0B · 0a | 22.1 µs · 0B · 0a | 465.9 ns · 0B · 0a | 47.2× | — | 891 ns · 0B · 0a | 108.8 µs · 106112B · 2001a | 35.73 µs · 21855B · 85a | 111.7 µs · 13984B · 1726a | 114 µs · 14280B · 1731a | — | 561.2 µs · 348835B · 9016a |
| tail-sum | 22 µs · 0B · 0a | 22.14 µs · 0B · 0a | 663.1 ns · 0B · 0a | 33.2× | — | 302.1 ns · 0B · 0a | 109.4 µs · 106112B · 2001a | 35.73 µs · 21856B · 85a | 111.7 µs · 13984B · 1726a | 114.6 µs · 14280B · 1731a | — | 84.97 µs · 4608B · 1017a |
| typed-array-sum | 5.962 µs · 0B · 0a | 6.002 µs · 0B · 0a | 272.5 ns · 0B · 0a | 21.9× | 264.7 ns · 8B · 1a | 1.864 ns · 0B · 0a | 45.57 µs · 94208B · 513a | 8.369 µs · 4000B · 15a | 27.21 µs · 2080B · 238a | 17.08 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.3 µs · 18424B · 2046a | 105.8 µs · 18424B · 2046a | 1.338 µs · 18424B · 2046a | 78.7× | — | 360.5 ns · 0B · 0a | 105.5 µs · 107608B · 2188a | — | 996.5 µs · 447252B · 12735a | 431.8 µs · 199937B · 7772a | — | 101.6 µs · 13546B · 1317a |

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
