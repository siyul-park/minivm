# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.21 µs · 0B · 0a | 8.179 µs · 0B · 0a | 5.349 µs · 0B · 0a | 1.53× | — | 2.234 µs · 1024B · 128a | 38.32 µs · 96288B · 388a | 17.77 µs · 14376B · 256a | 73.62 µs · 78016B · 770a | 14.62 µs · 5712B · 266a | — | 31.08 µs · 2308B · 276a |
| any-add-fused | 6.203 ms · 0B · 0a | 6.136 ms · 0B · 0a | 435.3 µs · 0B · 0a | 14.2× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600945B · 200021a |
| any-add-split | 8.796 ms · 0B · 0a | 6.147 ms · 0B · 0a | 147 µs · 0B · 0a | 59.8× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.53 ms · 1600968B · 200021a |
| binary-trees | 1.77 ms · 768B · 8a | 1.711 ms · 768B · 8a | 619.8 µs · 768B · 8a | 2.86× | — | 302.5 µs · 201936B · 8414a | 3.901 ms · 1468187B · 62877a | 10.7 ms · 6995679B · 92703a | 9.042 ms · 5198702B · 69052a | 27.95 ms · 19457580B · 280714a | — | 30.94 ms · 15128187B · 446106a |
| branch-tree | 938.9 ns · 0B · 0a | 16.83 ns · 0B · 0a | 88.47 ns · 0B · 0a | 10.6× | 625.8 ns · 16B · 1a | 160.6 ns · 0B · 0a | 47.78 µs · 95384B · 660a | 15.77 µs · 2464B · 9a | 26.7 µs · 1992B · 196a | 24.62 µs · 2168B · 203a | — | 20.6 µs · 1640B · 219a |
| checked-sum | 5.086 ms · 0B · 0a | 4.704 ms · 0B · 0a | 238.9 µs · 0B · 0a | 21.3× | — | 87.96 µs · 0B · 0a | 15.71 ms · 4090054B · 499991a | — | 31.31 ms · 4780622B · 597520a | 18.16 ms · 3982824B · 497781a | — | 16.14 ms · 1601045B · 200022a |
| closure-counter | 5.159 µs · 64B · 2a | 5.121 µs · 64B · 2a | 921.8 ns · 64B · 2a | 5.6× | — | 40.46 ns · 0B · 0a | 41.81 µs · 92272B · 261a | 12.8 µs · 151B · 3a | 19.57 µs · 1264B · 13a | 80.17 µs · 58312B · 659a | — | 94.41 µs · 35628B · 922a |
| coroutine-gen | 57.9 µs · 128B · 2a | 58.05 µs · 128B · 2a | 57.73 µs · 128B · 2a | 1× | — | 42.37 µs · 208B · 7a | — | 332.3 µs · 149936B · 649a | 614.5 µs · 330649B · 6719a | 204.5 µs · 91800B · 3646a | — | — |
| fannkuch | 661.7 µs · 34608B · 1442a | 627.7 µs · 34608B · 1442a | 217.4 µs · 34608B · 1442a | 3.04× | — | 36.47 µs · 17280B · 720a | 2.05 ms · 456578B · 25621a | 1.553 ms · 443136B · 1460a | 19.71 ms · 14005347B · 164946a | 3.412 ms · 1367677B · 16944a | — | 4.931 ms · 2501443B · 88439a |
| fnv1a64 | 113.8 µs · 16400B · 2049a | 111.6 µs · 16400B · 2049a | 1.154 µs · 16400B · 2049a | 98.7× | — | 902.6 ns · 0B · 0a | 163.1 µs · 120808B · 3838a | — | 1.526 ms · 608257B · 18475a | 402.7 µs · 162921B · 7429a | — | 154.4 µs · 17282B · 2074a |
| host-call | 449.9 µs · 41752B · 3080a | 465.2 µs · 41752B · 3080a | 468.6 µs · 41752B · 3080a | 0.96× | — | 3.312 µs · 0B · 0a | 182.5 µs · 139264B · 3073a | 130.4 µs · 22536B · 1079a | 789 µs · 158048B · 14585a | 106.6 µs · 14920B · 1799a | — | 580.5 µs · 340640B · 9231a |
| i64-wide-fib | 26.48 ms · 2913440B · 364178a | 19.82 ms · 1942304B · 242785a | 680.1 µs · 16B · 1a | 38.9× | — | 238.7 µs · 0B · 0a | 25.4 µs · 90520B · 52a | — | 161.9 ms · 64193312B · 1942305a | 357.3 ms · 253472640B · 4248840a | — | 136.1 ms · 98686672B · 2138708a |
| indirect-recursive-fib | 969.8 µs · 0B · 0a | 971.1 µs · 0B · 0a | 60.55 µs · 0B · 0a | 16× | 99.09 µs · 8B · 1a | 34.85 µs · 0B · 0a | 2.081 ms · 319345B · 28655a | 1.939 ms · 704B · 2a | 2.552 ms · 4680B · 39a | 11.86 ms · 10158194B · 109494a | — | 24.44 ms · 13061368B · 394062a |
| iterative-fib | 889.4 ns · 0B · 0a | 878.1 ns · 0B · 0a | 84.93 ns · 0B · 0a | 10.5× | 84.99 ns · 8B · 1a | 12.41 ns · 0B · 0a | 24.96 µs · 90592B · 61a | 1.187 µs · 159B · 0a | 4.256 µs · 368B · 20a | 6.219 µs · 2448B · 88a | — | 6.189 µs · 944B · 81a |
| mandelbrot | 228.5 µs · 0B · 0a | 190.4 µs · 0B · 0a | 11.23 µs · 0B · 0a | 20.4× | — | 6.327 µs · 0B · 0a | 961 µs · 292345B · 25008a | 490.4 µs · 169408B · 661a | 8.34 ms · 5558659B · 104191a | 1.517 ms · 324978B · 23643a | — | 1.524 ms · 365400B · 22513a |
| map-churn | 2.471 ms · 786608B · 49a | 2.445 ms · 786608B · 49a | 667.8 µs · 786608B · 49a | 3.7× | — | 686.6 µs · 19024B · 5a | — | 12.06 ms · 7213830B · 6564a | 15.61 ms · 2369290B · 176707a | — | — | 53.53 ms · 24395141B · 725811a |
| map-iter | 3.035 ms · 249040B · 24645a | 3.057 ms · 249040B · 24645a | 3.01 ms · 249040B · 24645a | 1.01× | — | 535.7 µs · 19024B · 5a | — | 12.77 ms · 6177880B · 26325a | 23.11 ms · 13957165B · 201529a | — | — | 6.018 ms · 972955B · 93724a |
| map-ops | 61.02 µs · 12976B · 4a | 61.29 µs · 12976B · 4a | 11.68 µs · 12976B · 4a | 5.22× | — | 10.94 µs · 4904B · 3a | — | 282 µs · 114327B · 198a | 382.8 µs · 66728B · 4078a | — | — | 1.154 ms · 501524B · 15813a |
| map-string | 6.503 ms · 174184B · 9244a | 6.521 ms · 174184B · 9244a | 2.118 ms · 782008B · 13961a | 3.07× | — | 1.116 ms · 52632B · 2112a | 8.371 ms · 1463608B · 126292a | 9.523 ms · 967145B · 9917a | 16.38 ms · 590593B · 59508a | 8.798 ms · 1037353B · 80210a | — | 9.424 ms · 1281230B · 94104a |
| mat-mul | 313.3 µs · 6216B · 6a | 313.1 µs · 6216B · 6a | 8.614 µs · 6216B · 6a | 36.4× | — | 5.565 µs · 6144B · 3a | 1.388 ms · 431715B · 34871a | 674.7 µs · 143168B · 478a | 1.209 ms · 61304B · 537a | 1.458 ms · 90712B · 9350a | — | 925.3 µs · 36614B · 6036a |
| n-body | 495.5 µs · 504B · 14a | 412 µs · 504B · 14a | 18.75 µs · 504B · 14a | 26.4× | — | 7.367 µs · 0B · 0a | 1.516 ms · 386898B · 35892a | 1.229 ms · 258913B · 2002a | 3.33 ms · 658436B · 81545a | 2.409 ms · 382714B · 34975a | — | 1.748 ms · 445464B · 20669a |
| n-queens | 275.9 µs · 120B · 6a | 317 µs · 120B · 6a | 31.39 µs · 120B · 6a | 8.79× | — | 6.018 µs · 0B · 0a | 970 µs · 234865B · 17784a | 572.9 µs · 14423B · 63a | 1.097 ms · 7424B · 35a | 1.449 ms · 410345B · 5147a | — | 2.014 ms · 766007B · 33371a |
| naive-checksum | 189.1 µs · 0B · 0a | 107.9 µs · 0B · 0a | 8.804 µs · 0B · 0a | 21.5× | — | 2.758 µs · 0B · 0a | 613.1 µs · 235753B · 18206a | 481.5 µs · 174768B · 682a | 866.2 µs · 155641B · 19402a | 790.3 µs · 163817B · 20409a | — | 310.9 µs · 8977B · 2071a |
| permutation-flips | 103.4 µs · 7680B · 128a | 103.3 µs · 7680B · 128a | 16.8 µs · 7680B · 128a | 6.16× | — | 1.877 ns · 0B · 0a | 565.1 µs · 292857B · 9856a | 235.6 µs · 78808B · 451a | 527 µs · 122504B · 765a | 494.1 µs · 111976B · 2368a | — | 1.012 µs · 528B · 13a |
| recursive-fib-20 | 580.2 µs · 0B · 0a | 583.9 µs · 0B · 0a | 47.19 µs · 0B · 0a | 12.3× | 42.74 µs · 8B · 1a | 21.29 µs · 0B · 0a | 1.95 ms · 319345B · 28655a | 2.154 ms · 704B · 2a | 2.962 ms · 4680B · 39a | 12.04 ms · 9807920B · 109494a | — | 10.69 ms · 8302672B · 192847a |
| recursive-fib-35 | 799.7 ms · 0B · 0a | 794.5 ms · 0B · 0a | 63.83 ms · 0B · 0a | 12.5× | 58.21 ms · 8B · 1a | 29.12 ms · 0B · 0a | 2.67 s · 312797632B · 39088170a | 2.934 s · 971008B · 3793a | 4.027 s · 375360B · 46373a | 15.87 s · 13378018400B · 149349968a | — | — |
| sieve | 16.45 µs · 1048B · 2a | 15.14 µs · 1048B · 2a | 901.7 ns · 1048B · 2a | 18.2× | 1.023 µs · 8B · 1a | 371.9 ns · 0B · 0a | 141.8 µs · 122504B · 1611a | 51.02 µs · 18416B · 44a | 84.4 µs · 1872B · 25a | 77.52 µs · 5704B · 30a | — | 81.07 µs · 4368B · 795a |
| sort-stress | 387.4 µs · 5136B · 512a | 369 µs · 5136B · 512a | 12.86 µs · 5136B · 512a | 30.1× | — | 5.314 µs · 1024B · 2a | 1.327 ms · 270945B · 19965a | 858.3 µs · 36568B · 365a | 1.794 ms · 49104B · 3621a | 1.778 ms · 23448B · 2034a | — | 928.2 µs · 17475B · 1708a |
| spectral-norm | 428.5 µs · 648B · 6a | 347.2 µs · 648B · 6a | 8.389 µs · 648B · 6a | 51.1× | — | 7.049 µs · 576B · 3a | 2.123 ms · 571370B · 54822a | 1.085 ms · 234783B · 925a | 2.527 ms · 275337B · 33729a | 4.823 ms · 2457134B · 52718a | — | 4.36 ms · 2448023B · 74233a |
| string-build | 626.2 µs · 85408B · 4107a | 607.2 µs · 85408B · 4107a | 492.3 µs · 85408B · 4107a | 1.27× | — | 371.1 µs · 855890B · 5001a | 2.439 ms · 2211275B · 36101a | 2.368 ms · 1078110B · 13859a | 3.187 ms · 1147382B · 26883a | 2.489 ms · 1326241B · 24469a | — | 3.135 ms · 2372802B · 41432a |
| string-compare | 995.8 µs · 21136B · 1284a | 1.005 ms · 21136B · 1284a | 222.4 µs · 21136B · 1284a | 4.48× | — | 65.66 µs · 9632B · 1585a | 1.698 ms · 296281B · 20528a | 1.157 ms · 59712B · 3431a | 2.332 ms · 50744B · 3848a | 1.806 ms · 209521B · 5520a | — | 2.437 ms · 503610B · 31846a |
| struct-tree-walk | 257.7 µs · 768B · 8a | 257 µs · 768B · 8a | 110.7 µs · 768B · 8a | 2.33× | — | 1.879 ns · 0B · 0a | 652 µs · 458379B · 5114a | 1.373 ms · 818513B · 11253a | 1.091 ms · 558960B · 6149a | 3.582 ms · 2570663B · 34797a | — | 1.231 µs · 600B · 17a |
| tail-ping-pong | 21.69 µs · 0B · 0a | 21.71 µs · 0B · 0a | 477 ns · 0B · 0a | 45.5× | — | 890.6 ns · 0B · 0a | 108.6 µs · 106112B · 2001a | 35.96 µs · 21856B · 85a | 108.4 µs · 13984B · 1726a | 119.5 µs · 14280B · 1731a | — | 567 µs · 348833B · 9016a |
| tail-sum | 21.69 µs · 0B · 0a | 21.53 µs · 0B · 0a | 667.3 ns · 0B · 0a | 32.5× | — | 302.6 ns · 0B · 0a | 108.7 µs · 106112B · 2001a | 35.8 µs · 21856B · 85a | 109.9 µs · 13984B · 1726a | 120.5 µs · 14280B · 1731a | — | 84.63 µs · 4608B · 1017a |
| typed-array-sum | 5.648 µs · 0B · 0a | 5.674 µs · 0B · 0a | 256.3 ns · 0B · 0a | 22× | 260.4 ns · 8B · 1a | 1.878 ns · 0B · 0a | 46.34 µs · 94208B · 513a | 8.736 µs · 4000B · 15a | 27.42 µs · 2080B · 238a | 17.64 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.9 µs · 18424B · 2046a | 106 µs · 18424B · 2046a | 1.349 µs · 18424B · 2046a | 78.5× | — | 356.3 ns · 0B · 0a | 107.1 µs · 107608B · 2188a | — | 1.028 ms · 447254B · 12735a | 451.6 µs · 199938B · 7772a | — | 102.1 µs · 13546B · 1317a |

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
