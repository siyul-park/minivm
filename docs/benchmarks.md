# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.142 µs · 0B · 0a | 8.124 µs · 0B · 0a | 5.354 µs · 0B · 0a | 1.52× | — | 2.256 µs · 1024B · 128a | 38.82 µs · 96289B · 388a | 17.79 µs · 14376B · 256a | 73.54 µs · 78016B · 770a | 14.53 µs · 5712B · 266a | — | 30.96 µs · 2308B · 276a |
| binary-trees | 1.698 ms · 768B · 8a | 1.699 ms · 768B · 8a | 611.2 µs · 768B · 8a | 2.78× | — | 300.9 µs · 201936B · 8414a | 3.959 ms · 1468184B · 62877a | 10.75 ms · 6995664B · 92703a | 9.04 ms · 5198700B · 69052a | 28.04 ms · 19457588B · 280714a | — | 29.59 ms · 15128165B · 446106a |
| branch-tree | 949 ns · 0B · 0a | 17.33 ns · 0B · 0a | 88 ns · 0B · 0a | 10.8× | 628.2 ns · 16B · 1a | 160.4 ns · 0B · 0a | 46.64 µs · 95384B · 660a | 15.15 µs · 2464B · 9a | 26.98 µs · 1992B · 196a | 24.64 µs · 2168B · 203a | — | 20.73 µs · 1640B · 219a |
| closure-counter | 5.152 µs · 64B · 2a | 5.088 µs · 64B · 2a | 918.4 ns · 64B · 2a | 5.61× | — | 40.15 ns · 0B · 0a | 43.17 µs · 92272B · 261a | 13.24 µs · 151B · 3a | 19.35 µs · 1264B · 13a | 81.81 µs · 58312B · 659a | — | 91.75 µs · 35629B · 922a |
| coroutine-gen | 58.17 µs · 128B · 2a | 58.31 µs · 128B · 2a | 58.05 µs · 128B · 2a | 1× | — | 42.52 µs · 208B · 7a | — | 333.2 µs · 149936B · 649a | 617.6 µs · 330649B · 6719a | 208.7 µs · 91800B · 3646a | — | — |
| fannkuch | 655.5 µs · 34608B · 1442a | 633.4 µs · 34608B · 1442a | 216.4 µs · 34608B · 1442a | 3.03× | — | 36.29 µs · 17280B · 720a | 2.086 ms · 456578B · 25621a | 1.553 ms · 443136B · 1460a | 20.04 ms · 14005360B · 164946a | 3.427 ms · 1367678B · 16944a | — | 4.866 ms · 2501439B · 88439a |
| fnv1a64 | 113.6 µs · 16400B · 2049a | 114.5 µs · 16400B · 2049a | 1.141 µs · 16400B · 2049a | 99.6× | — | 902.4 ns · 0B · 0a | 165.7 µs · 120808B · 3838a | — | 1.52 ms · 608263B · 18475a | 398 µs · 162921B · 7429a | — | 152.7 µs · 17281B · 2074a |
| host-call | 458.6 µs · 41752B · 3080a | 467 µs · 41752B · 3080a | 463.2 µs · 41752B · 3080a | 0.99× | — | 3.312 µs · 0B · 0a | 185.5 µs · 139264B · 3073a | 137.7 µs · 22536B · 1079a | 804.7 µs · 158049B · 14585a | 105.9 µs · 14920B · 1799a | — | 599.4 µs · 340636B · 9231a |
| i64-wide-fib | 26.45 ms · 2913456B · 364178a | 19.9 ms · 1942288B · 242785a | 683.5 µs · 16B · 1a | 38.7× | — | 239.3 µs · 0B · 0a | 24 µs · 90520B · 52a | — | 159.8 ms · 64193224B · 1942305a | 359.3 ms · 253472576B · 4248840a | — | 133.5 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 975.5 µs · 0B · 0a | 976.2 µs · 0B · 0a | 60.5 µs · 0B · 0a | 16.1× | 98.95 µs · 8B · 1a | 35.19 µs · 0B · 0a | 2.11 ms · 319345B · 28655a | 1.94 ms · 704B · 2a | 2.563 ms · 4680B · 39a | 12.08 ms · 10158182B · 109494a | — | 24.29 ms · 13061305B · 394061a |
| iterative-fib | 891 ns · 0B · 0a | 879.2 ns · 0B · 0a | 79.57 ns · 0B · 0a | 11.2× | 83.9 ns · 8B · 1a | 11.9 ns · 0B · 0a | 24.94 µs · 90592B · 61a | 1.183 µs · 160B · 0a | 4.289 µs · 368B · 20a | 6.317 µs · 2448B · 88a | — | 6.171 µs · 944B · 81a |
| mandelbrot | 228 µs · 0B · 0a | 189.7 µs · 0B · 0a | 11.29 µs · 0B · 0a | 20.2× | — | 6.322 µs · 0B · 0a | 983.5 µs · 292345B · 25008a | 486.2 µs · 169408B · 661a | 8.318 ms · 5558644B · 104191a | 1.54 ms · 324978B · 23643a | — | 1.543 ms · 365403B · 22513a |
| map-churn | 2.46 ms · 786608B · 49a | 2.459 ms · 786608B · 49a | 662.9 µs · 786608B · 49a | 3.71× | — | 686.5 µs · 19024B · 5a | — | 11.59 ms · 7213795B · 6563a | 16.06 ms · 2369294B · 176707a | — | — | 57.09 ms · 24395157B · 725811a |
| map-iter | 3.031 ms · 249040B · 24645a | 3.03 ms · 249040B · 24645a | 2.963 ms · 249040B · 24645a | 1.02× | — | 535.2 µs · 19024B · 5a | — | 12.42 ms · 6177856B · 26325a | 23.44 ms · 13957112B · 201529a | — | — | 6.086 ms · 972943B · 93724a |
| map-ops | 61.36 µs · 12976B · 4a | 61.39 µs · 12976B · 4a | 11.67 µs · 12976B · 4a | 5.26× | — | 10.91 µs · 4904B · 3a | — | 281.6 µs · 114328B · 198a | 390.1 µs · 66728B · 4078a | — | — | 1.204 ms · 501524B · 15813a |
| map-string | 6.546 ms · 174184B · 9244a | 6.538 ms · 174184B · 9244a | 2.102 ms · 689304B · 13717a | 3.11× | — | 1.111 ms · 52632B · 2112a | 8.486 ms · 1463609B · 126292a | 9.466 ms · 967135B · 9917a | 16.23 ms · 590612B · 59508a | 8.847 ms · 1037289B · 80209a | — | 9.414 ms · 1281244B · 94104a |
| mat-mul | 310.9 µs · 6216B · 6a | 311.1 µs · 6216B · 6a | 8.681 µs · 6216B · 6a | 35.8× | — | 5.632 µs · 6144B · 3a | 1.392 ms · 431714B · 34871a | 664.4 µs · 143168B · 478a | 1.205 ms · 61304B · 537a | 1.481 ms · 90713B · 9350a | — | 926 µs · 36616B · 6036a |
| n-body | 499.2 µs · 504B · 14a | 413.7 µs · 504B · 14a | 18.95 µs · 504B · 14a | 26.3× | — | 7.349 µs · 0B · 0a | 1.559 ms · 386898B · 35892a | 1.223 ms · 258913B · 2002a | 3.436 ms · 658436B · 81545a | 2.501 ms · 382714B · 34975a | — | 1.774 ms · 445460B · 20669a |
| n-queens | 274.4 µs · 120B · 6a | 274.2 µs · 120B · 6a | 31.88 µs · 120B · 6a | 8.61× | — | 6.003 µs · 0B · 0a | 970.7 µs · 234865B · 17784a | 568.4 µs · 14423B · 63a | 1.101 ms · 7424B · 35a | 1.452 ms · 410346B · 5147a | — | 2.04 ms · 766001B · 33371a |
| naive-checksum | 188.6 µs · 0B · 0a | 108.1 µs · 0B · 0a | 8.752 µs · 0B · 0a | 21.5× | — | 2.758 µs · 0B · 0a | 636.7 µs · 235753B · 18206a | 477.7 µs · 174768B · 682a | 916.4 µs · 155640B · 19402a | 809 µs · 163816B · 20409a | — | 311.5 µs · 8977B · 2071a |
| permutation-flips | 104.2 µs · 7680B · 128a | 104.2 µs · 7680B · 128a | 17.41 µs · 7680B · 128a | 5.98× | — | 1.877 ns · 0B · 0a | 577.7 µs · 292857B · 9856a | 237.8 µs · 78808B · 451a | 532.1 µs · 122504B · 765a | 505 µs · 111976B · 2368a | — | 1.071 µs · 528B · 13a |
| recursive-fib-20 | 574.7 µs · 0B · 0a | 582.2 µs · 0B · 0a | 47.12 µs · 0B · 0a | 12.2× | 42.73 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.998 ms · 319346B · 28655a | 2.364 ms · 703B · 2a | 2.978 ms · 4680B · 39a | 11.89 ms · 9807908B · 109494a | — | 10.96 ms · 8302723B · 192848a |
| recursive-fib-35 | 783.5 ms · 0B · 0a | 788.7 ms · 0B · 0a | 64.25 ms · 0B · 0a | 12.2× | 58.22 ms · 8B · 1a | 29.17 ms · 0B · 0a | 2.685 s · 312797616B · 39088169a | 2.938 s · 971008B · 3793a | 4.057 s · 375360B · 46373a | 16.17 s · 13378015104B · 149349943a | — | — |
| sieve | 15.15 µs · 1048B · 2a | 15.13 µs · 1048B · 2a | 947.5 ns · 1048B · 2a | 16× | 1.028 µs · 8B · 1a | 350.8 ns · 0B · 0a | 141.2 µs · 122504B · 1611a | 51.05 µs · 18416B · 44a | 84.12 µs · 1872B · 25a | 76.97 µs · 5704B · 30a | — | 81.94 µs · 4368B · 795a |
| sort-stress | 388.9 µs · 5136B · 512a | 371.8 µs · 5136B · 512a | 12.8 µs · 5136B · 512a | 30.4× | — | 5.796 µs · 1024B · 2a | 1.333 ms · 270945B · 19965a | 842.8 µs · 36568B · 365a | 1.789 ms · 49104B · 3621a | 1.777 ms · 23448B · 2034a | — | 926.2 µs · 17474B · 1708a |
| spectral-norm | 420.6 µs · 648B · 6a | 342.5 µs · 648B · 6a | 8.305 µs · 648B · 6a | 50.6× | — | 7.062 µs · 576B · 3a | 2.179 ms · 571372B · 54822a | 1.075 ms · 234784B · 925a | 2.546 ms · 275337B · 33729a | 4.826 ms · 2457137B · 52718a | — | 4.334 ms · 2448016B · 74233a |
| string-build | 626.8 µs · 85408B · 4107a | 606.7 µs · 85408B · 4107a | 486.5 µs · 85408B · 4107a | 1.29× | — | 366.8 µs · 855889B · 5001a | 2.461 ms · 2211273B · 36101a | 2.352 ms · 1078109B · 13859a | 3.156 ms · 1147382B · 26883a | 2.505 ms · 1326243B · 24469a | — | 3.197 ms · 2372795B · 41432a |
| string-compare | 1.005 ms · 21136B · 1284a | 1.002 ms · 21136B · 1284a | 224.4 µs · 21136B · 1284a | 4.48× | — | 64.9 µs · 9632B · 1585a | 1.711 ms · 296281B · 20528a | 1.139 ms · 59712B · 3431a | 2.325 ms · 50744B · 3848a | 1.857 ms · 209521B · 5520a | — | 2.457 ms · 503610B · 31846a |
| struct-tree-walk | 257 µs · 768B · 8a | 257.2 µs · 768B · 8a | 110.8 µs · 768B · 8a | 2.32× | — | 1.878 ns · 0B · 0a | 664.3 µs · 458378B · 5114a | 1.384 ms · 818512B · 11253a | 1.099 ms · 558961B · 6149a | 3.525 ms · 2570663B · 34797a | — | 1.295 µs · 600B · 17a |
| tail-ping-pong | 21.47 µs · 0B · 0a | 21.72 µs · 0B · 0a | 479 ns · 0B · 0a | 44.8× | — | 890.7 ns · 0B · 0a | 109.4 µs · 106112B · 2001a | 36.48 µs · 21856B · 85a | 113.7 µs · 13984B · 1726a | 120.6 µs · 14280B · 1731a | — | 573.4 µs · 348832B · 9016a |
| tail-sum | 21.64 µs · 0B · 0a | 21.65 µs · 0B · 0a | 667.9 ns · 0B · 0a | 32.4× | — | 300.8 ns · 0B · 0a | 110.1 µs · 106112B · 2001a | 35.98 µs · 21855B · 85a | 114 µs · 13984B · 1726a | 121.1 µs · 14280B · 1731a | — | 84.59 µs · 4608B · 1017a |
| typed-array-sum | 5.554 µs · 0B · 0a | 5.633 µs · 0B · 0a | 261.6 ns · 0B · 0a | 21.2× | 262.3 ns · 8B · 1a | 1.898 ns · 0B · 0a | 45.77 µs · 94208B · 513a | 8.409 µs · 3999B · 15a | 27.57 µs · 2080B · 238a | 17.62 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.7 µs · 18424B · 2046a | 106.6 µs · 18424B · 2046a | 1.378 µs · 18424B · 2046a | 77.4× | — | 360.2 ns · 0B · 0a | 105.7 µs · 107608B · 2188a | — | 1.034 ms · 447254B · 12735a | 449.5 µs · 199937B · 7772a | — | 103.2 µs · 13545B · 1317a |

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
