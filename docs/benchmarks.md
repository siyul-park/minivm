# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.906 µs · 0B · 0a | 8.881 µs · 0B · 0a | 5.334 µs · 0B · 0a | 1.67× | — | 2.292 µs · 1024B · 128a | 39.05 µs · 96289B · 388a | 17.69 µs · 14376B · 256a | 71.91 µs · 78016B · 770a | 14.54 µs · 5712B · 266a | — | 30.93 µs · 2308B · 276a |
| binary-trees | 1.969 ms · 768B · 8a | 1.976 ms · 768B · 8a | 598.7 µs · 768B · 8a | 3.29× | — | 299.2 µs · 201936B · 8414a | 3.923 ms · 1468183B · 62877a | 10.86 ms · 6995671B · 92703a | 9.179 ms · 5198695B · 69052a | 28.57 ms · 19457605B · 280714a | — | 29.3 ms · 15128172B · 446106a |
| branch-tree | 1.328 µs · 0B · 0a | 19.8 ns · 0B · 0a | 91.87 ns · 0B · 0a | 14.5× | 627.9 ns · 16B · 1a | 160.8 ns · 0B · 0a | 46.55 µs · 95384B · 660a | 15.31 µs · 2464B · 9a | 26.51 µs · 1992B · 196a | 24.28 µs · 2168B · 203a | — | 20.9 µs · 1640B · 219a |
| closure-counter | 5.543 µs · 64B · 2a | 5.51 µs · 64B · 2a | 910 ns · 64B · 2a | 6.09× | — | 40.12 ns · 0B · 0a | 42.29 µs · 92272B · 261a | 13.36 µs · 151B · 3a | 19.25 µs · 1264B · 13a | 83.77 µs · 58312B · 659a | — | 90.11 µs · 35629B · 922a |
| coroutine-gen | 78.85 µs · 128B · 2a | 79.46 µs · 128B · 2a | 78.74 µs · 128B · 2a | 1× | — | 42.19 µs · 208B · 7a | — | 339.5 µs · 149936B · 649a | 611.2 µs · 330650B · 6719a | 206.6 µs · 91800B · 3646a | — | — |
| fannkuch | 829.5 µs · 34608B · 1442a | 815.2 µs · 34608B · 1442a | 218.6 µs · 34608B · 1442a | 3.79× | — | 36.15 µs · 17280B · 720a | 1.984 ms · 456579B · 25621a | 1.569 ms · 443136B · 1460a | 19.57 ms · 14005351B · 164946a | 3.387 ms · 1367678B · 16944a | — | 4.799 ms · 2501428B · 88439a |
| fnv1a64 | 122.3 µs · 16400B · 2049a | 121.7 µs · 16400B · 2049a | 1.156 µs · 16400B · 2049a | 106× | — | 902.7 ns · 0B · 0a | 165.6 µs · 120808B · 3838a | — | 1.464 ms · 608257B · 18475a | 398.8 µs · 162921B · 7429a | — | 155.6 µs · 17282B · 2074a |
| host-call | 458 µs · 41752B · 3080a | 470.4 µs · 41752B · 3080a | 466.9 µs · 41752B · 3080a | 0.981× | — | 3.313 µs · 0B · 0a | 182.7 µs · 139264B · 3073a | 130.2 µs · 22536B · 1079a | 771.6 µs · 158048B · 14585a | 105.4 µs · 14920B · 1799a | — | 581.2 µs · 340637B · 9231a |
| i64-wide-fib | 27.99 ms · 2913456B · 364178a | 20.75 ms · 1942304B · 242785a | 681.1 µs · 16B · 1a | 41.1× | — | 239.2 µs · 0B · 0a | 24.84 µs · 90520B · 52a | — | 162.7 ms · 64193312B · 1942305a | 362.7 ms · 253472720B · 4248841a | — | 134 ms · 98686650B · 2138708a |
| indirect-recursive-fib | 1.189 ms · 0B · 0a | 1.185 ms · 0B · 0a | 60.52 µs · 0B · 0a | 19.6× | 99.13 µs · 8B · 1a | 35.14 µs · 0B · 0a | 2.096 ms · 319346B · 28655a | 1.942 ms · 704B · 2a | 2.551 ms · 4680B · 39a | 11.92 ms · 10158199B · 109494a | — | 24.74 ms · 13061338B · 394061a |
| iterative-fib | 1.133 µs · 0B · 0a | 1.073 µs · 0B · 0a | 79.91 ns · 0B · 0a | 14.2× | 85.39 ns · 8B · 1a | 11.92 ns · 0B · 0a | 25.59 µs · 90592B · 61a | 1.174 µs · 160B · 0a | 4.244 µs · 368B · 20a | 6.246 µs · 2448B · 88a | — | 6.16 µs · 944B · 81a |
| mandelbrot | 291.6 µs · 0B · 0a | 249.5 µs · 0B · 0a | 11.26 µs · 0B · 0a | 25.9× | — | 6.325 µs · 0B · 0a | 966.1 µs · 292345B · 25008a | 499.5 µs · 169408B · 661a | 8.395 ms · 5558657B · 104191a | 1.51 ms · 324978B · 23643a | — | 1.529 ms · 365401B · 22513a |
| map-ops | 71.81 µs · 8816B · 3a | 71.84 µs · 8816B · 3a | 11.3 µs · 8816B · 3a | 6.35× | — | 11.27 µs · 4904B · 3a | — | 282.9 µs · 114328B · 198a | 385.6 µs · 66728B · 4078a | — | — | 1.166 ms · 501520B · 15813a |
| mat-mul | 375.6 µs · 6216B · 6a | 375.3 µs · 6216B · 6a | 9.085 µs · 6216B · 6a | 41.3× | — | 5.877 µs · 6144B · 3a | 1.384 ms · 431714B · 34871a | 685.4 µs · 143168B · 478a | 1.231 ms · 61304B · 537a | 1.453 ms · 90712B · 9350a | — | 931.7 µs · 36614B · 6036a |
| n-body | 613.5 µs · 504B · 14a | 584.3 µs · 504B · 14a | 19.19 µs · 504B · 14a | 32× | — | 7.346 µs · 0B · 0a | 1.511 ms · 386897B · 35892a | 1.239 ms · 258914B · 2002a | 3.387 ms · 658436B · 81545a | 2.455 ms · 382715B · 34975a | — | 1.75 ms · 445459B · 20669a |
| n-queens | 429.5 µs · 120B · 6a | 429.1 µs · 120B · 6a | 31.58 µs · 120B · 6a | 13.6× | — | 6.006 µs · 0B · 0a | 966.9 µs · 234865B · 17784a | 575.4 µs · 14423B · 63a | 1.103 ms · 7424B · 35a | 1.453 ms · 410345B · 5147a | — | 2.039 ms · 766007B · 33371a |
| naive-checksum | 253.6 µs · 0B · 0a | 141.8 µs · 0B · 0a | 8.732 µs · 0B · 0a | 29× | — | 2.758 µs · 0B · 0a | 632.9 µs · 235753B · 18206a | 489.1 µs · 174768B · 682a | 882.8 µs · 155641B · 19402a | 802 µs · 163817B · 20409a | — | 313.7 µs · 8977B · 2071a |
| permutation-flips | 129.6 µs · 7680B · 128a | 129.3 µs · 7680B · 128a | 17.6 µs · 7680B · 128a | 7.36× | — | 1.878 ns · 0B · 0a | 575 µs · 292858B · 9856a | 240.4 µs · 78808B · 451a | 541 µs · 122504B · 765a | 500.6 µs · 111976B · 2368a | — | 1.056 µs · 528B · 13a |
| recursive-fib-20 | 716 µs · 0B · 0a | 716.3 µs · 0B · 0a | 47.41 µs · 0B · 0a | 15.1× | 42.7 µs · 8B · 1a | 21.55 µs · 0B · 0a | 1.957 ms · 319345B · 28655a | 2.172 ms · 704B · 2a | 2.961 ms · 4680B · 39a | 11.71 ms · 9807910B · 109494a | — | 11.43 ms · 8302714B · 192848a |
| recursive-fib-35 | 969 ms · 0B · 0a | 990.1 ms · 0B · 0a | 63.93 ms · 0B · 0a | 15.2× | 58.21 ms · 8B · 1a | 29.14 ms · 0B · 0a | 2.626 s · 312797552B · 39088168a | 2.976 s · 971008B · 3793a | 4.035 s · 375360B · 46373a | 16.25 s · 13378016352B · 149349987a | — | — |
| sieve | 20.33 µs · 1048B · 2a | 20.41 µs · 1048B · 2a | 982.2 ns · 1048B · 2a | 20.7× | 1.018 µs · 8B · 1a | 350.9 ns · 0B · 0a | 144.4 µs · 122504B · 1611a | 52.3 µs · 18415B · 44a | 84.58 µs · 1872B · 25a | 77.17 µs · 5704B · 30a | — | 81.73 µs · 4368B · 795a |
| sort-stress | 506.1 µs · 5136B · 512a | 508.2 µs · 5136B · 512a | 13.06 µs · 5136B · 512a | 38.7× | — | 5.949 µs · 1024B · 2a | 1.287 ms · 270945B · 19965a | 863.8 µs · 36567B · 365a | 1.805 ms · 49104B · 3621a | 1.786 ms · 23448B · 2034a | — | 932 µs · 17474B · 1708a |
| spectral-norm | 531.9 µs · 648B · 6a | 461 µs · 648B · 6a | 8.49 µs · 648B · 6a | 62.7× | — | 7.114 µs · 576B · 3a | 2.133 ms · 571371B · 54822a | 1.098 ms · 234783B · 925a | 2.536 ms · 275337B · 33729a | 4.844 ms · 2457132B · 52718a | — | 4.282 ms · 2448024B · 74233a |
| string-build | 745.2 µs · 85408B · 4107a | 734 µs · 85408B · 4107a | 614.9 µs · 85408B · 4107a | 1.21× | — | 435 µs · 855890B · 5001a | 2.593 ms · 2211271B · 36101a | 2.484 ms · 1078110B · 13859a | 3.178 ms · 1147387B · 26883a | 2.531 ms · 1326244B · 24469a | — | 3.137 ms · 2372785B · 41432a |
| string-compare | 1.088 ms · 21136B · 1284a | 1.086 ms · 21136B · 1284a | 224.7 µs · 21136B · 1284a | 4.84× | — | 64.97 µs · 9632B · 1585a | 1.698 ms · 296281B · 20528a | 1.147 ms · 59711B · 3431a | 2.327 ms · 50745B · 3848a | 1.836 ms · 209521B · 5520a | — | 2.41 ms · 503613B · 31846a |
| struct-tree-walk | 283 µs · 768B · 8a | 283.4 µs · 768B · 8a | 108.1 µs · 768B · 8a | 2.62× | — | 1.895 ns · 0B · 0a | 677.5 µs · 458378B · 5114a | 1.413 ms · 818512B · 11253a | 1.105 ms · 558960B · 6149a | 3.605 ms · 2570661B · 34797a | — | 1.269 µs · 600B · 17a |
| tail-ping-pong | 29.47 µs · 0B · 0a | 29.32 µs · 0B · 0a | 484.4 ns · 0B · 0a | 60.8× | — | 891.7 ns · 0B · 0a | 111.5 µs · 106112B · 2001a | 36.78 µs · 21856B · 85a | 114.2 µs · 13984B · 1726a | 119.3 µs · 14280B · 1731a | — | 584.2 µs · 348832B · 9016a |
| tail-sum | 29.37 µs · 0B · 0a | 29.37 µs · 0B · 0a | 671.9 ns · 0B · 0a | 43.7× | — | 300.9 ns · 0B · 0a | 113.4 µs · 106112B · 2001a | 36.71 µs · 21856B · 85a | 113.7 µs · 13984B · 1726a | 118.6 µs · 14280B · 1731a | — | 85.02 µs · 4608B · 1017a |
| typed-array-sum | 7.373 µs · 0B · 0a | 7.353 µs · 0B · 0a | 261.7 ns · 0B · 0a | 28.2× | 267.4 ns · 8B · 1a | 1.865 ns · 0B · 0a | 47.27 µs · 94208B · 513a | 8.536 µs · 4000B · 15a | 27.65 µs · 2080B · 238a | 17.66 µs · 2496B · 246a | — | — |
| xorshift-i64 | 113.6 µs · 18424B · 2046a | 114.2 µs · 18424B · 2046a | 1.436 µs · 18424B · 2046a | 79.1× | — | 361.4 ns · 0B · 0a | 106.3 µs · 107608B · 2188a | — | 1.031 ms · 447253B · 12735a | 446 µs · 199938B · 7772a | — | 102.7 µs · 13545B · 1317a |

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
