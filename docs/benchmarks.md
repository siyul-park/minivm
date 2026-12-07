# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.394 µs · 0B · 0a | 6.354 µs · 0B · 0a | 3.906 µs · 0B · 0a | 1.64× | — | 1.868 µs · 1024B · 128a | 26.38 µs · 96288B · 388a | 13.6 µs · 14376B · 256a | 55.34 µs · 78016B · 770a | 10.61 µs · 5712B · 266a | — | 23.32 µs · 2308B · 276a |
| any-add-fused | 4.655 ms · 0B · 0a | 4.664 ms · 0B · 0a | 118.2 µs · 0B · 0a | 39.4× | — | 31.38 µs · 0B · 0a | — | — | — | — | — | 9.886 ms · 1600906B · 200021a |
| any-add-split | 6.445 ms · 0B · 0a | 4.624 ms · 0B · 0a | 115.7 µs · 0B · 0a | 55.7× | — | 31.38 µs · 0B · 0a | — | — | — | — | — | 9.843 ms · 1600890B · 200020a |
| binary-trees | 1.206 ms · 768B · 8a | 1.201 ms · 768B · 8a | 450.4 µs · 768B · 8a | 2.68× | — | 233.9 µs · 201936B · 8414a | 2.954 ms · 1468185B · 62877a | 8.356 ms · 6995675B · 92703a | 6.987 ms · 5198697B · 69052a | 21.01 ms · 19457603B · 280714a | — | 22.55 ms · 15128164B · 446106a |
| branch-tree | 822.5 ns · 0B · 0a | 12.14 ns · 0B · 0a | 77.12 ns · 0B · 0a | 10.7× | 641.8 ns · 16B · 1a | 109.7 ns · 0B · 0a | 34.44 µs · 95384B · 660a | 11.17 µs · 2464B · 9a | 20.4 µs · 1992B · 196a | 17.31 µs · 2168B · 203a | — | 14.54 µs · 1640B · 219a |
| checked-sum | 4.062 ms · 0B · 0a | 3.766 ms · 0B · 0a | 255.4 µs · 0B · 0a | 15.9× | — | 70.35 µs · 0B · 0a | 12.61 ms · 4090055B · 499991a | — | 24.21 ms · 4780619B · 597520a | 12.9 ms · 3982816B · 497781a | — | 11.17 ms · 1600971B · 200022a |
| closure-counter | 4.349 µs · 64B · 2a | 4.365 µs · 64B · 2a | 677.1 ns · 64B · 2a | 6.42× | — | 53.08 ns · 0B · 0a | 30.88 µs · 92272B · 261a | 11.18 µs · 152B · 3a | 14.03 µs · 1264B · 13a | 57.51 µs · 58312B · 659a | — | 71.71 µs · 35629B · 922a |
| coroutine-gen | 41.07 µs · 240B · 3a | 41.19 µs · 240B · 3a | 41.05 µs · 240B · 3a | 1× | — | 43.41 µs · 208B · 7a | — | 244.2 µs · 149936B · 649a | 447.2 µs · 330650B · 6719a | 141.6 µs · 91800B · 3646a | — | — |
| fannkuch | 520.7 µs · 34608B · 1442a | 503.6 µs · 34608B · 1442a | 125.7 µs · 34608B · 1442a | 4.14× | — | 25.53 µs · 17280B · 720a | 1.551 ms · 456578B · 25621a | 1.219 ms · 443136B · 1460a | 14.5 ms · 14005347B · 164946a | 2.483 ms · 1367679B · 16944a | — | 3.433 ms · 2501425B · 88439a |
| fnv1a64 | 86.65 µs · 16400B · 2049a | 86.35 µs · 16400B · 2049a | 1.133 µs · 16400B · 2049a | 76.5× | — | 954 ns · 0B · 0a | 122.7 µs · 120808B · 3838a | — | 1.08 ms · 608258B · 18475a | 267.5 µs · 162921B · 7429a | — | 105.2 µs · 17282B · 2074a |
| host-call | 61.16 µs · 0B · 0a | 61.04 µs · 0B · 0a | 61.23 µs · 0B · 0a | 0.999× | — | 3.515 µs · 0B · 0a | 126.6 µs · 139264B · 3073a | 95.88 µs · 22536B · 1079a | 545.8 µs · 158049B · 14585a | 78.94 µs · 14920B · 1799a | — | 430.5 µs · 340636B · 9231a |
| i64-wide-fib | 18.17 ms · 2913440B · 364178a | 13.9 ms · 1942288B · 242785a | 451 µs · 16B · 1a | 40.3× | — | 248.9 µs · 0B · 0a | 17.76 µs · 90520B · 52a | — | 110.7 ms · 64193381B · 1942306a | 252.4 ms · 253472904B · 4248840a | — | 96.31 ms · 98686716B · 2138709a |
| indirect-recursive-fib | 723.8 µs · 0B · 0a | 727.8 µs · 0B · 0a | 43.77 µs · 0B · 0a | 16.5× | 80.22 µs · 8B · 1a | 29.01 µs · 0B · 0a | 1.458 ms · 319345B · 28655a | 1.599 ms · 704B · 2a | 1.802 ms · 4680B · 39a | 8.602 ms · 10158195B · 109494a | — | 18.31 ms · 13061338B · 394061a |
| iterative-fib | 719.4 ns · 0B · 0a | 714.7 ns · 0B · 0a | 65.67 ns · 0B · 0a | 11× | 77.14 ns · 8B · 1a | 14.26 ns · 0B · 0a | 19.34 µs · 90592B · 61a | 882.4 ns · 159B · 0a | 3.337 µs · 368B · 20a | 4.419 µs · 2448B · 88a | — | 4.333 µs · 944B · 81a |
| mandelbrot | 192.1 µs · 0B · 0a | 158.3 µs · 0B · 0a | 10.52 µs · 0B · 0a | 18.3× | — | 6.339 µs · 0B · 0a | 740.4 µs · 292345B · 25008a | 368.8 µs · 169408B · 661a | 6.097 ms · 5558654B · 104191a | 1.108 ms · 324978B · 23643a | — | 977.1 µs · 365393B · 22513a |
| map-churn | 1.951 ms · 786608B · 49a | 1.951 ms · 786608B · 49a | 548.6 µs · 786608B · 49a | 3.56× | — | 534.3 µs · 19024B · 5a | — | 8.822 ms · 7213813B · 6563a | 11.75 ms · 2369293B · 176707a | — | — | 39.9 ms · 24395100B · 725811a |
| map-items | 1.932 ms · 163232B · 4228a | 1.878 ms · 163232B · 4228a | 587 µs · 169984B · 4580a | 3.29× | — | 274.9 µs · 57584B · 929a | 5.172 ms · 4080463B · 69972a | — | 74.86 ms · 82246939B · 954372a | 6.228 ms · 3412883B · 134877a | — | 5.012 ms · 1747156B · 139269a |
| map-iter | 1.358 ms · 58320B · 101a | 1.356 ms · 58320B · 101a | 209.7 µs · 58320B · 101a | 6.48× | — | 392 µs · 19024B · 5a | — | 9.426 ms · 6177871B · 26325a | 16.2 ms · 13957124B · 201529a | — | — | 4.408 ms · 972925B · 93724a |
| map-ops | 51.45 µs · 12976B · 4a | 51.39 µs · 12976B · 4a | 10.37 µs · 12976B · 4a | 4.96× | — | 8.607 µs · 4904B · 3a | — | 211 µs · 114327B · 198a | 278.8 µs · 66728B · 4078a | — | — | 835 µs · 501514B · 15813a |
| map-string | 5.03 ms · 174184B · 9244a | 4.922 ms · 174184B · 9244a | 1.429 ms · 533856B · 11094a | 3.52× | — | 839.3 µs · 52632B · 2112a | 6.445 ms · 1463604B · 126292a | 7.49 ms · 967132B · 9917a | 12.33 ms · 590599B · 59508a | 6.308 ms · 1037301B · 80209a | — | 6.626 ms · 1281188B · 94103a |
| mat-mul | 250.2 µs · 6216B · 6a | 250.5 µs · 6216B · 6a | 7.281 µs · 6216B · 6a | 34.4× | — | 4.23 µs · 6144B · 3a | 1.045 ms · 431715B · 34871a | 500.3 µs · 143168B · 478a | 870.7 µs · 61304B · 537a | 1.058 ms · 90712B · 9350a | — | 618.8 µs · 36613B · 6036a |
| n-body | 399.4 µs · 504B · 14a | 336.6 µs · 504B · 14a | 13.99 µs · 504B · 14a | 28.5× | — | 5.805 µs · 0B · 0a | 1.105 ms · 386898B · 35892a | 853.2 µs · 258913B · 2002a | 2.397 ms · 658436B · 81545a | 1.751 ms · 382714B · 34975a | — | 1.194 ms · 445465B · 20669a |
| n-queens | 225.8 µs · 120B · 6a | 256.5 µs · 120B · 6a | 22.61 µs · 120B · 6a | 9.99× | — | 4.33 µs · 0B · 0a | 740.9 µs · 234865B · 17784a | 439.5 µs · 14423B · 63a | 857.6 µs · 7424B · 35a | 1.063 ms · 410346B · 5147a | — | 1.432 ms · 765999B · 33371a |
| naive-checksum | 163.3 µs · 0B · 0a | 94.43 µs · 0B · 0a | 10.14 µs · 0B · 0a | 16.1× | — | 2.577 µs · 0B · 0a | 467.5 µs · 235753B · 18206a | 394.1 µs · 174768B · 682a | 644 µs · 155640B · 19402a | 579.1 µs · 163816B · 20409a | — | 232.5 µs · 8977B · 2071a |
| permutation-flips | 85.46 µs · 7680B · 128a | 84.83 µs · 7680B · 128a | 13.3 µs · 7680B · 128a | 6.42× | — | 2.074 ns · 0B · 0a | 424.8 µs · 292858B · 9856a | 178.2 µs · 78808B · 451a | 379.9 µs · 122504B · 765a | 370.7 µs · 111976B · 2368a | — | 777.4 ns · 528B · 13a |
| recursive-fib-20 | 426.4 µs · 0B · 0a | 441.1 µs · 0B · 0a | 30.54 µs · 0B · 0a | 14× | 43.17 µs · 8B · 1a | 22.47 µs · 0B · 0a | 1.411 ms · 319345B · 28655a | 1.589 ms · 704B · 2a | 1.984 ms · 4680B · 39a | 8.631 ms · 9807924B · 109494a | — | 8.422 ms · 8302699B · 192848a |
| recursive-fib-35 | 581.3 ms · 0B · 0a | 598 ms · 0B · 0a | 42.1 ms · 0B · 0a | 13.8× | 58.81 ms · 8B · 1a | 30.57 ms · 0B · 0a | 1.903 s · 312797232B · 39088167a | 2.176 s · 971008B · 3793a | 2.77 s · 375360B · 46373a | 11.5 s · 13378019072B · 149349957a | — | — |
| sieve | 12.24 µs · 1048B · 2a | 12.05 µs · 1048B · 2a | 675 ns · 1048B · 2a | 18.1× | 710.2 ns · 8B · 1a | 296.1 ns · 0B · 0a | 102.6 µs · 122504B · 1611a | 39.76 µs · 18416B · 44a | 63.85 µs · 1872B · 25a | 56.69 µs · 5704B · 30a | — | 56.09 µs · 4368B · 795a |
| sort-stress | 317.3 µs · 5136B · 512a | 303.2 µs · 5136B · 512a | 9.311 µs · 5136B · 512a | 34.1× | — | 4.192 µs · 1024B · 2a | 999.4 µs · 270945B · 19965a | 662.4 µs · 36567B · 365a | 1.315 ms · 49104B · 3621a | 1.301 ms · 23448B · 2034a | — | 663.4 µs · 17475B · 1708a |
| spectral-norm | 337.9 µs · 648B · 6a | 288 µs · 648B · 6a | 8.864 µs · 648B · 6a | 38.1× | — | 3.924 µs · 576B · 3a | 1.53 ms · 571371B · 54822a | 850.8 µs · 234784B · 925a | 1.92 ms · 275337B · 33729a | 3.396 ms · 2457135B · 52718a | — | 3.072 ms · 2448014B · 74233a |
| string-build | 469.7 µs · 85408B · 4107a | 456.6 µs · 85408B · 4107a | 366.2 µs · 85408B · 4107a | 1.28× | — | 296.6 µs · 855892B · 5001a | 1.737 ms · 2211274B · 36101a | 1.69 ms · 1078113B · 13859a | 2.341 ms · 1147382B · 26883a | 1.761 ms · 1326244B · 24469a | — | 2.194 ms · 2372792B · 41432a |
| string-compare | 786.6 µs · 21136B · 1284a | 791.2 µs · 21136B · 1284a | 145.5 µs · 21136B · 1284a | 5.4× | — | 53.69 µs · 9632B · 1585a | 1.284 ms · 296281B · 20528a | 857.7 µs · 59712B · 3431a | 1.763 ms · 50744B · 3848a | 1.343 ms · 209521B · 5520a | — | 1.614 ms · 503603B · 31846a |
| struct-tree-walk | 176.3 µs · 768B · 8a | 177 µs · 768B · 8a | 80.87 µs · 768B · 8a | 2.18× | — | 2.07 ns · 0B · 0a | 530.9 µs · 458378B · 5114a | 1.096 ms · 818513B · 11253a | 860.3 µs · 558960B · 6149a | 2.613 ms · 2570664B · 34797a | — | 902.1 ns · 600B · 17a |
| tail-ping-pong | 16.82 µs · 0B · 0a | 16.76 µs · 0B · 0a | 411.2 ns · 0B · 0a | 40.9× | — | 788.2 ns · 0B · 0a | 82.12 µs · 106112B · 2001a | 27.11 µs · 21856B · 85a | 87.44 µs · 13984B · 1726a | 91.39 µs · 14280B · 1731a | — | 391.7 µs · 348835B · 9016a |
| tail-sum | 16.64 µs · 0B · 0a | 16.85 µs · 0B · 0a | 574.3 ns · 0B · 0a | 29× | — | 324.2 ns · 0B · 0a | 81.93 µs · 106112B · 2001a | 27.23 µs · 21856B · 85a | 87.23 µs · 13984B · 1726a | 91.47 µs · 14280B · 1731a | — | 58.24 µs · 4608B · 1017a |
| typed-array-sum | 4.475 µs · 0B · 0a | 4.515 µs · 0B · 0a | 227.4 ns · 0B · 0a | 19.7× | 184.9 ns · 8B · 1a | 2.07 ns · 0B · 0a | 34.36 µs · 94208B · 513a | 6.21 µs · 4000B · 15a | 20.67 µs · 2080B · 238a | 13.27 µs · 2496B · 246a | — | — |
| xorshift-i64 | 75.38 µs · 18424B · 2046a | 74.67 µs · 18424B · 2046a | 1.15 µs · 18424B · 2046a | 65.6× | — | 354.9 ns · 0B · 0a | 78.34 µs · 107608B · 2188a | — | 713.1 µs · 447256B · 12735a | 294.9 µs · 199937B · 7772a | — | 67.78 µs · 13545B · 1317a |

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
