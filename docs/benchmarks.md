# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.216 µs · 0B · 0a | 8.205 µs · 0B · 0a | 5.404 µs · 0B · 0a | 1.52× | — | 2.211 µs · 1024B · 128a | 36.82 µs · 96288B · 388a | 17 µs · 14376B · 256a | 70.22 µs · 78016B · 770a | 14.93 µs · 5712B · 266a | — | 30.91 µs · 2308B · 276a |
| binary-trees | 1.706 ms · 768B · 8a | 1.702 ms · 768B · 8a | 621.2 µs · 768B · 8a | 2.75× | — | 286.6 µs · 201936B · 8414a | 3.839 ms · 1468185B · 62877a | 10.36 ms · 6995678B · 92703a | 9.096 ms · 5198706B · 69052a | 27.25 ms · 19457578B · 280714a | — | 29.4 ms · 15128172B · 446106a |
| branch-tree | 1.005 µs · 0B · 0a | 16.69 ns · 0B · 0a | 90.9 ns · 0B · 0a | 11.1× | 631.2 ns · 16B · 1a | 160.7 ns · 0B · 0a | 47.53 µs · 95384B · 660a | 15.39 µs · 2464B · 9a | 26.84 µs · 1992B · 196a | 24.36 µs · 2168B · 203a | — | 20.65 µs · 1640B · 219a |
| checked-sum | 5.116 ms · 0B · 0a | 4.734 ms · 0B · 0a | 239.4 µs · 0B · 0a | 21.4× | — | 88.12 µs · 0B · 0a | 15.73 ms · 4090051B · 499991a | — | 31.66 ms · 4780619B · 597520a | 17.96 ms · 3982819B · 497781a | — | 16.11 ms · 1600979B · 200022a |
| closure-counter | 5.144 µs · 64B · 2a | 5.157 µs · 64B · 2a | 899.7 ns · 64B · 2a | 5.72× | — | 40.52 ns · 0B · 0a | 39.63 µs · 92272B · 261a | 12.85 µs · 151B · 3a | 19.12 µs · 1264B · 13a | 79.05 µs · 58312B · 659a | — | 91.14 µs · 35628B · 922a |
| coroutine-gen | 58.89 µs · 128B · 2a | 58.16 µs · 128B · 2a | 58.06 µs · 128B · 2a | 1.01× | — | 42.02 µs · 208B · 7a | — | 334.2 µs · 149936B · 649a | 600.2 µs · 330650B · 6719a | 200.7 µs · 91800B · 3646a | — | — |
| fannkuch | 657.1 µs · 34608B · 1442a | 632.4 µs · 34608B · 1442a | 221.7 µs · 34608B · 1442a | 2.96× | — | 36.1 µs · 17280B · 720a | 2.02 ms · 456578B · 25621a | 1.54 ms · 443135B · 1460a | 19.15 ms · 14005360B · 164946a | 3.348 ms · 1367678B · 16944a | — | 4.732 ms · 2501442B · 88439a |
| fnv1a64 | 114.2 µs · 16400B · 2049a | 114.2 µs · 16400B · 2049a | 1.142 µs · 16400B · 2049a | 100× | — | 903.4 ns · 0B · 0a | 162.8 µs · 120808B · 3838a | — | 1.464 ms · 608256B · 18475a | 387.5 µs · 162921B · 7429a | — | 154.8 µs · 17282B · 2074a |
| host-call | 466.8 µs · 41752B · 3080a | 476.9 µs · 41752B · 3080a | 472.5 µs · 41752B · 3080a | 0.988× | — | 3.317 µs · 0B · 0a | 179.5 µs · 139264B · 3073a | 131.1 µs · 22536B · 1079a | 801.1 µs · 158049B · 14585a | 107.8 µs · 14920B · 1799a | — | 573.3 µs · 340636B · 9231a |
| i64-wide-fib | 26.44 ms · 2913456B · 364178a | 19.85 ms · 1942304B · 242785a | 682.3 µs · 16B · 1a | 38.8× | — | 239.3 µs · 0B · 0a | 21.99 µs · 90520B · 52a | — | 159.9 ms · 64193352B · 1942306a | 345.7 ms · 253472768B · 4248841a | — | 127.8 ms · 98686581B · 2138708a |
| indirect-recursive-fib | 976.9 µs · 0B · 0a | 976 µs · 0B · 0a | 60.61 µs · 0B · 0a | 16.1× | 99.36 µs · 8B · 1a | 35.34 µs · 0B · 0a | 2.076 ms · 319345B · 28655a | 1.956 ms · 703B · 2a | 2.558 ms · 4680B · 39a | 11.47 ms · 10158179B · 109494a | — | 24.5 ms · 13061340B · 394061a |
| iterative-fib | 888.5 ns · 0B · 0a | 880.9 ns · 0B · 0a | 80.38 ns · 0B · 0a | 11.1× | 85.41 ns · 8B · 1a | 12.49 ns · 0B · 0a | 23.98 µs · 90592B · 61a | 1.16 µs · 160B · 0a | 4.258 µs · 368B · 20a | 6.146 µs · 2448B · 88a | — | 6.13 µs · 944B · 81a |
| mandelbrot | 228.5 µs · 0B · 0a | 190.7 µs · 0B · 0a | 11.3 µs · 0B · 0a | 20.2× | — | 6.362 µs · 0B · 0a | 964.9 µs · 292345B · 25008a | 486.9 µs · 169408B · 661a | 7.983 ms · 5558647B · 104191a | 1.493 ms · 324979B · 23643a | — | 1.518 ms · 365405B · 22513a |
| map-churn | 2.454 ms · 786608B · 49a | 2.455 ms · 786608B · 49a | 646.6 µs · 786608B · 49a | 3.8× | — | 687.3 µs · 19024B · 5a | — | 11.68 ms · 7213836B · 6564a | 15.6 ms · 2369304B · 176707a | — | — | 54.26 ms · 24395144B · 725811a |
| map-iter | 3.056 ms · 249040B · 24645a | 3.051 ms · 249040B · 24645a | 2.989 ms · 249040B · 24645a | 1.02× | — | 537 µs · 19024B · 5a | — | 12.41 ms · 6177859B · 26325a | 22.06 ms · 13957105B · 201529a | — | — | 5.973 ms · 972940B · 93724a |
| map-ops | 61.17 µs · 12976B · 4a | 61.01 µs · 12976B · 4a | 11.39 µs · 12976B · 4a | 5.37× | — | 10.92 µs · 4904B · 3a | — | 276 µs · 114327B · 198a | 387.7 µs · 66728B · 4078a | — | — | 1.195 ms · 501525B · 15813a |
| map-string | 6.569 ms · 174184B · 9244a | 6.606 ms · 174184B · 9244a | 2.095 ms · 618496B · 13044a | 3.14× | — | 1.116 ms · 52632B · 2112a | 8.307 ms · 1463603B · 126292a | 9.487 ms · 967168B · 9917a | 16.05 ms · 590608B · 59508a | 8.813 ms · 1037280B · 80209a | — | 9.526 ms · 1281219B · 94103a |
| mat-mul | 313.1 µs · 6216B · 6a | 312.3 µs · 6216B · 6a | 8.56 µs · 6216B · 6a | 36.6× | — | 5.467 µs · 6144B · 3a | 1.381 ms · 431714B · 34871a | 683.2 µs · 143168B · 478a | 1.207 ms · 61304B · 537a | 1.466 ms · 90713B · 9350a | — | 932.8 µs · 36614B · 6036a |
| n-body | 496.6 µs · 504B · 14a | 413.4 µs · 504B · 14a | 18.97 µs · 504B · 14a | 26.2× | — | 7.366 µs · 0B · 0a | 1.504 ms · 386897B · 35892a | 1.219 ms · 258914B · 2002a | 3.31 ms · 658434B · 81545a | 2.44 ms · 382714B · 34975a | — | 1.749 ms · 445464B · 20669a |
| n-queens | 276.8 µs · 120B · 6a | 280.4 µs · 120B · 6a | 31.84 µs · 120B · 6a | 8.69× | — | 6.025 µs · 0B · 0a | 937.5 µs · 234864B · 17784a | 569.5 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.422 ms · 410345B · 5147a | — | 1.999 ms · 766005B · 33371a |
| naive-checksum | 190.1 µs · 0B · 0a | 108.3 µs · 0B · 0a | 8.745 µs · 0B · 0a | 21.7× | — | 2.763 µs · 0B · 0a | 634.3 µs · 235753B · 18206a | 486.2 µs · 174768B · 682a | 874 µs · 155640B · 19402a | 812 µs · 163816B · 20409a | — | 313.4 µs · 8977B · 2071a |
| permutation-flips | 104.6 µs · 7680B · 128a | 103.8 µs · 7680B · 128a | 16.92 µs · 7680B · 128a | 6.18× | — | 1.866 ns · 0B · 0a | 558.1 µs · 292857B · 9856a | 234.4 µs · 78808B · 451a | 527.9 µs · 122504B · 765a | 494.9 µs · 111976B · 2368a | — | 1.004 µs · 528B · 13a |
| recursive-fib-20 | 582.5 µs · 0B · 0a | 584.1 µs · 0B · 0a | 47.58 µs · 0B · 0a | 12.2× | 42.78 µs · 8B · 1a | 21.55 µs · 0B · 0a | 1.948 ms · 319346B · 28655a | 2.154 ms · 704B · 2a | 2.971 ms · 4680B · 39a | 11.26 ms · 9807914B · 109494a | — | 10.99 ms · 8302728B · 192848a |
| recursive-fib-35 | 797.3 ms · 0B · 0a | 791.7 ms · 0B · 0a | 63.94 ms · 0B · 0a | 12.5× | 58.25 ms · 8B · 1a | 29.19 ms · 0B · 0a | 2.607 s · 312797424B · 39088170a | 2.942 s · 971008B · 3793a | 4.037 s · 375376B · 46373a | 15.44 s · 13378017776B · 149349960a | — | — |
| sieve | 15.22 µs · 1048B · 2a | 15.26 µs · 1048B · 2a | 928.3 ns · 1048B · 2a | 16.4× | 1.035 µs · 8B · 1a | 372.2 ns · 0B · 0a | 137.5 µs · 122504B · 1611a | 50.97 µs · 18416B · 44a | 84.31 µs · 1872B · 25a | 77.25 µs · 5704B · 30a | — | 81.66 µs · 4368B · 795a |
| sort-stress | 388.8 µs · 5136B · 512a | 369.8 µs · 5136B · 512a | 12.81 µs · 5136B · 512a | 30.4× | — | 5.333 µs · 1024B · 2a | 1.301 ms · 270945B · 19965a | 847.6 µs · 36568B · 365a | 1.789 ms · 49104B · 3621a | 1.799 ms · 23448B · 2034a | — | 930.2 µs · 17474B · 1708a |
| spectral-norm | 429.6 µs · 648B · 6a | 346.6 µs · 648B · 6a | 8.62 µs · 648B · 6a | 49.8× | — | 7.074 µs · 576B · 3a | 2.084 ms · 571372B · 54822a | 1.083 ms · 234784B · 925a | 2.494 ms · 275337B · 33729a | 4.698 ms · 2457132B · 52718a | — | 4.16 ms · 2447997B · 74233a |
| string-build | 617 µs · 85408B · 4107a | 602.4 µs · 85408B · 4107a | 478.9 µs · 85408B · 4107a | 1.29× | — | 360.2 µs · 855889B · 5001a | 2.422 ms · 2211274B · 36101a | 2.317 ms · 1078111B · 13859a | 3.185 ms · 1147383B · 26883a | 2.478 ms · 1326241B · 24469a | — | 3.085 ms · 2372798B · 41432a |
| string-compare | 1.004 ms · 21136B · 1284a | 1.002 ms · 21136B · 1284a | 219.4 µs · 21136B · 1284a | 4.57× | — | 65.38 µs · 9632B · 1585a | 1.692 ms · 296282B · 20528a | 1.134 ms · 59712B · 3431a | 2.333 ms · 50744B · 3848a | 1.807 ms · 209521B · 5520a | — | 2.378 ms · 503616B · 31846a |
| struct-tree-walk | 258.3 µs · 768B · 8a | 258.3 µs · 768B · 8a | 111.8 µs · 768B · 8a | 2.31× | — | 1.867 ns · 0B · 0a | 644.8 µs · 458379B · 5114a | 1.326 ms · 818511B · 11253a | 1.082 ms · 558961B · 6149a | 3.426 ms · 2570661B · 34797a | — | 1.211 µs · 600B · 17a |
| tail-ping-pong | 21.64 µs · 0B · 0a | 21.6 µs · 0B · 0a | 477.7 ns · 0B · 0a | 45.3× | — | 892.4 ns · 0B · 0a | 108.9 µs · 106112B · 2001a | 35.97 µs · 21855B · 85a | 111.3 µs · 13984B · 1726a | 120.3 µs · 14280B · 1731a | — | 560.1 µs · 348833B · 9016a |
| tail-sum | 21.71 µs · 0B · 0a | 21.8 µs · 0B · 0a | 669.5 ns · 0B · 0a | 32.4× | — | 303.2 ns · 0B · 0a | 107.5 µs · 106112B · 2001a | 36.17 µs · 21855B · 85a | 110.9 µs · 13984B · 1726a | 119.3 µs · 14280B · 1731a | — | 84.62 µs · 4608B · 1017a |
| typed-array-sum | 5.709 µs · 0B · 0a | 5.716 µs · 0B · 0a | 263.3 ns · 0B · 0a | 21.7× | 260.7 ns · 8B · 1a | 1.879 ns · 0B · 0a | 43.9 µs · 94208B · 513a | 8.311 µs · 4000B · 15a | 27.53 µs · 2080B · 238a | 17.68 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.4 µs · 18424B · 2046a | 107 µs · 18424B · 2046a | 1.328 µs · 18424B · 2046a | 80.1× | — | 356.7 ns · 0B · 0a | 102.8 µs · 107608B · 2188a | — | 992.4 µs · 447253B · 12735a | 427.1 µs · 199937B · 7772a | — | 102.2 µs · 13545B · 1317a |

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
