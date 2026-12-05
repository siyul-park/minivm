# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.171 µs · 0B · 0a | 8.171 µs · 0B · 0a | 5.181 µs · 0B · 0a | 1.58× | — | 2.227 µs · 1024B · 128a | 37.51 µs · 96289B · 388a | 17.04 µs · 14376B · 256a | 68.51 µs · 78016B · 770a | 14.47 µs · 5712B · 266a | — | 30.87 µs · 2308B · 276a |
| any-add-fused | 5.782 ms · 0B · 0a | 5.739 ms · 0B · 0a | 145.7 µs · 0B · 0a | 39.7× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.68 ms · 1600943B · 200021a |
| any-add-split | 8.175 ms · 0B · 0a | 5.719 ms · 0B · 0a | 146 µs · 0B · 0a | 56× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.66 ms · 1601001B · 200021a |
| binary-trees | 1.696 ms · 768B · 8a | 1.701 ms · 768B · 8a | 609.7 µs · 768B · 8a | 2.78× | — | 289 µs · 201936B · 8414a | 3.825 ms · 1468184B · 62877a | 10.27 ms · 6995668B · 92703a | 8.812 ms · 5198704B · 69052a | 27.03 ms · 19457610B · 280714a | — | 30.04 ms · 15128179B · 446106a |
| branch-tree | 941.1 ns · 0B · 0a | 18.55 ns · 0B · 0a | 100.8 ns · 0B · 0a | 9.34× | 625.5 ns · 16B · 1a | 160.6 ns · 0B · 0a | 45.61 µs · 95384B · 660a | 15.23 µs · 2464B · 9a | 26.85 µs · 1992B · 196a | 24.29 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| checked-sum | 5.086 ms · 0B · 0a | 4.708 ms · 0B · 0a | 238.4 µs · 0B · 0a | 21.3× | — | 88.04 µs · 0B · 0a | 16 ms · 4090058B · 499991a | — | 32.1 ms · 4780616B · 597520a | 18.48 ms · 3982819B · 497781a | — | 16.05 ms · 1600979B · 200022a |
| closure-counter | 5.126 µs · 64B · 2a | 5.125 µs · 64B · 2a | 919.3 ns · 64B · 2a | 5.58× | — | 40.48 ns · 0B · 0a | 40.18 µs · 92272B · 261a | 12.8 µs · 152B · 3a | 19.17 µs · 1264B · 13a | 79.59 µs · 58312B · 659a | — | 88.53 µs · 35628B · 922a |
| coroutine-gen | 55.65 µs · 128B · 2a | 55.84 µs · 128B · 2a | 56.17 µs · 128B · 2a | 0.991× | — | 42.8 µs · 208B · 7a | — | 342.6 µs · 149936B · 649a | 612.4 µs · 330650B · 6719a | 206 µs · 91800B · 3646a | — | — |
| fannkuch | 665.9 µs · 34608B · 1442a | 629.8 µs · 34608B · 1442a | 188.9 µs · 34608B · 1442a | 3.52× | — | 35.52 µs · 17280B · 720a | 2.079 ms · 456579B · 25621a | 1.543 ms · 443136B · 1460a | 19.31 ms · 14005357B · 164946a | 3.353 ms · 1367677B · 16944a | — | 4.877 ms · 2501445B · 88439a |
| fnv1a64 | 117.3 µs · 16400B · 2049a | 117.1 µs · 16400B · 2049a | 1.135 µs · 16400B · 2049a | 103× | — | 902.8 ns · 0B · 0a | 160.5 µs · 120808B · 3838a | — | 1.488 ms · 608257B · 18475a | 396 µs · 162921B · 7429a | — | 153.4 µs · 17282B · 2074a |
| host-call | 77.61 µs · 0B · 0a | 77.61 µs · 0B · 0a | 77.86 µs · 0B · 0a | 0.997× | — | 3.314 µs · 0B · 0a | 179.7 µs · 139264B · 3073a | 132.1 µs · 22536B · 1079a | 796 µs · 158048B · 14585a | 107.4 µs · 14920B · 1799a | — | 594.8 µs · 340637B · 9231a |
| i64-wide-fib | 26.84 ms · 2913456B · 364178a | 20.03 ms · 1942304B · 242785a | 683.7 µs · 16B · 1a | 39.3× | — | 238.8 µs · 0B · 0a | 22.78 µs · 90520B · 52a | — | 157.2 ms · 64193240B · 1942305a | 343.1 ms · 253472800B · 4248841a | — | 131.9 ms · 98686560B · 2138708a |
| indirect-recursive-fib | 969.7 µs · 0B · 0a | 970.8 µs · 0B · 0a | 60.46 µs · 0B · 0a | 16× | 99.25 µs · 8B · 1a | 35.26 µs · 0B · 0a | 2.078 ms · 319346B · 28655a | 1.954 ms · 703B · 2a | 2.552 ms · 4680B · 39a | 11.22 ms · 10158192B · 109494a | — | 25.09 ms · 13061309B · 394061a |
| iterative-fib | 888.2 ns · 0B · 0a | 879.2 ns · 0B · 0a | 88.66 ns · 0B · 0a | 10× | 85.84 ns · 8B · 1a | 12.41 ns · 0B · 0a | 24.11 µs · 90592B · 61a | 1.156 µs · 160B · 0a | 4.283 µs · 368B · 20a | 6.184 µs · 2448B · 88a | — | 6.129 µs · 944B · 81a |
| mandelbrot | 227.7 µs · 0B · 0a | 190.1 µs · 0B · 0a | 11.23 µs · 0B · 0a | 20.3× | — | 6.326 µs · 0B · 0a | 961.1 µs · 292345B · 25008a | 492 µs · 169408B · 661a | 8.235 ms · 5558669B · 104191a | 1.515 ms · 324979B · 23643a | — | 1.538 ms · 365405B · 22513a |
| map-churn | 2.522 ms · 786608B · 49a | 2.496 ms · 786608B · 49a | 695.4 µs · 786608B · 49a | 3.63× | — | 689.2 µs · 19024B · 5a | — | 11.59 ms · 7213801B · 6563a | 15.81 ms · 2369298B · 176707a | — | — | 55.38 ms · 24395208B · 725811a |
| map-iter | 3.015 ms · 249040B · 24645a | 3.017 ms · 249040B · 24645a | 2.959 ms · 249040B · 24645a | 1.02× | — | 541.4 µs · 19024B · 5a | — | 12.79 ms · 6177856B · 26325a | 22.9 ms · 13957107B · 201529a | — | — | 6.003 ms · 972929B · 93724a |
| map-ops | 61.77 µs · 12976B · 4a | 61.62 µs · 12976B · 4a | 11.61 µs · 12976B · 4a | 5.32× | — | 11.19 µs · 4904B · 3a | — | 277.1 µs · 114328B · 198a | 388.3 µs · 66728B · 4078a | — | — | 1.174 ms · 501520B · 15813a |
| map-string | 6.494 ms · 174184B · 9244a | 6.441 ms · 174184B · 9244a | 2.012 ms · 480912B · 11659a | 3.23× | — | 1.12 ms · 52632B · 2112a | 8.361 ms · 1463601B · 126292a | 9.562 ms · 967133B · 9917a | 16.34 ms · 590605B · 59508a | 8.808 ms · 1037308B · 80210a | — | 9.487 ms · 1281218B · 94103a |
| mat-mul | 310.8 µs · 6216B · 6a | 311.1 µs · 6216B · 6a | 8.621 µs · 6216B · 6a | 36.1× | — | 5.593 µs · 6144B · 3a | 1.365 ms · 431715B · 34871a | 681.4 µs · 143168B · 478a | 1.215 ms · 61304B · 537a | 1.474 ms · 90712B · 9350a | — | 920.3 µs · 36615B · 6036a |
| n-body | 498.3 µs · 504B · 14a | 412.7 µs · 504B · 14a | 18.77 µs · 504B · 14a | 26.5× | — | 7.356 µs · 0B · 0a | 1.533 ms · 386897B · 35892a | 1.27 ms · 258914B · 2002a | 3.38 ms · 658435B · 81545a | 2.477 ms · 382714B · 34975a | — | 1.762 ms · 445473B · 20669a |
| n-queens | 279.8 µs · 120B · 6a | 319.8 µs · 120B · 6a | 31.31 µs · 120B · 6a | 8.94× | — | 6.006 µs · 0B · 0a | 961.5 µs · 234864B · 17784a | 571.7 µs · 14423B · 63a | 1.098 ms · 7424B · 35a | 1.45 ms · 410346B · 5147a | — | 2.045 ms · 766002B · 33371a |
| naive-checksum | 189.5 µs · 0B · 0a | 108.3 µs · 0B · 0a | 8.745 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 623 µs · 235753B · 18206a | 478.8 µs · 174768B · 682a | 891.2 µs · 155640B · 19402a | 806.7 µs · 163817B · 20409a | — | 310.8 µs · 8977B · 2071a |
| permutation-flips | 104.2 µs · 7680B · 128a | 104.2 µs · 7680B · 128a | 15.92 µs · 7680B · 128a | 6.55× | — | 1.877 ns · 0B · 0a | 568.5 µs · 292858B · 9856a | 237.2 µs · 78808B · 451a | 528.6 µs · 122504B · 765a | 496.7 µs · 111976B · 2368a | — | 1.038 µs · 528B · 13a |
| recursive-fib-20 | 581.3 µs · 0B · 0a | 584.2 µs · 0B · 0a | 47.16 µs · 0B · 0a | 12.3× | 42.75 µs · 8B · 1a | 21.77 µs · 0B · 0a | 1.945 ms · 319345B · 28655a | 2.167 ms · 704B · 2a | 2.968 ms · 4680B · 39a | 11.28 ms · 9807917B · 109494a | — | 11.19 ms · 8302701B · 192848a |
| recursive-fib-35 | 796 ms · 0B · 0a | 792.7 ms · 0B · 0a | 63.97 ms · 0B · 0a | 12.4× | 58.24 ms · 8B · 1a | 29.16 ms · 0B · 0a | 2.626 s · 312797264B · 39088167a | 2.95 s · 971008B · 3793a | 4.077 s · 375360B · 46373a | 15.45 s · 13378018912B · 149350001a | — | — |
| sieve | 15.43 µs · 1048B · 2a | 15.37 µs · 1048B · 2a | 912.3 ns · 1048B · 2a | 16.9× | 1.029 µs · 8B · 1a | 372 ns · 0B · 0a | 139.1 µs · 122504B · 1611a | 51.16 µs · 18416B · 44a | 84.58 µs · 1872B · 25a | 78.24 µs · 5704B · 30a | — | 81.49 µs · 4368B · 795a |
| sort-stress | 387 µs · 5136B · 512a | 371.4 µs · 5136B · 512a | 12.81 µs · 5136B · 512a | 30.2× | — | 5.374 µs · 1024B · 2a | 1.303 ms · 270945B · 19965a | 861.8 µs · 36568B · 365a | 1.797 ms · 49104B · 3621a | 1.79 ms · 23448B · 2034a | — | 927.1 µs · 17474B · 1708a |
| spectral-norm | 428.1 µs · 648B · 6a | 352.4 µs · 648B · 6a | 8.717 µs · 648B · 6a | 49.1× | — | 7.058 µs · 576B · 3a | 2.068 ms · 571370B · 54822a | 1.089 ms · 234784B · 925a | 2.522 ms · 275338B · 33729a | 4.694 ms · 2457137B · 52718a | — | 4.281 ms · 2448024B · 74233a |
| string-build | 616.9 µs · 85408B · 4107a | 604.1 µs · 85408B · 4107a | 535.3 µs · 85408B · 4107a | 1.15× | — | 361.6 µs · 855889B · 5001a | 2.438 ms · 2211273B · 36101a | 2.329 ms · 1078111B · 13859a | 3.175 ms · 1147382B · 26883a | 2.486 ms · 1326243B · 24469a | — | 3.124 ms · 2372784B · 41432a |
| string-compare | 1.004 ms · 21136B · 1284a | 1.002 ms · 21136B · 1284a | 206.8 µs · 21136B · 1284a | 4.86× | — | 65.92 µs · 9632B · 1585a | 1.691 ms · 296281B · 20528a | 1.146 ms · 59712B · 3431a | 2.337 ms · 50744B · 3848a | 1.856 ms · 209521B · 5520a | — | 2.393 ms · 503610B · 31846a |
| struct-tree-walk | 256.3 µs · 768B · 8a | 256.1 µs · 768B · 8a | 110.3 µs · 768B · 8a | 2.32× | — | 1.879 ns · 0B · 0a | 648.4 µs · 458379B · 5114a | 1.343 ms · 818513B · 11253a | 1.067 ms · 558961B · 6149a | 3.417 ms · 2570662B · 34797a | — | 1.248 µs · 600B · 17a |
| tail-ping-pong | 21.45 µs · 0B · 0a | 21.54 µs · 0B · 0a | 488.8 ns · 0B · 0a | 43.9× | — | 890.9 ns · 0B · 0a | 107.6 µs · 106112B · 2001a | 35.42 µs · 21855B · 85a | 111.6 µs · 13984B · 1726a | 120.6 µs · 14280B · 1731a | — | 557.7 µs · 348832B · 9016a |
| tail-sum | 21.52 µs · 0B · 0a | 21.68 µs · 0B · 0a | 682.2 ns · 0B · 0a | 31.5× | — | 302.5 ns · 0B · 0a | 107.7 µs · 106112B · 2001a | 36.09 µs · 21856B · 85a | 111.9 µs · 13984B · 1726a | 120.3 µs · 14280B · 1731a | — | 84.12 µs · 4608B · 1017a |
| typed-array-sum | 5.639 µs · 0B · 0a | 5.648 µs · 0B · 0a | 266 ns · 0B · 0a | 21.2× | 261.1 ns · 8B · 1a | 1.877 ns · 0B · 0a | 44.55 µs · 94208B · 513a | 8.263 µs · 3999B · 15a | 27.87 µs · 2080B · 238a | 17.55 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.7 µs · 18424B · 2046a | 107.5 µs · 18424B · 2046a | 1.313 µs · 18424B · 2046a | 82× | — | 356.4 ns · 0B · 0a | 103.4 µs · 107608B · 2188a | — | 1.002 ms · 447255B · 12735a | 430.6 µs · 199937B · 7772a | — | 103 µs · 13545B · 1317a |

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
