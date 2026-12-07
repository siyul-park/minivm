# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.454 µs · 0B · 0a | 8.47 µs · 0B · 0a | 5.232 µs · 0B · 0a | 1.62× | — | 2.266 µs · 1024B · 128a | 37.72 µs · 96288B · 388a | 20.48 µs · 14376B · 256a | 77.71 µs · 78016B · 770a | 15.23 µs · 5712B · 266a | — | 31.1 µs · 2308B · 276a |
| any-add-fused | 5.938 ms · 0B · 0a | 5.893 ms · 0B · 0a | 144.8 µs · 0B · 0a | 41× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.8 ms · 1600974B · 200021a |
| any-add-split | 8.429 ms · 0B · 0a | 5.883 ms · 0B · 0a | 145.2 µs · 0B · 0a | 58.1× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.73 ms · 1601006B · 200021a |
| binary-trees | 1.783 ms · 768B · 8a | 1.801 ms · 768B · 8a | 605.2 µs · 768B · 8a | 2.95× | — | 295.8 µs · 201936B · 8414a | 3.861 ms · 1468184B · 62877a | 10.57 ms · 6995673B · 92703a | 9.12 ms · 5198704B · 69052a | 27.26 ms · 19457598B · 280714a | — | 30.35 ms · 15128174B · 446106a |
| branch-tree | 1.036 µs · 0B · 0a | 16.8 ns · 0B · 0a | 103.5 ns · 0B · 0a | 10× | 627.9 ns · 16B · 1a | 160.5 ns · 0B · 0a | 46.37 µs · 95384B · 660a | 15.35 µs · 2464B · 9a | 26.74 µs · 1992B · 196a | 24.48 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| checked-sum | 5.438 ms · 0B · 0a | 5.037 ms · 0B · 0a | 238.8 µs · 0B · 0a | 22.8× | — | 87.94 µs · 0B · 0a | 15.96 ms · 4090056B · 499991a | — | 32.33 ms · 4780616B · 597520a | 18.42 ms · 3982830B · 497781a | — | 16.19 ms · 1601012B · 200022a |
| closure-counter | 5.329 µs · 64B · 2a | 5.336 µs · 64B · 2a | 927.2 ns · 64B · 2a | 5.75× | — | 40.11 ns · 0B · 0a | 40.64 µs · 92272B · 261a | 13.02 µs · 151B · 3a | 19.37 µs · 1264B · 13a | 80.86 µs · 58312B · 659a | — | 92.27 µs · 35628B · 922a |
| coroutine-gen | 55.67 µs · 240B · 3a | 55.64 µs · 240B · 3a | 9.591 µs · 240B · 3a | 5.8× | — | 42.39 µs · 208B · 7a | — | 329.7 µs · 149935B · 649a | 607.4 µs · 330649B · 6719a | 200.2 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150.6 µs · 672B · 6a | 152.5 µs · 688B · 6a | 48.11 µs · 672B · 6a | 3.13× | — | 87.95 µs · 400B · 13a | — | 758 µs · 299928B · 1300a | 2.998 ms · 1822976B · 27767a | 1.186 ms · 772920B · 14463a | — | — |
| fannkuch | 680.1 µs · 34608B · 1442a | 642.4 µs · 34608B · 1442a | 188.5 µs · 34608B · 1442a | 3.61× | — | 35.78 µs · 17280B · 720a | 2.05 ms · 456579B · 25621a | 1.56 ms · 443136B · 1460a | 19.36 ms · 14005363B · 164946a | 3.35 ms · 1367680B · 16944a | — | 4.801 ms · 2501444B · 88439a |
| fnv1a64 | 121.5 µs · 16400B · 2049a | 121.4 µs · 16400B · 2049a | 1.143 µs · 16400B · 2049a | 106× | — | 902.7 ns · 0B · 0a | 164.9 µs · 120808B · 3838a | — | 1.51 ms · 608252B · 18475a | 395.5 µs · 162921B · 7429a | — | 156.5 µs · 17282B · 2074a |
| host-call | 80.5 µs · 0B · 0a | 80.55 µs · 0B · 0a | 80.32 µs · 0B · 0a | 1× | — | 3.313 µs · 0B · 0a | 182.4 µs · 139264B · 3073a | 133.5 µs · 22536B · 1079a | 831.6 µs · 158048B · 14585a | 107.7 µs · 14920B · 1799a | — | 596.1 µs · 340635B · 9231a |
| i64-wide-fib | 28.14 ms · 2913456B · 364178a | 20.77 ms · 1942304B · 242785a | 679.4 µs · 16B · 1a | 41.4× | — | 238.8 µs · 0B · 0a | 22.41 µs · 90520B · 52a | — | 158.8 ms · 64193272B · 1942305a | 345.9 ms · 253472688B · 4248841a | — | 132.1 ms · 98686576B · 2138708a |
| indirect-recursive-fib | 1.008 ms · 0B · 0a | 1.008 ms · 0B · 0a | 60.5 µs · 0B · 0a | 16.7× | 100.4 µs · 8B · 1a | 35.1 µs · 0B · 0a | 2.104 ms · 319346B · 28655a | 1.973 ms · 704B · 2a | 2.568 ms · 4680B · 39a | 11.45 ms · 10158189B · 109494a | — | 26.02 ms · 13061318B · 394061a |
| iterative-fib | 940.6 ns · 0B · 0a | 934.7 ns · 0B · 0a | 89.72 ns · 0B · 0a | 10.5× | 87.47 ns · 8B · 1a | 11.89 ns · 0B · 0a | 22.99 µs · 90592B · 61a | 1.159 µs · 159B · 0a | 4.28 µs · 368B · 20a | 6.024 µs · 2448B · 88a | — | 6.198 µs · 944B · 81a |
| mandelbrot | 235.7 µs · 0B · 0a | 196.8 µs · 0B · 0a | 11.25 µs · 0B · 0a | 20.9× | — | 6.323 µs · 0B · 0a | 975.1 µs · 292345B · 25008a | 488.3 µs · 169408B · 661a | 8.31 ms · 5558659B · 104191a | 1.532 ms · 324979B · 23643a | — | 1.565 ms · 365401B · 22513a |
| map-churn | 2.515 ms · 786608B · 49a | 2.526 ms · 786608B · 49a | 658.2 µs · 786608B · 49a | 3.82× | — | 686 µs · 19024B · 5a | — | 11.64 ms · 7213814B · 6563a | 16.15 ms · 2369297B · 176707a | — | — | 55.66 ms · 24395125B · 725811a |
| map-items | 2.505 ms · 163232B · 4228a | 2.587 ms · 163232B · 4228a | 849.8 µs · 169984B · 4580a | 2.95× | — | 349.5 µs · 57584B · 929a | 6.715 ms · 4080461B · 69972a | — | 103.9 ms · 82246946B · 954373a | 7.502 ms · 3412911B · 134877a | — | 7.423 ms · 1747186B · 139270a |
| map-iter | 2.069 ms · 58320B · 101a | 1.86 ms · 58320B · 101a | 279.3 µs · 58320B · 101a | 7.41× | — | 535.7 µs · 19024B · 5a | — | 12.06 ms · 6177860B · 26325a | 23.14 ms · 13957121B · 201529a | — | — | 6.022 ms · 972962B · 93724a |
| map-ops | 63.82 µs · 12976B · 4a | 63.52 µs · 12976B · 4a | 11.64 µs · 12976B · 4a | 5.48× | — | 10.98 µs · 4904B · 3a | — | 280.1 µs · 114328B · 198a | 395.6 µs · 66728B · 4078a | — | — | 1.185 ms · 501520B · 15813a |
| map-string | 6.659 ms · 174184B · 9244a | 6.688 ms · 174184B · 9244a | 1.99 ms · 718736B · 16201a | 3.35× | — | 1.116 ms · 52632B · 2112a | 8.428 ms · 1463603B · 126292a | 9.533 ms · 967136B · 9917a | 16.36 ms · 590602B · 59508a | 8.965 ms · 1037374B · 80210a | — | 9.327 ms · 1281240B · 94104a |
| mat-mul | 328.7 µs · 6216B · 6a | 332.3 µs · 6216B · 6a | 8.684 µs · 6216B · 6a | 37.9× | — | 5.641 µs · 6144B · 3a | 1.379 ms · 431714B · 34871a | 673.2 µs · 143168B · 478a | 1.213 ms · 61304B · 537a | 1.454 ms · 90712B · 9350a | — | 924.5 µs · 36613B · 6036a |
| n-body | 516.3 µs · 504B · 14a | 428.8 µs · 504B · 14a | 18.48 µs · 504B · 14a | 27.9× | — | 7.349 µs · 0B · 0a | 1.543 ms · 386897B · 35892a | 1.217 ms · 258914B · 2002a | 3.352 ms · 658436B · 81545a | 2.449 ms · 382714B · 34975a | — | 1.773 ms · 445463B · 20669a |
| n-queens | 287.8 µs · 120B · 6a | 332.6 µs · 120B · 6a | 31.24 µs · 120B · 6a | 9.21× | — | 6.012 µs · 0B · 0a | 969.9 µs · 234865B · 17784a | 572.4 µs · 14423B · 63a | 1.106 ms · 7424B · 35a | 1.459 ms · 410345B · 5147a | — | 2.011 ms · 766009B · 33371a |
| naive-checksum | 196 µs · 0B · 0a | 111.4 µs · 0B · 0a | 8.702 µs · 0B · 0a | 22.5× | — | 2.759 µs · 0B · 0a | 618.1 µs · 235753B · 18206a | 481.4 µs · 174768B · 682a | 864.3 µs · 155640B · 19402a | 797.6 µs · 163817B · 20409a | — | 313.5 µs · 8977B · 2071a |
| permutation-flips | 106.4 µs · 7680B · 128a | 106.4 µs · 7680B · 128a | 15.57 µs · 7680B · 128a | 6.84× | — | 1.876 ns · 0B · 0a | 576.2 µs · 292857B · 9856a | 237.4 µs · 78808B · 451a | 528.8 µs · 122504B · 765a | 495.4 µs · 111976B · 2368a | — | 1.049 µs · 528B · 13a |
| recursive-fib-20 | 612.8 µs · 0B · 0a | 618.2 µs · 0B · 0a | 47.29 µs · 0B · 0a | 13× | 42.72 µs · 8B · 1a | 21.43 µs · 0B · 0a | 1.955 ms · 319345B · 28655a | 2.156 ms · 704B · 2a | 2.958 ms · 4680B · 39a | 11.69 ms · 9807913B · 109494a | — | 11.69 ms · 8302742B · 192848a |
| recursive-fib-35 | 833 ms · 0B · 0a | 840.1 ms · 0B · 0a | 64.07 ms · 0B · 0a | 13× | 58.21 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.638 s · 312797616B · 39088169a | 3.025 s · 971008B · 3793a | 4.03 s · 375360B · 46373a | 15.98 s · 13378018864B · 149349988a | — | — |
| sieve | 15.58 µs · 1048B · 2a | 15.68 µs · 1048B · 2a | 946.9 ns · 1048B · 2a | 16.5× | 1.023 µs · 8B · 1a | 351 ns · 0B · 0a | 141.5 µs · 122504B · 1611a | 50.9 µs · 18416B · 44a | 84.29 µs · 1872B · 25a | 77.54 µs · 5704B · 30a | — | 81.32 µs · 4368B · 795a |
| sort-stress | 395.6 µs · 5136B · 512a | 380.5 µs · 5136B · 512a | 12.72 µs · 5136B · 512a | 31.1× | — | 5.814 µs · 1024B · 2a | 1.335 ms · 270945B · 19965a | 858.8 µs · 36568B · 365a | 1.794 ms · 49104B · 3621a | 1.77 ms · 23448B · 2034a | — | 918.8 µs · 17475B · 1708a |
| spectral-norm | 449.1 µs · 648B · 6a | 364 µs · 648B · 6a | 8.229 µs · 648B · 6a | 54.6× | — | 7.059 µs · 576B · 3a | 2.126 ms · 571372B · 54822a | 1.089 ms · 234784B · 925a | 2.51 ms · 275337B · 33729a | 4.713 ms · 2457139B · 52718a | — | 4.298 ms · 2448001B · 74233a |
| string-build | 644.5 µs · 85408B · 4107a | 621.4 µs · 85408B · 4107a | 416.8 µs · 85408B · 4107a | 1.55× | — | 375.4 µs · 855890B · 5001a | 2.471 ms · 2211272B · 36101a | 2.348 ms · 1078110B · 13859a | 3.174 ms · 1147381B · 26883a | 2.498 ms · 1326243B · 24469a | — | 3.125 ms · 2372790B · 41432a |
| string-compare | 1.033 ms · 21136B · 1284a | 1.035 ms · 21136B · 1284a | 208.5 µs · 21136B · 1284a | 4.96× | — | 64.77 µs · 9632B · 1585a | 1.693 ms · 296281B · 20528a | 1.143 ms · 59712B · 3431a | 2.334 ms · 50744B · 3848a | 1.823 ms · 209522B · 5520a | — | 2.398 ms · 503615B · 31846a |
| struct-tree-walk | 266.7 µs · 768B · 8a | 266.3 µs · 768B · 8a | 110.5 µs · 768B · 8a | 2.41× | — | 1.887 ns · 0B · 0a | 653.4 µs · 458379B · 5114a | 1.35 ms · 818512B · 11253a | 1.086 ms · 558960B · 6149a | 3.501 ms · 2570663B · 34797a | — | 1.247 µs · 600B · 17a |
| tail-ping-pong | 22.14 µs · 0B · 0a | 22.15 µs · 0B · 0a | 474.8 ns · 0B · 0a | 46.6× | — | 890.9 ns · 0B · 0a | 109.4 µs · 106112B · 2001a | 35.71 µs · 21856B · 85a | 114 µs · 13984B · 1726a | 118.2 µs · 14280B · 1731a | — | 575.1 µs · 348834B · 9016a |
| tail-sum | 22.17 µs · 0B · 0a | 22.11 µs · 0B · 0a | 669.1 ns · 0B · 0a | 33.1× | — | 300.9 ns · 0B · 0a | 109.7 µs · 106112B · 2001a | 36.03 µs · 21855B · 85a | 112.5 µs · 13984B · 1726a | 118.6 µs · 14280B · 1731a | — | 84.43 µs · 4608B · 1017a |
| typed-array-sum | 5.959 µs · 0B · 0a | 5.966 µs · 0B · 0a | 282.8 ns · 0B · 0a | 21.1× | 264.9 ns · 8B · 1a | 1.899 ns · 0B · 0a | 45.04 µs · 94208B · 513a | 8.82 µs · 3999B · 15a | 27.48 µs · 2080B · 238a | 17.44 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.4 µs · 18424B · 2046a | 104.5 µs · 18424B · 2046a | 1.359 µs · 18424B · 2046a | 76.9× | — | 360.6 ns · 0B · 0a | 105.4 µs · 107608B · 2188a | — | 1.003 ms · 447255B · 12736a | 436 µs · 199938B · 7772a | — | 101.7 µs · 13545B · 1317a |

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
