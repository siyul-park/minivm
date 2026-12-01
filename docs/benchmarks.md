# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.262 µs · 0B · 0a | 8.28 µs · 0B · 0a | 5.292 µs · 0B · 0a | 1.56× | — | 2.146 µs · 1024B · 128a | 37.25 µs · 96289B · 388a | 16.99 µs · 14376B · 256a | 70.05 µs · 78016B · 770a | 13.96 µs · 5712B · 266a | — | 31.36 µs · 2308B · 276a |
| any-add-fused | 6.214 ms · 0B · 0a | 6.159 ms · 0B · 0a | 435.3 µs · 0B · 0a | 14.3× | — | 42.86 µs · 0B · 0a | — | — | — | — | — | 14.57 ms · 1600977B · 200021a |
| any-add-split | 8.82 ms · 0B · 0a | 8.76 ms · 0B · 0a | 438.6 µs · 0B · 0a | 20.1× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.45 ms · 1600944B · 200021a |
| binary-trees | 1.726 ms · 768B · 8a | 1.721 ms · 768B · 8a | 613.3 µs · 768B · 8a | 2.81× | — | 286.6 µs · 201936B · 8414a | 3.736 ms · 1468183B · 62877a | 10.23 ms · 6995681B · 92703a | 8.823 ms · 5198710B · 69052a | 27.35 ms · 19457582B · 280714a | — | 27.91 ms · 15128169B · 446106a |
| branch-tree | 988.3 ns · 0B · 0a | 18.64 ns · 0B · 0a | 82.6 ns · 0B · 0a | 12× | 628.1 ns · 16B · 1a | 160.7 ns · 0B · 0a | 48.06 µs · 95384B · 660a | 15.39 µs · 2463B · 9a | 26.79 µs · 1992B · 196a | 24.49 µs · 2168B · 203a | — | 20.71 µs · 1640B · 219a |
| checked-sum | 5.09 ms · 0B · 0a | 4.723 ms · 0B · 0a | 238.6 µs · 0B · 0a | 21.3× | — | 87.97 µs · 0B · 0a | 15.11 ms · 4090053B · 499991a | — | 30.92 ms · 4780625B · 597520a | 17.02 ms · 3982814B · 497781a | — | 16.09 ms · 1600979B · 200022a |
| closure-counter | 5.235 µs · 64B · 2a | 5.183 µs · 64B · 2a | 911.1 ns · 64B · 2a | 5.75× | — | 40.13 ns · 0B · 0a | 42.06 µs · 92272B · 261a | 13.09 µs · 152B · 3a | 18.91 µs · 1264B · 13a | 80.77 µs · 58312B · 659a | — | 88.13 µs · 35629B · 922a |
| coroutine-gen | 58.22 µs · 128B · 2a | 58.27 µs · 128B · 2a | 57.96 µs · 128B · 2a | 1× | — | 42.8 µs · 208B · 7a | — | 332.9 µs · 149936B · 649a | 600.4 µs · 330649B · 6719a | 199.4 µs · 91800B · 3646a | — | — |
| fannkuch | 657 µs · 34608B · 1442a | 618.6 µs · 34608B · 1442a | 217.1 µs · 34608B · 1442a | 3.03× | — | 35.56 µs · 17280B · 720a | 1.977 ms · 456578B · 25621a | 1.558 ms · 443136B · 1460a | 19.43 ms · 14005337B · 164946a | 3.327 ms · 1367681B · 16944a | — | 4.658 ms · 2501425B · 88439a |
| fnv1a64 | 114.2 µs · 16400B · 2049a | 113.7 µs · 16400B · 2049a | 1.148 µs · 16400B · 2049a | 99.5× | — | 902.8 ns · 0B · 0a | 160.4 µs · 120808B · 3838a | — | 1.439 ms · 608257B · 18475a | 386.2 µs · 162921B · 7429a | — | 154 µs · 17281B · 2074a |
| host-call | 470.3 µs · 41752B · 3080a | 474.9 µs · 41752B · 3080a | 476.6 µs · 41752B · 3080a | 0.987× | — | 3.313 µs · 0B · 0a | 183.3 µs · 139264B · 3073a | 128.7 µs · 22536B · 1079a | 795.5 µs · 158048B · 14585a | 107 µs · 14920B · 1799a | — | 551.3 µs · 340637B · 9231a |
| i64-wide-fib | 26.46 ms · 2913456B · 364178a | 20.06 ms · 1942304B · 242785a | 681.6 µs · 16B · 1a | 38.8× | — | 239.4 µs · 0B · 0a | 23.52 µs · 90520B · 52a | — | 156.4 ms · 64193432B · 1942306a | 339.2 ms · 253472960B · 4248841a | — | 122.3 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 979.9 µs · 0B · 0a | 973.6 µs · 0B · 0a | 60.48 µs · 0B · 0a | 16.2× | 99.25 µs · 8B · 1a | 34.77 µs · 0B · 0a | 2.048 ms · 319345B · 28655a | 1.948 ms · 703B · 2a | 2.537 ms · 4680B · 39a | 11.13 ms · 10158189B · 109494a | — | 24.17 ms · 13061321B · 394061a |
| iterative-fib | 886.8 ns · 0B · 0a | 875.6 ns · 0B · 0a | 76.28 ns · 0B · 0a | 11.6× | 84.42 ns · 8B · 1a | 11.99 ns · 0B · 0a | 23.61 µs · 90592B · 61a | 1.141 µs · 159B · 0a | 4.215 µs · 368B · 20a | 5.906 µs · 2448B · 88a | — | 6.205 µs · 944B · 81a |
| mandelbrot | 228.6 µs · 0B · 0a | 191.2 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.3× | — | 6.323 µs · 0B · 0a | 929.8 µs · 292345B · 25008a | 479.3 µs · 169408B · 661a | 8.069 ms · 5558650B · 104191a | 1.447 ms · 324978B · 23643a | — | 1.521 ms · 365397B · 22513a |
| map-churn | 2.43 ms · 786608B · 49a | 2.44 ms · 786608B · 49a | 653.2 µs · 786608B · 49a | 3.72× | — | 684.7 µs · 19024B · 5a | — | 11.88 ms · 7213799B · 6563a | 15.47 ms · 2369298B · 176707a | — | — | 50.38 ms · 24395122B · 725811a |
| map-iter | 3.063 ms · 249040B · 24645a | 3.048 ms · 249040B · 24645a | 2.996 ms · 249040B · 24645a | 1.02× | — | 534.8 µs · 19024B · 5a | — | 12.33 ms · 6177860B · 26325a | 22.6 ms · 13957115B · 201529a | — | — | 5.977 ms · 972941B · 93724a |
| map-ops | 60.58 µs · 12976B · 4a | 60.65 µs · 12976B · 4a | 11.51 µs · 12976B · 4a | 5.26× | — | 10.87 µs · 4904B · 3a | — | 280.6 µs · 114328B · 198a | 375.3 µs · 66728B · 4078a | — | — | 1.092 ms · 501521B · 15813a |
| map-string | 6.552 ms · 174184B · 9244a | 6.575 ms · 174184B · 9244a | 2.086 ms · 603176B · 12763a | 3.14× | — | 1.114 ms · 52632B · 2112a | 8.075 ms · 1463606B · 126292a | 9.46 ms · 967148B · 9917a | 16.01 ms · 590605B · 59508a | 8.791 ms · 1037336B · 80210a | — | 9.369 ms · 1281230B · 94104a |
| mat-mul | 312.3 µs · 6216B · 6a | 310.5 µs · 6216B · 6a | 8.777 µs · 6216B · 6a | 35.6× | — | 5.54 µs · 6144B · 3a | 1.314 ms · 431714B · 34871a | 658.7 µs · 143168B · 478a | 1.205 ms · 61304B · 537a | 1.451 ms · 90712B · 9350a | — | 923.7 µs · 36612B · 6036a |
| n-body | 498.7 µs · 504B · 14a | 414.5 µs · 504B · 14a | 18.84 µs · 504B · 14a | 26.5× | — | 7.344 µs · 0B · 0a | 1.464 ms · 386898B · 35892a | 1.21 ms · 258913B · 2002a | 3.251 ms · 658435B · 81545a | 2.41 ms · 382713B · 34975a | — | 1.73 ms · 445469B · 20669a |
| n-queens | 275.2 µs · 120B · 6a | 316.7 µs · 120B · 6a | 31.92 µs · 120B · 6a | 8.62× | — | 6.007 µs · 0B · 0a | 924 µs · 234865B · 17784a | 567.1 µs · 14423B · 63a | 1.095 ms · 7424B · 35a | 1.39 ms · 410346B · 5147a | — | 1.999 ms · 766010B · 33371a |
| naive-checksum | 189.4 µs · 0B · 0a | 108.5 µs · 0B · 0a | 8.724 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 607.1 µs · 235753B · 18206a | 477.2 µs · 174768B · 682a | 857.7 µs · 155640B · 19402a | 764.1 µs · 163816B · 20409a | — | 311.9 µs · 8978B · 2071a |
| permutation-flips | 104.3 µs · 7680B · 128a | 103.6 µs · 7680B · 128a | 16.45 µs · 7680B · 128a | 6.34× | — | 1.876 ns · 0B · 0a | 553.2 µs · 292857B · 9856a | 233.2 µs · 78808B · 451a | 524.9 µs · 122504B · 765a | 485.2 µs · 111976B · 2368a | — | 978.6 ns · 528B · 13a |
| recursive-fib-20 | 574.6 µs · 0B · 0a | 595.2 µs · 0B · 0a | 47.15 µs · 0B · 0a | 12.2× | 42.77 µs · 8B · 1a | 21.44 µs · 0B · 0a | 1.933 ms · 319346B · 28655a | 2.189 ms · 704B · 2a | 2.975 ms · 4680B · 39a | 11.69 ms · 9807927B · 109494a | — | 10.41 ms · 8302688B · 192847a |
| recursive-fib-35 | 784.7 ms · 0B · 0a | 791.6 ms · 0B · 0a | 63.98 ms · 0B · 0a | 12.3× | 58.23 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.553 s · 312797584B · 39088170a | 2.961 s · 971008B · 3793a | 4.054 s · 375360B · 46373a | 15.77 s · 13378020048B · 149349978a | — | — |
| sieve | 15.11 µs · 1048B · 2a | 15.06 µs · 1048B · 2a | 930.2 ns · 1048B · 2a | 16.2× | 1.021 µs · 8B · 1a | 351.7 ns · 0B · 0a | 139.2 µs · 122504B · 1611a | 50.72 µs · 18416B · 44a | 83.84 µs · 1872B · 25a | 76.39 µs · 5704B · 30a | — | 81.89 µs · 4368B · 795a |
| sort-stress | 389 µs · 5136B · 512a | 372 µs · 5136B · 512a | 12.84 µs · 5136B · 512a | 30.3× | — | 5.811 µs · 1024B · 2a | 1.244 ms · 270945B · 19965a | 851.2 µs · 36568B · 365a | 1.799 ms · 49104B · 3621a | 1.78 ms · 23448B · 2034a | — | 923.5 µs · 17475B · 1708a |
| spectral-norm | 433.9 µs · 648B · 6a | 346.2 µs · 648B · 6a | 8.342 µs · 648B · 6a | 52× | — | 7.047 µs · 576B · 3a | 1.991 ms · 571372B · 54822a | 1.071 ms · 234784B · 925a | 2.46 ms · 275338B · 33729a | 4.628 ms · 2457135B · 52718a | — | 3.998 ms · 2448023B · 74233a |
| string-build | 596.8 µs · 85408B · 4107a | 589.2 µs · 85408B · 4107a | 539.1 µs · 85408B · 4107a | 1.11× | — | 356.9 µs · 855888B · 5001a | 2.437 ms · 2211272B · 36101a | 2.31 ms · 1078110B · 13859a | 3.127 ms · 1147382B · 26883a | 2.518 ms · 1326243B · 24469a | — | 3.089 ms · 2372775B · 41432a |
| string-compare | 998.9 µs · 21136B · 1284a | 995.6 µs · 21136B · 1284a | 217.5 µs · 21136B · 1284a | 4.59× | — | 61.97 µs · 9632B · 1585a | 1.648 ms · 296282B · 20528a | 1.131 ms · 59712B · 3431a | 2.329 ms · 50744B · 3848a | 1.817 ms · 209521B · 5520a | — | 2.363 ms · 503613B · 31846a |
| struct-tree-walk | 258.5 µs · 768B · 8a | 258.6 µs · 768B · 8a | 112.1 µs · 768B · 8a | 2.31× | — | 1.875 ns · 0B · 0a | 640.7 µs · 458379B · 5114a | 1.323 ms · 818513B · 11253a | 1.067 ms · 558961B · 6149a | 3.452 ms · 2570663B · 34797a | — | 1.159 µs · 600B · 17a |
| tail-ping-pong | 21.66 µs · 0B · 0a | 21.6 µs · 0B · 0a | 477.1 ns · 0B · 0a | 45.4× | — | 890.8 ns · 0B · 0a | 106.9 µs · 106112B · 2001a | 35.63 µs · 21856B · 85a | 110.8 µs · 13984B · 1726a | 116.6 µs · 14280B · 1731a | — | 531 µs · 348831B · 9016a |
| tail-sum | 21.68 µs · 0B · 0a | 21.66 µs · 0B · 0a | 677.2 ns · 0B · 0a | 32× | — | 303.4 ns · 0B · 0a | 107.2 µs · 106112B · 2001a | 35.55 µs · 21856B · 85a | 110.7 µs · 13984B · 1726a | 116.2 µs · 14280B · 1731a | — | 85.03 µs · 4608B · 1017a |
| typed-array-sum | 5.666 µs · 0B · 0a | 5.685 µs · 0B · 0a | 267.9 ns · 0B · 0a | 21.1× | 266 ns · 8B · 1a | 1.88 ns · 0B · 0a | 45.35 µs · 94208B · 513a | 8.311 µs · 4000B · 15a | 27.16 µs · 2080B · 238a | 17.25 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.2 µs · 18424B · 2046a | 102.6 µs · 18424B · 2046a | 1.356 µs · 18424B · 2046a | 76.1× | — | 360.2 ns · 0B · 0a | 102.2 µs · 107608B · 2188a | — | 936.5 µs · 447250B · 12735a | 409.5 µs · 199937B · 7772a | — | 101.7 µs · 13546B · 1317a |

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
