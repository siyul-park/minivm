# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.265 µs · 0B · 0a | 8.295 µs · 0B · 0a | 5.438 µs · 0B · 0a | 1.52× | — | 2.254 µs · 1024B · 128a | 37.91 µs · 96288B · 388a | 17.95 µs · 14376B · 256a | 72.13 µs · 78016B · 770a | 15.55 µs · 5712B · 266a | — | 31.5 µs · 2308B · 276a |
| any-add-fused | 6.217 ms · 0B · 0a | 6.15 ms · 0B · 0a | 435 µs · 0B · 0a | 14.3× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600964B · 200021a |
| any-add-split | 8.931 ms · 0B · 0a | 6.14 ms · 0B · 0a | 440.4 µs · 0B · 0a | 20.3× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.51 ms · 1600964B · 200021a |
| binary-trees | 1.696 ms · 768B · 8a | 1.698 ms · 768B · 8a | 616.9 µs · 768B · 8a | 2.75× | — | 295.3 µs · 201936B · 8414a | 3.909 ms · 1468185B · 62877a | 10.61 ms · 6995830B · 92703a | 8.971 ms · 5198698B · 69052a | 28.21 ms · 19457590B · 280714a | — | 30.38 ms · 15128189B · 446106a |
| branch-tree | 943.1 ns · 0B · 0a | 19.19 ns · 0B · 0a | 88.03 ns · 0B · 0a | 10.7× | 626.8 ns · 16B · 1a | 160.3 ns · 0B · 0a | 46.61 µs · 95384B · 660a | 15.27 µs · 2464B · 9a | 26.46 µs · 1992B · 196a | 24.05 µs · 2168B · 203a | — | 20.53 µs · 1640B · 219a |
| checked-sum | 5.077 ms · 0B · 0a | 4.675 ms · 0B · 0a | 239 µs · 0B · 0a | 21.2× | — | 87.93 µs · 0B · 0a | 15.29 ms · 4090056B · 499991a | — | 30.77 ms · 4780624B · 597520a | 17.56 ms · 3982825B · 497781a | — | 16.13 ms · 1600969B · 200022a |
| closure-counter | 5.207 µs · 64B · 2a | 5.23 µs · 64B · 2a | 923.6 ns · 64B · 2a | 5.64× | — | 40.11 ns · 0B · 0a | 44 µs · 92272B · 261a | 12.86 µs · 151B · 3a | 19.3 µs · 1264B · 13a | 83.42 µs · 58312B · 659a | — | 88.66 µs · 35629B · 922a |
| coroutine-gen | 57.85 µs · 128B · 2a | 58.04 µs · 128B · 2a | 57.85 µs · 128B · 2a | 1× | — | 42.12 µs · 208B · 7a | — | 332.9 µs · 149936B · 649a | 613.8 µs · 330650B · 6719a | 203.1 µs · 91800B · 3646a | — | — |
| fannkuch | 655.9 µs · 34608B · 1442a | 624.6 µs · 34608B · 1442a | 218.8 µs · 34608B · 1442a | 3× | — | 36.12 µs · 17280B · 720a | 2.024 ms · 456578B · 25621a | 1.558 ms · 443136B · 1460a | 20.3 ms · 14005335B · 164946a | 3.419 ms · 1367678B · 16944a | — | 4.851 ms · 2501439B · 88439a |
| fnv1a64 | 116.7 µs · 16400B · 2049a | 117.7 µs · 16400B · 2049a | 1.158 µs · 16400B · 2049a | 101× | — | 902.7 ns · 0B · 0a | 165.2 µs · 120808B · 3838a | — | 1.474 ms · 608252B · 18475a | 403.8 µs · 162921B · 7429a | — | 155.3 µs · 17282B · 2074a |
| host-call | 452.3 µs · 41752B · 3080a | 468 µs · 41752B · 3080a | 464.3 µs · 41752B · 3080a | 0.974× | — | 3.313 µs · 0B · 0a | 185.2 µs · 139264B · 3073a | 132.5 µs · 22536B · 1079a | 810.4 µs · 158048B · 14585a | 108 µs · 14920B · 1799a | — | 593.4 µs · 340635B · 9231a |
| i64-wide-fib | 26.65 ms · 2913456B · 364178a | 19.9 ms · 1942304B · 242785a | 679.4 µs · 16B · 1a | 39.2× | — | 238.8 µs · 0B · 0a | 23.5 µs · 90520B · 52a | — | 159.7 ms · 64193360B · 1942306a | 350.7 ms · 253472992B · 4248842a | — | 134.4 ms · 98686560B · 2138708a |
| indirect-recursive-fib | 969.8 µs · 0B · 0a | 971.1 µs · 0B · 0a | 60.45 µs · 0B · 0a | 16× | 99.01 µs · 8B · 1a | 34.77 µs · 0B · 0a | 2.117 ms · 319345B · 28655a | 1.945 ms · 704B · 2a | 2.557 ms · 4680B · 39a | 11.72 ms · 10158184B · 109494a | — | 26.26 ms · 13061321B · 394061a |
| iterative-fib | 887 ns · 0B · 0a | 880.4 ns · 0B · 0a | 80.42 ns · 0B · 0a | 11× | 87.68 ns · 8B · 1a | 11.91 ns · 0B · 0a | 23.47 µs · 90592B · 61a | 1.16 µs · 160B · 0a | 4.272 µs · 368B · 20a | 6.146 µs · 2448B · 88a | — | 6.214 µs · 944B · 81a |
| mandelbrot | 227.5 µs · 0B · 0a | 190.2 µs · 0B · 0a | 11.21 µs · 0B · 0a | 20.3× | — | 6.319 µs · 0B · 0a | 981.7 µs · 292345B · 25008a | 488.3 µs · 169408B · 661a | 8.382 ms · 5558659B · 104191a | 1.514 ms · 324978B · 23643a | — | 1.561 ms · 365403B · 22513a |
| map-churn | 2.426 ms · 786608B · 49a | 2.44 ms · 786608B · 49a | 666.7 µs · 786608B · 49a | 3.64× | — | 687.8 µs · 19024B · 5a | — | 11.72 ms · 7213818B · 6563a | 15.93 ms · 2369291B · 176707a | — | — | 56.67 ms · 24395186B · 725811a |
| map-iter | 3.06 ms · 249040B · 24645a | 3.021 ms · 249040B · 24645a | 3.014 ms · 249040B · 24645a | 1.02× | — | 535.1 µs · 19024B · 5a | — | 12.28 ms · 6177866B · 26325a | 23.39 ms · 13957118B · 201529a | — | — | 6.029 ms · 972942B · 93724a |
| map-ops | 60.58 µs · 12976B · 4a | 60.56 µs · 12976B · 4a | 11.58 µs · 12976B · 4a | 5.23× | — | 10.91 µs · 4904B · 3a | — | 279.8 µs · 114327B · 198a | 390.3 µs · 66728B · 4078a | — | — | 1.21 ms · 501519B · 15813a |
| map-string | 6.555 ms · 174184B · 9244a | 6.561 ms · 174184B · 9244a | 2.104 ms · 866584B · 14851a | 3.12× | — | 1.116 ms · 52632B · 2112a | 8.49 ms · 1463604B · 126292a | 9.475 ms · 967133B · 9917a | 16.04 ms · 590606B · 59508a | 8.842 ms · 1037282B · 80209a | — | 9.339 ms · 1281244B · 94104a |
| mat-mul | 313.3 µs · 6216B · 6a | 312.6 µs · 6216B · 6a | 8.717 µs · 6216B · 6a | 35.9× | — | 5.534 µs · 6144B · 3a | 1.365 ms · 431714B · 34871a | 673.9 µs · 143168B · 478a | 1.225 ms · 61304B · 537a | 1.454 ms · 90712B · 9350a | — | 931.4 µs · 36616B · 6036a |
| n-body | 495.4 µs · 504B · 14a | 411.9 µs · 504B · 14a | 18.89 µs · 504B · 14a | 26.2× | — | 7.345 µs · 0B · 0a | 1.516 ms · 386898B · 35892a | 1.236 ms · 258914B · 2002a | 3.376 ms · 658435B · 81545a | 2.445 ms · 382714B · 34975a | — | 1.779 ms · 445458B · 20669a |
| n-queens | 276 µs · 120B · 6a | 317.3 µs · 120B · 6a | 31.74 µs · 120B · 6a | 8.7× | — | 5.997 µs · 0B · 0a | 973.6 µs · 234865B · 17784a | 571.6 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.442 ms · 410346B · 5147a | — | 2.024 ms · 766000B · 33371a |
| naive-checksum | 192 µs · 0B · 0a | 107.6 µs · 0B · 0a | 8.724 µs · 0B · 0a | 22× | — | 2.758 µs · 0B · 0a | 636.3 µs · 235753B · 18206a | 477.9 µs · 174768B · 682a | 908.9 µs · 155640B · 19402a | 804.6 µs · 163817B · 20409a | — | 312.7 µs · 8977B · 2071a |
| permutation-flips | 104.2 µs · 7680B · 128a | 104.5 µs · 7680B · 128a | 17.4 µs · 7680B · 128a | 5.99× | — | 1.87 ns · 0B · 0a | 562.3 µs · 292858B · 9856a | 236.8 µs · 78808B · 451a | 532.1 µs · 122504B · 765a | 501 µs · 111976B · 2368a | — | 1.065 µs · 528B · 13a |
| recursive-fib-20 | 581.1 µs · 0B · 0a | 582.9 µs · 0B · 0a | 47.24 µs · 0B · 0a | 12.3× | 42.77 µs · 8B · 1a | 21.55 µs · 0B · 0a | 1.958 ms · 319345B · 28655a | 2.22 ms · 704B · 2a | 2.972 ms · 4680B · 39a | 11.5 ms · 9807923B · 109494a | — | 11.19 ms · 8302653B · 192847a |
| recursive-fib-35 | 796.8 ms · 0B · 0a | 795.8 ms · 0B · 0a | 63.86 ms · 0B · 0a | 12.5× | 58.24 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.567 s · 312797392B · 39088167a | 2.954 s · 971008B · 3793a | 4.035 s · 375360B · 46373a | 16.1 s · 13378018880B · 149349963a | — | — |
| sieve | 15.29 µs · 1048B · 2a | 15.24 µs · 1048B · 2a | 936.4 ns · 1048B · 2a | 16.3× | 1.031 µs · 8B · 1a | 350.8 ns · 0B · 0a | 140.8 µs · 122504B · 1611a | 51.23 µs · 18416B · 44a | 84.58 µs · 1872B · 25a | 76.41 µs · 5704B · 30a | — | 80.92 µs · 4368B · 795a |
| sort-stress | 390.9 µs · 5136B · 512a | 374.2 µs · 5136B · 512a | 12.82 µs · 5136B · 512a | 30.5× | — | 5.818 µs · 1024B · 2a | 1.267 ms · 270945B · 19965a | 843.9 µs · 36568B · 365a | 1.795 ms · 49104B · 3621a | 1.782 ms · 23448B · 2034a | — | 929.5 µs · 17473B · 1708a |
| spectral-norm | 431.1 µs · 648B · 6a | 347.9 µs · 648B · 6a | 8.487 µs · 648B · 6a | 50.8× | — | 7.04 µs · 576B · 3a | 2.052 ms · 571371B · 54822a | 1.086 ms · 234783B · 925a | 2.47 ms · 275337B · 33729a | 4.733 ms · 2457138B · 52718a | — | 4.194 ms · 2448011B · 74233a |
| string-build | 602.1 µs · 85408B · 4107a | 591.8 µs · 85408B · 4107a | 553.2 µs · 85408B · 4107a | 1.09× | — | 374.9 µs · 855889B · 5001a | 2.473 ms · 2211273B · 36101a | 2.332 ms · 1078109B · 13859a | 3.146 ms · 1147382B · 26883a | 2.497 ms · 1326244B · 24469a | — | 3.121 ms · 2372769B · 41432a |
| string-compare | 995.4 µs · 21136B · 1284a | 994.1 µs · 21136B · 1284a | 222.3 µs · 21136B · 1284a | 4.48× | — | 63.18 µs · 9632B · 1585a | 1.69 ms · 296281B · 20528a | 1.132 ms · 59712B · 3431a | 2.35 ms · 50744B · 3848a | 1.82 ms · 209521B · 5520a | — | 2.394 ms · 503606B · 31846a |
| struct-tree-walk | 255.1 µs · 768B · 8a | 254.7 µs · 768B · 8a | 111.3 µs · 768B · 8a | 2.29× | — | 1.894 ns · 0B · 0a | 675.1 µs · 458379B · 5114a | 1.391 ms · 818513B · 11253a | 1.097 ms · 558960B · 6149a | 3.583 ms · 2570662B · 34797a | — | 1.201 µs · 600B · 17a |
| tail-ping-pong | 21.79 µs · 0B · 0a | 21.68 µs · 0B · 0a | 471.7 ns · 0B · 0a | 46.2× | — | 891.2 ns · 0B · 0a | 110.5 µs · 106112B · 2001a | 36.95 µs · 21855B · 85a | 112.5 µs · 13984B · 1726a | 115.9 µs · 14280B · 1731a | — | 569.9 µs · 348833B · 9016a |
| tail-sum | 21.66 µs · 0B · 0a | 21.67 µs · 0B · 0a | 664.3 ns · 0B · 0a | 32.6× | — | 301.5 ns · 0B · 0a | 109.5 µs · 106112B · 2001a | 36.4 µs · 21855B · 85a | 111.9 µs · 13984B · 1726a | 115.4 µs · 14280B · 1731a | — | 84.56 µs · 4608B · 1017a |
| typed-array-sum | 5.691 µs · 0B · 0a | 5.679 µs · 0B · 0a | 260.5 ns · 0B · 0a | 21.8× | 266.2 ns · 8B · 1a | 1.864 ns · 0B · 0a | 45.34 µs · 94208B · 513a | 8.409 µs · 4000B · 15a | 27.29 µs · 2080B · 238a | 17.33 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.6 µs · 18424B · 2046a | 103.8 µs · 18424B · 2046a | 1.34 µs · 18424B · 2046a | 78.1× | — | 361 ns · 0B · 0a | 105.4 µs · 107608B · 2188a | — | 1.011 ms · 447255B · 12735a | 434.9 µs · 199937B · 7772a | — | 101.3 µs · 13545B · 1317a |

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
