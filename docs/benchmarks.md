# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.244 µs · 0B · 0a | 8.272 µs · 0B · 0a | 5.203 µs · 0B · 0a | 1.58× | — | 2.222 µs · 1024B · 128a | 36.63 µs · 96288B · 388a | 17.04 µs · 14376B · 256a | 71.43 µs · 78016B · 770a | 14.4 µs · 5712B · 266a | — | 31.15 µs · 2308B · 276a |
| any-add-fused | 5.792 ms · 0B · 0a | 5.749 ms · 0B · 0a | 145.7 µs · 0B · 0a | 39.7× | — | 42.86 µs · 0B · 0a | — | — | — | — | — | 14.42 ms · 1600925B · 200021a |
| any-add-split | 8.171 ms · 0B · 0a | 5.772 ms · 0B · 0a | 145.8 µs · 0B · 0a | 56× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.47 ms · 1600990B · 200021a |
| binary-trees | 1.724 ms · 768B · 8a | 1.73 ms · 768B · 8a | 610.2 µs · 768B · 8a | 2.82× | — | 283.3 µs · 201936B · 8414a | 3.912 ms · 1468184B · 62877a | 10.35 ms · 6995684B · 92703a | 8.84 ms · 5198696B · 69052a | 26.95 ms · 19457620B · 280714a | — | 28.87 ms · 15128166B · 446106a |
| branch-tree | 990.3 ns · 0B · 0a | 17.11 ns · 0B · 0a | 89.96 ns · 0B · 0a | 11× | 625.3 ns · 16B · 1a | 160.8 ns · 0B · 0a | 44.82 µs · 95384B · 660a | 15.07 µs · 2463B · 9a | 26.31 µs · 1992B · 196a | 24.4 µs · 2168B · 203a | — | 20.63 µs · 1640B · 219a |
| checked-sum | 5.084 ms · 0B · 0a | 4.719 ms · 0B · 0a | 238.5 µs · 0B · 0a | 21.3× | — | 88 µs · 0B · 0a | 15.59 ms · 4090055B · 499991a | — | 31.25 ms · 4780619B · 597520a | 17.69 ms · 3982817B · 497781a | — | 16.09 ms · 1600971B · 200022a |
| closure-counter | 5.221 µs · 64B · 2a | 5.181 µs · 64B · 2a | 930.3 ns · 64B · 2a | 5.61× | — | 40.13 ns · 0B · 0a | 41.09 µs · 92272B · 261a | 13.16 µs · 151B · 3a | 19.24 µs · 1264B · 13a | 79.65 µs · 58312B · 659a | — | 90.41 µs · 35629B · 922a |
| coroutine-gen | 55.99 µs · 128B · 2a | 56.47 µs · 128B · 2a | 56.19 µs · 128B · 2a | 0.996× | — | 43.23 µs · 208B · 7a | — | 326.8 µs · 149936B · 649a | 604.8 µs · 330649B · 6719a | 201.8 µs · 91800B · 3646a | — | — |
| fannkuch | 657.9 µs · 34608B · 1442a | 621.3 µs · 34608B · 1442a | 201.7 µs · 34608B · 1442a | 3.26× | — | 35.74 µs · 17280B · 720a | 2.014 ms · 456578B · 25621a | 1.539 ms · 443136B · 1460a | 19.01 ms · 14005363B · 164946a | 3.333 ms · 1367678B · 16944a | — | 4.74 ms · 2501442B · 88439a |
| fnv1a64 | 115.1 µs · 16400B · 2049a | 115.7 µs · 16400B · 2049a | 1.138 µs · 16400B · 2049a | 101× | — | 902.3 ns · 0B · 0a | 162.8 µs · 120808B · 3838a | — | 1.478 ms · 608252B · 18475a | 392.5 µs · 162921B · 7429a | — | 153.5 µs · 17282B · 2074a |
| host-call | 79.41 µs · 0B · 0a | 79.63 µs · 0B · 0a | 79.73 µs · 0B · 0a | 0.996× | — | 3.311 µs · 0B · 0a | 178.9 µs · 139264B · 3073a | 130.4 µs · 22536B · 1079a | 791.5 µs · 158048B · 14585a | 107.8 µs · 14920B · 1799a | — | 581.7 µs · 340637B · 9231a |
| i64-wide-fib | 26.73 ms · 2913456B · 364178a | 20.32 ms · 1942304B · 242785a | 680.1 µs · 16B · 1a | 39.3× | — | 239.4 µs · 0B · 0a | 23.21 µs · 90520B · 52a | — | 158.5 ms · 64193384B · 1942306a | 340.4 ms · 253473008B · 4248843a | — | 129.5 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 972.3 µs · 0B · 0a | 973 µs · 0B · 0a | 60.45 µs · 0B · 0a | 16.1× | 99.13 µs · 8B · 1a | 34.75 µs · 0B · 0a | 2.076 ms · 319345B · 28655a | 1.944 ms · 704B · 2a | 2.564 ms · 4680B · 39a | 11.44 ms · 10158192B · 109494a | — | 24.03 ms · 13061324B · 394061a |
| iterative-fib | 884.4 ns · 0B · 0a | 878.5 ns · 0B · 0a | 81.89 ns · 0B · 0a | 10.8× | 85.19 ns · 8B · 1a | 11.9 ns · 0B · 0a | 24.47 µs · 90592B · 61a | 1.144 µs · 160B · 0a | 4.236 µs · 368B · 20a | 6.172 µs · 2448B · 88a | — | 6.138 µs · 944B · 81a |
| mandelbrot | 227.3 µs · 0B · 0a | 191.4 µs · 0B · 0a | 11.21 µs · 0B · 0a | 20.3× | — | 6.32 µs · 0B · 0a | 965.9 µs · 292345B · 25008a | 484.8 µs · 169408B · 661a | 8.076 ms · 5558649B · 104191a | 1.508 ms · 324977B · 23643a | — | 1.546 ms · 365408B · 22513a |
| map-churn | 2.521 ms · 786608B · 49a | 2.509 ms · 786608B · 49a | 704.4 µs · 786608B · 49a | 3.58× | — | 688.5 µs · 19024B · 5a | — | 11.54 ms · 7213821B · 6563a | 16.23 ms · 2369304B · 176707a | — | — | 53.22 ms · 24395146B · 725811a |
| map-iter | 3.039 ms · 249040B · 24645a | 3.045 ms · 249040B · 24645a | 3.036 ms · 249040B · 24645a | 1× | — | 537.6 µs · 19024B · 5a | — | 12.7 ms · 6177876B · 26325a | 22.64 ms · 13957120B · 201529a | — | — | 5.955 ms · 972958B · 93724a |
| map-ops | 61.46 µs · 12976B · 4a | 60.92 µs · 12976B · 4a | 11.83 µs · 12976B · 4a | 5.19× | — | 11.14 µs · 4904B · 3a | — | 281.9 µs · 114327B · 198a | 390 µs · 66728B · 4078a | — | — | 1.135 ms · 501522B · 15813a |
| map-string | 6.553 ms · 174184B · 9244a | 6.551 ms · 174184B · 9244a | 2.049 ms · 612296B · 11608a | 3.2× | — | 1.118 ms · 52632B · 2112a | 8.291 ms · 1463605B · 126292a | 9.48 ms · 967134B · 9917a | 16.45 ms · 590598B · 59508a | 8.769 ms · 1037316B · 80210a | — | 9.349 ms · 1281239B · 94104a |
| mat-mul | 313.8 µs · 6216B · 6a | 312.7 µs · 6216B · 6a | 8.606 µs · 6216B · 6a | 36.5× | — | 5.553 µs · 6144B · 3a | 1.379 ms · 431714B · 34871a | 657.2 µs · 143168B · 478a | 1.209 ms · 61304B · 537a | 1.463 ms · 90713B · 9350a | — | 920.4 µs · 36616B · 6036a |
| n-body | 501.7 µs · 504B · 14a | 416.2 µs · 504B · 14a | 18.73 µs · 504B · 14a | 26.8× | — | 7.351 µs · 0B · 0a | 1.525 ms · 386898B · 35892a | 1.226 ms · 258913B · 2002a | 3.315 ms · 658436B · 81545a | 2.445 ms · 382714B · 34975a | — | 1.747 ms · 445467B · 20669a |
| n-queens | 276.4 µs · 120B · 6a | 320.4 µs · 120B · 6a | 31.34 µs · 120B · 6a | 8.82× | — | 6.007 µs · 0B · 0a | 969.9 µs · 234865B · 17784a | 568.1 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.427 ms · 410345B · 5147a | — | 2.017 ms · 766003B · 33371a |
| naive-checksum | 190.1 µs · 0B · 0a | 108.3 µs · 0B · 0a | 8.736 µs · 0B · 0a | 21.8× | — | 2.758 µs · 0B · 0a | 625.2 µs · 235753B · 18206a | 471.6 µs · 174768B · 682a | 877 µs · 155640B · 19402a | 782.1 µs · 163816B · 20409a | — | 311.6 µs · 8976B · 2071a |
| permutation-flips | 104.1 µs · 7680B · 128a | 103.5 µs · 7680B · 128a | 16.7 µs · 7680B · 128a | 6.24× | — | 1.865 ns · 0B · 0a | 564.5 µs · 292857B · 9856a | 235.2 µs · 78808B · 451a | 540.5 µs · 122504B · 765a | 494.9 µs · 111976B · 2368a | — | 1.022 µs · 528B · 13a |
| recursive-fib-20 | 574 µs · 0B · 0a | 580.5 µs · 0B · 0a | 47.14 µs · 0B · 0a | 12.2× | 42.77 µs · 8B · 1a | 21.45 µs · 0B · 0a | 1.943 ms · 319345B · 28655a | 2.164 ms · 704B · 2a | 2.991 ms · 4680B · 39a | 11.56 ms · 9807929B · 109494a | — | 10.68 ms · 8302667B · 192847a |
| recursive-fib-35 | 804.3 ms · 0B · 0a | 790.4 ms · 0B · 0a | 64.11 ms · 0B · 0a | 12.5× | 58.2 ms · 8B · 1a | 29 ms · 0B · 0a | 2.567 s · 312797376B · 39088167a | 2.948 s · 971008B · 3793a | 4.069 s · 375360B · 46373a | 15.7 s · 13378019104B · 149350001a | — | — |
| sieve | 15.12 µs · 1048B · 2a | 15.05 µs · 1048B · 2a | 940.5 ns · 1048B · 2a | 16.1× | 1.026 µs · 8B · 1a | 350.6 ns · 0B · 0a | 140.2 µs · 122504B · 1611a | 51.22 µs · 18416B · 44a | 83.79 µs · 1872B · 25a | 76.85 µs · 5704B · 30a | — | 81.47 µs · 4368B · 795a |
| sort-stress | 411.2 µs · 5136B · 512a | 372.5 µs · 5136B · 512a | 12.91 µs · 5136B · 512a | 31.8× | — | 5.844 µs · 1024B · 2a | 1.294 ms · 270945B · 19965a | 852.5 µs · 36568B · 365a | 1.802 ms · 49104B · 3621a | 1.773 ms · 23448B · 2034a | — | 927.4 µs · 17475B · 1708a |
| spectral-norm | 427.2 µs · 648B · 6a | 344.4 µs · 648B · 6a | 8.729 µs · 648B · 6a | 48.9× | — | 7.05 µs · 576B · 3a | 2.098 ms · 571370B · 54822a | 1.09 ms · 234783B · 925a | 2.456 ms · 275337B · 33729a | 4.646 ms · 2457133B · 52718a | — | 4.207 ms · 2448017B · 74233a |
| string-build | 604.8 µs · 85408B · 4107a | 596.8 µs · 85408B · 4107a | 514.8 µs · 85408B · 4107a | 1.17× | — | 365.6 µs · 855891B · 5001a | 2.488 ms · 2211272B · 36101a | 2.331 ms · 1078110B · 13859a | 3.209 ms · 1147383B · 26883a | 2.521 ms · 1326243B · 24469a | — | 3.139 ms · 2372789B · 41432a |
| string-compare | 995.7 µs · 21136B · 1284a | 993.7 µs · 21136B · 1284a | 213.4 µs · 21136B · 1284a | 4.67× | — | 63.04 µs · 9632B · 1585a | 1.677 ms · 296283B · 20528a | 1.133 ms · 59712B · 3431a | 2.329 ms · 50744B · 3848a | 1.848 ms · 209521B · 5520a | — | 2.364 ms · 503611B · 31846a |
| struct-tree-walk | 260.4 µs · 768B · 8a | 260.2 µs · 768B · 8a | 111.7 µs · 768B · 8a | 2.33× | — | 1.865 ns · 0B · 0a | 648.7 µs · 458378B · 5114a | 1.343 ms · 818512B · 11253a | 1.088 ms · 558961B · 6149a | 3.431 ms · 2570664B · 34797a | — | 1.181 µs · 600B · 17a |
| tail-ping-pong | 21.67 µs · 0B · 0a | 21.57 µs · 0B · 0a | 473.5 ns · 0B · 0a | 45.8× | — | 891.1 ns · 0B · 0a | 110.1 µs · 106112B · 2001a | 36.65 µs · 21856B · 85a | 110.4 µs · 13984B · 1726a | 118.1 µs · 14280B · 1731a | — | 551.1 µs · 348834B · 9016a |
| tail-sum | 21.74 µs · 0B · 0a | 21.59 µs · 0B · 0a | 676.2 ns · 0B · 0a | 32.2× | — | 300.8 ns · 0B · 0a | 109.6 µs · 106112B · 2001a | 36.08 µs · 21856B · 85a | 110.9 µs · 13984B · 1726a | 118.3 µs · 14280B · 1731a | — | 85.26 µs · 4608B · 1017a |
| typed-array-sum | 5.624 µs · 0B · 0a | 5.621 µs · 0B · 0a | 256.8 ns · 0B · 0a | 21.9× | 266.6 ns · 8B · 1a | 1.864 ns · 0B · 0a | 46.24 µs · 94208B · 513a | 8.319 µs · 4000B · 15a | 26.73 µs · 2080B · 238a | 17.14 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.9 µs · 18424B · 2046a | 103.9 µs · 18424B · 2046a | 1.344 µs · 18424B · 2046a | 77.3× | — | 361.4 ns · 0B · 0a | 104.6 µs · 107608B · 2188a | — | 977.9 µs · 447252B · 12735a | 431.3 µs · 199938B · 7772a | — | 101.3 µs · 13545B · 1317a |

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
