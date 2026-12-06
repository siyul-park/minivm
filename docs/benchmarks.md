# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.588 µs · 0B · 0a | 8.556 µs · 0B · 0a | 5.258 µs · 0B · 0a | 1.63× | — | 2.281 µs · 1024B · 128a | 41.09 µs · 96288B · 388a | 17.8 µs · 14376B · 256a | 71.95 µs · 78016B · 770a | 14.5 µs · 5712B · 266a | — | 30.81 µs · 2308B · 276a |
| any-add-fused | 5.89 ms · 0B · 0a | 5.848 ms · 0B · 0a | 144.5 µs · 0B · 0a | 40.8× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.47 ms · 1600974B · 200021a |
| any-add-split | 8.413 ms · 0B · 0a | 5.858 ms · 0B · 0a | 145.5 µs · 0B · 0a | 57.8× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.51 ms · 1600932B · 200021a |
| binary-trees | 1.752 ms · 768B · 8a | 1.749 ms · 768B · 8a | 605.9 µs · 768B · 8a | 2.89× | — | 295.6 µs · 201936B · 8414a | 3.96 ms · 1468185B · 62877a | 10.55 ms · 6995673B · 92703a | 9.077 ms · 5198697B · 69052a | 27.79 ms · 19457594B · 280714a | — | 29.51 ms · 15128162B · 446106a |
| branch-tree | 1.008 µs · 0B · 0a | 17.38 ns · 0B · 0a | 104.4 ns · 0B · 0a | 9.66× | 628.2 ns · 16B · 1a | 160.6 ns · 0B · 0a | 45.21 µs · 95384B · 660a | 15.45 µs · 2464B · 9a | 26.61 µs · 1992B · 196a | 23.94 µs · 2168B · 203a | — | 20.67 µs · 1640B · 219a |
| checked-sum | 5.378 ms · 0B · 0a | 4.98 ms · 0B · 0a | 238.4 µs · 0B · 0a | 22.6× | — | 87.97 µs · 0B · 0a | 15.7 ms · 4090052B · 499991a | — | 32.34 ms · 4780616B · 597520a | 17.59 ms · 3982812B · 497781a | — | 16.11 ms · 1601033B · 200022a |
| closure-counter | 5.312 µs · 64B · 2a | 5.322 µs · 64B · 2a | 920.2 ns · 64B · 2a | 5.77× | — | 40.11 ns · 0B · 0a | 41.47 µs · 92272B · 261a | 13 µs · 151B · 3a | 19.3 µs · 1264B · 13a | 80.32 µs · 58312B · 659a | — | 91.33 µs · 35628B · 922a |
| coroutine-gen | 56.32 µs · 240B · 3a | 56.2 µs · 240B · 3a | 57.51 µs · 240B · 3a | 0.979× | — | 41.77 µs · 208B · 7a | — | 330.9 µs · 149936B · 649a | 627.3 µs · 330650B · 6719a | 200.8 µs · 91800B · 3646a | — | — |
| fannkuch | 671.9 µs · 34608B · 1442a | 639.2 µs · 34608B · 1442a | 187.1 µs · 34608B · 1442a | 3.59× | — | 35.73 µs · 17280B · 720a | 2.039 ms · 456578B · 25621a | 1.546 ms · 443136B · 1460a | 19.62 ms · 14005364B · 164946a | 3.349 ms · 1367680B · 16944a | — | 4.848 ms · 2501434B · 88439a |
| fnv1a64 | 121.1 µs · 16400B · 2049a | 120.7 µs · 16400B · 2049a | 1.14 µs · 16400B · 2049a | 106× | — | 903.1 ns · 0B · 0a | 164.3 µs · 120808B · 3838a | — | 1.478 ms · 608257B · 18475a | 402.1 µs · 162921B · 7429a | — | 155.9 µs · 17282B · 2074a |
| host-call | 80.11 µs · 0B · 0a | 80.13 µs · 0B · 0a | 80.06 µs · 0B · 0a | 1× | — | 3.312 µs · 0B · 0a | 183.1 µs · 139264B · 3073a | 131.1 µs · 22536B · 1079a | 809.5 µs · 158048B · 14585a | 109.4 µs · 14920B · 1799a | — | 596.1 µs · 340633B · 9231a |
| i64-wide-fib | 27.35 ms · 2913456B · 364178a | 20.7 ms · 1942304B · 242785a | 679 µs · 16B · 1a | 40.3× | — | 240.3 µs · 0B · 0a | 23.45 µs · 90520B · 52a | — | 158.3 ms · 64193344B · 1942305a | 352.8 ms · 253472976B · 4248842a | — | 133.6 ms · 98686613B · 2138708a |
| indirect-recursive-fib | 1.009 ms · 0B · 0a | 1.01 ms · 0B · 0a | 60.46 µs · 0B · 0a | 16.7× | 100.3 µs · 8B · 1a | 35.08 µs · 0B · 0a | 2.087 ms · 319345B · 28655a | 1.95 ms · 703B · 2a | 2.532 ms · 4680B · 39a | 11.59 ms · 10158179B · 109494a | — | 24.23 ms · 13061321B · 394061a |
| iterative-fib | 947.2 ns · 0B · 0a | 931.9 ns · 0B · 0a | 90.28 ns · 0B · 0a | 10.5× | 87.27 ns · 8B · 1a | 11.89 ns · 0B · 0a | 24.11 µs · 90592B · 61a | 1.152 µs · 160B · 0a | 4.26 µs · 368B · 20a | 6.19 µs · 2448B · 88a | — | 6.154 µs · 944B · 81a |
| mandelbrot | 236.8 µs · 0B · 0a | 197 µs · 0B · 0a | 11.24 µs · 0B · 0a | 21.1× | — | 6.329 µs · 0B · 0a | 964.8 µs · 292346B · 25008a | 489.8 µs · 169407B · 661a | 8.162 ms · 5558652B · 104191a | 1.513 ms · 324978B · 23643a | — | 1.533 ms · 365403B · 22513a |
| map-churn | 2.541 ms · 786608B · 49a | 2.552 ms · 786608B · 49a | 646.4 µs · 786608B · 49a | 3.93× | — | 686.4 µs · 19024B · 5a | — | 11.58 ms · 7213808B · 6563a | 15.93 ms · 2369299B · 176707a | — | — | 54.28 ms · 24395149B · 725811a |
| map-items | 2.514 ms · 163232B · 4228a | 2.494 ms · 163232B · 4228a | 845.4 µs · 169984B · 4580a | 2.97× | — | 349 µs · 57584B · 929a | 6.493 ms · 4080461B · 69972a | — | 101.5 ms · 82246978B · 954372a | 7.417 ms · 3412829B · 134877a | — | 7.338 ms · 1747192B · 139270a |
| map-iter | 1.944 ms · 58320B · 101a | 1.938 ms · 58320B · 101a | 276.9 µs · 58320B · 101a | 7.02× | — | 534.4 µs · 19024B · 5a | — | 12.53 ms · 6177863B · 26325a | 22.97 ms · 13957117B · 201529a | — | — | 5.989 ms · 972930B · 93724a |
| map-ops | 63.78 µs · 12976B · 4a | 63.61 µs · 12976B · 4a | 11.58 µs · 12976B · 4a | 5.51× | — | 10.85 µs · 4904B · 3a | — | 284.5 µs · 114328B · 198a | 390.9 µs · 66728B · 4078a | — | — | 1.196 ms · 501521B · 15813a |
| map-string | 6.728 ms · 174184B · 9244a | 6.663 ms · 174184B · 9244a | 2 ms · 537584B · 11577a | 3.36× | — | 1.114 ms · 52632B · 2112a | 8.349 ms · 1463602B · 126292a | 9.47 ms · 967149B · 9917a | 16.43 ms · 590606B · 59508a | 8.852 ms · 1037369B · 80210a | — | 9.402 ms · 1281241B · 94104a |
| mat-mul | 327.6 µs · 6216B · 6a | 327.8 µs · 6216B · 6a | 8.572 µs · 6216B · 6a | 38.2× | — | 5.441 µs · 6144B · 3a | 1.395 ms · 431714B · 34871a | 668.6 µs · 143168B · 478a | 1.216 ms · 61304B · 537a | 1.435 ms · 90712B · 9350a | — | 925.3 µs · 36613B · 6036a |
| n-body | 512.2 µs · 504B · 14a | 426.9 µs · 504B · 14a | 17.97 µs · 504B · 14a | 28.5× | — | 7.345 µs · 0B · 0a | 1.535 ms · 386897B · 35892a | 1.213 ms · 258912B · 2002a | 3.367 ms · 658437B · 81545a | 2.398 ms · 382714B · 34975a | — | 1.754 ms · 445465B · 20669a |
| n-queens | 289.9 µs · 120B · 6a | 333.7 µs · 120B · 6a | 31.19 µs · 120B · 6a | 9.29× | — | 6.037 µs · 0B · 0a | 965.5 µs · 234865B · 17784a | 571.5 µs · 14423B · 63a | 1.094 ms · 7424B · 35a | 1.423 ms · 410346B · 5147a | — | 2.015 ms · 766006B · 33371a |
| naive-checksum | 194.1 µs · 0B · 0a | 110.8 µs · 0B · 0a | 8.692 µs · 0B · 0a | 22.3× | — | 2.758 µs · 0B · 0a | 617.5 µs · 235753B · 18206a | 478.1 µs · 174768B · 682a | 902.5 µs · 155641B · 19402a | 785.8 µs · 163816B · 20409a | — | 313.6 µs · 8977B · 2071a |
| permutation-flips | 107.9 µs · 7680B · 128a | 106.2 µs · 7680B · 128a | 15.76 µs · 7680B · 128a | 6.84× | — | 1.879 ns · 0B · 0a | 563.4 µs · 292858B · 9856a | 233.9 µs · 78808B · 451a | 530.6 µs · 122504B · 765a | 496.7 µs · 111976B · 2368a | — | 1.021 µs · 528B · 13a |
| recursive-fib-20 | 611.9 µs · 0B · 0a | 615.9 µs · 0B · 0a | 47.18 µs · 0B · 0a | 13× | 42.74 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.939 ms · 319345B · 28655a | 2.185 ms · 704B · 2a | 2.945 ms · 4680B · 39a | 11.6 ms · 9807913B · 109494a | — | 10.76 ms · 8302680B · 192847a |
| recursive-fib-35 | 831.1 ms · 0B · 0a | 838.6 ms · 0B · 0a | 63.98 ms · 0B · 0a | 13× | 58.25 ms · 8B · 1a | 29.09 ms · 0B · 0a | 2.564 s · 312797344B · 39088168a | 2.981 s · 971008B · 3793a | 4.011 s · 375360B · 46373a | 15.92 s · 13378018624B · 149349972a | — | — |
| sieve | 15.8 µs · 1048B · 2a | 15.61 µs · 1048B · 2a | 922 ns · 1048B · 2a | 17.1× | 1.032 µs · 8B · 1a | 350.8 ns · 0B · 0a | 141.1 µs · 122504B · 1611a | 51.16 µs · 18416B · 44a | 84.3 µs · 1872B · 25a | 76.87 µs · 5704B · 30a | — | 81.49 µs · 4368B · 795a |
| sort-stress | 393.1 µs · 5136B · 512a | 377 µs · 5136B · 512a | 12.61 µs · 5136B · 512a | 31.2× | — | 5.809 µs · 1024B · 2a | 1.288 ms · 270946B · 19965a | 845.6 µs · 36568B · 365a | 1.802 ms · 49104B · 3621a | 1.771 ms · 23448B · 2034a | — | 924.1 µs · 17474B · 1708a |
| spectral-norm | 446.8 µs · 648B · 6a | 355.6 µs · 648B · 6a | 8.48 µs · 648B · 6a | 52.7× | — | 7.045 µs · 576B · 3a | 2.075 ms · 571370B · 54822a | 1.083 ms · 234784B · 925a | 2.509 ms · 275337B · 33729a | 4.687 ms · 2457134B · 52718a | — | 4.131 ms · 2447996B · 74233a |
| string-build | 626.9 µs · 85408B · 4107a | 617.3 µs · 85408B · 4107a | 410.1 µs · 85408B · 4107a | 1.53× | — | 362.5 µs · 855888B · 5001a | 2.446 ms · 2211273B · 36101a | 2.297 ms · 1078110B · 13859a | 3.253 ms · 1147381B · 26883a | 2.468 ms · 1326242B · 24469a | — | 3.101 ms · 2372783B · 41432a |
| string-compare | 1.034 ms · 21136B · 1284a | 1.033 ms · 21136B · 1284a | 204.3 µs · 21136B · 1284a | 5.06× | — | 62.6 µs · 9632B · 1585a | 1.672 ms · 296281B · 20528a | 1.128 ms · 59712B · 3431a | 2.341 ms · 50744B · 3848a | 1.821 ms · 209521B · 5520a | — | 2.363 ms · 503615B · 31846a |
| struct-tree-walk | 263.2 µs · 768B · 8a | 263.9 µs · 768B · 8a | 110.9 µs · 768B · 8a | 2.37× | — | 1.898 ns · 0B · 0a | 664.2 µs · 458379B · 5114a | 1.387 ms · 818512B · 11253a | 1.093 ms · 558960B · 6149a | 3.492 ms · 2570663B · 34797a | — | 1.224 µs · 600B · 17a |
| tail-ping-pong | 22.03 µs · 0B · 0a | 22.08 µs · 0B · 0a | 461.7 ns · 0B · 0a | 47.7× | — | 891.2 ns · 0B · 0a | 111.3 µs · 106112B · 2001a | 36.2 µs · 21855B · 85a | 112.5 µs · 13984B · 1726a | 116.5 µs · 14280B · 1731a | — | 558.6 µs · 348831B · 9016a |
| tail-sum | 21.98 µs · 0B · 0a | 22.07 µs · 0B · 0a | 666.6 ns · 0B · 0a | 33× | — | 301.4 ns · 0B · 0a | 109 µs · 106112B · 2001a | 37.83 µs · 21856B · 85a | 111.8 µs · 13984B · 1726a | 116.3 µs · 14280B · 1731a | — | 84.15 µs · 4608B · 1017a |
| typed-array-sum | 5.908 µs · 0B · 0a | 5.98 µs · 0B · 0a | 277.2 ns · 0B · 0a | 21.3× | 265.9 ns · 8B · 1a | 1.876 ns · 0B · 0a | 44.77 µs · 94208B · 513a | 8.484 µs · 4000B · 15a | 27.32 µs · 2080B · 238a | 17.34 µs · 2496B · 246a | — | — |
| xorshift-i64 | 109.2 µs · 18424B · 2046a | 106.5 µs · 18424B · 2046a | 1.293 µs · 18424B · 2046a | 84.5× | — | 360.3 ns · 0B · 0a | 105.1 µs · 107608B · 2188a | — | 1.036 ms · 447259B · 12736a | 434.4 µs · 199937B · 7772a | — | 103 µs · 13545B · 1317a |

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
