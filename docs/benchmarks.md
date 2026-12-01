# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.269 µs · 0B · 0a | 8.257 µs · 0B · 0a | 5.372 µs · 0B · 0a | 1.54× | — | 2.201 µs · 1024B · 128a | 35.58 µs · 96288B · 388a | 17.23 µs · 14376B · 256a | 68.75 µs · 78016B · 770a | 14.32 µs · 5712B · 266a | — | 30.99 µs · 2308B · 276a |
| any-add-fused | 6.239 ms · 0B · 0a | 6.213 ms · 0B · 0a | 435 µs · 0B · 0a | 14.3× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.46 ms · 1600989B · 200021a |
| any-add-split | 8.901 ms · 0B · 0a | 8.911 ms · 0B · 0a | 436.8 µs · 0B · 0a | 20.4× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600953B · 200021a |
| binary-trees | 1.715 ms · 768B · 8a | 1.697 ms · 768B · 8a | 612.8 µs · 768B · 8a | 2.8× | — | 286.8 µs · 201936B · 8414a | 4.326 ms · 1468190B · 62877a | 11.78 ms · 6995685B · 92703a | 9.473 ms · 5198868B · 69052a | 26.83 ms · 19457579B · 280714a | — | 29.62 ms · 15128172B · 446106a |
| branch-tree | 959 ns · 0B · 0a | 19.87 ns · 0B · 0a | 93.27 ns · 0B · 0a | 10.3× | 625.4 ns · 16B · 1a | 160.4 ns · 0B · 0a | 43.87 µs · 95384B · 660a | 15.24 µs · 2464B · 9a | 26.75 µs · 1992B · 196a | 24.37 µs · 2168B · 203a | — | 20.44 µs · 1640B · 219a |
| checked-sum | 5.257 ms · 0B · 0a | 4.696 ms · 0B · 0a | 238.9 µs · 0B · 0a | 22× | — | 87.94 µs · 0B · 0a | 16.02 ms · 4090056B · 499991a | — | 32 ms · 4780616B · 597520a | 18.52 ms · 3982818B · 497781a | — | 16.2 ms · 1600937B · 200021a |
| closure-counter | 5.157 µs · 64B · 2a | 5.151 µs · 64B · 2a | 917.9 ns · 64B · 2a | 5.62× | — | 40.11 ns · 0B · 0a | 40.44 µs · 92272B · 261a | 12.84 µs · 151B · 3a | 19.18 µs · 1264B · 13a | 78.84 µs · 58312B · 659a | — | 92.02 µs · 35628B · 922a |
| coroutine-gen | 57.95 µs · 128B · 2a | 57.63 µs · 128B · 2a | 57.92 µs · 128B · 2a | 1× | — | 43.29 µs · 208B · 7a | — | 328.1 µs · 149936B · 649a | 587.4 µs · 330649B · 6719a | 201 µs · 91800B · 3646a | — | — |
| fannkuch | 660.8 µs · 34608B · 1442a | 622.2 µs · 34608B · 1442a | 215 µs · 34608B · 1442a | 3.07× | — | 35.52 µs · 17280B · 720a | 2.064 ms · 456578B · 25621a | 1.54 ms · 443136B · 1460a | 18.77 ms · 14005348B · 164946a | 3.338 ms · 1367677B · 16944a | — | 4.804 ms · 2501425B · 88439a |
| fnv1a64 | 115.8 µs · 16400B · 2049a | 116.3 µs · 16400B · 2049a | 1.13 µs · 16400B · 2049a | 102× | — | 903.1 ns · 0B · 0a | 160.6 µs · 120808B · 3838a | — | 1.487 ms · 608255B · 18475a | 393.6 µs · 162921B · 7429a | — | 152.9 µs · 17282B · 2074a |
| host-call | 463.3 µs · 41752B · 3080a | 474.1 µs · 41752B · 3080a | 474 µs · 41752B · 3080a | 0.978× | — | 3.312 µs · 0B · 0a | 176.2 µs · 139264B · 3073a | 134.5 µs · 22536B · 1079a | 801.6 µs · 158048B · 14585a | 108.2 µs · 14920B · 1799a | — | 586 µs · 340638B · 9231a |
| i64-wide-fib | 27.08 ms · 2913440B · 364178a | 20 ms · 1942304B · 242785a | 681.1 µs · 16B · 1a | 39.8× | — | 239.1 µs · 0B · 0a | 21.76 µs · 90520B · 52a | — | 159.4 ms · 64193496B · 1942307a | 338.3 ms · 253472912B · 4248839a | — | 129.7 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 970.3 µs · 0B · 0a | 971.3 µs · 0B · 0a | 60.46 µs · 0B · 0a | 16× | 99.05 µs · 8B · 1a | 35.07 µs · 0B · 0a | 2.095 ms · 319345B · 28655a | 1.954 ms · 703B · 2a | 2.535 ms · 4680B · 39a | 11.08 ms · 10158192B · 109494a | — | 25.78 ms · 13061322B · 394061a |
| iterative-fib | 885.8 ns · 0B · 0a | 876.1 ns · 0B · 0a | 83.63 ns · 0B · 0a | 10.6× | 85.95 ns · 8B · 1a | 11.9 ns · 0B · 0a | 23.67 µs · 90592B · 61a | 1.173 µs · 160B · 0a | 4.259 µs · 368B · 20a | 6.173 µs · 2448B · 88a | — | 6.106 µs · 944B · 81a |
| mandelbrot | 227.6 µs · 0B · 0a | 190.4 µs · 0B · 0a | 11.25 µs · 0B · 0a | 20.2× | — | 6.347 µs · 0B · 0a | 972 µs · 292345B · 25008a | 483.5 µs · 169408B · 661a | 7.851 ms · 5558649B · 104191a | 1.519 ms · 324977B · 23643a | — | 1.559 ms · 365399B · 22513a |
| map-churn | 2.402 ms · 786608B · 49a | 2.388 ms · 786608B · 49a | 630.2 µs · 786608B · 49a | 3.81× | — | 685.6 µs · 19024B · 5a | — | 11.31 ms · 7213815B · 6563a | 15.76 ms · 2369300B · 176707a | — | — | 56.14 ms · 24395144B · 725811a |
| map-iter | 3.043 ms · 249040B · 24645a | 3.041 ms · 249040B · 24645a | 3.017 ms · 249040B · 24645a | 1.01× | — | 535.2 µs · 19024B · 5a | — | 12.88 ms · 6177864B · 26325a | 22.31 ms · 13957115B · 201529a | — | — | 6.017 ms · 972940B · 93724a |
| map-ops | 60.46 µs · 12976B · 4a | 60.23 µs · 12976B · 4a | 11.28 µs · 12976B · 4a | 5.36× | — | 10.77 µs · 4904B · 3a | — | 274.9 µs · 114327B · 198a | 381 µs · 66728B · 4078a | — | — | 1.175 ms · 501520B · 15813a |
| map-string | 6.547 ms · 174184B · 9244a | 6.565 ms · 174184B · 9244a | 2.11 ms · 709752B · 12245a | 3.1× | — | 1.11 ms · 52632B · 2112a | 8.267 ms · 1463607B · 126292a | 9.448 ms · 967131B · 9917a | 16.23 ms · 590605B · 59508a | 8.873 ms · 1037319B · 80210a | — | 9.349 ms · 1281251B · 94104a |
| mat-mul | 314.2 µs · 6216B · 6a | 314 µs · 6216B · 6a | 8.375 µs · 6216B · 6a | 37.5× | — | 5.335 µs · 6144B · 3a | 1.342 ms · 431714B · 34871a | 667.9 µs · 143168B · 478a | 1.203 ms · 61304B · 537a | 1.473 ms · 90712B · 9350a | — | 923 µs · 36615B · 6036a |
| n-body | 499.4 µs · 504B · 14a | 411.8 µs · 504B · 14a | 18.83 µs · 504B · 14a | 26.5× | — | 7.348 µs · 0B · 0a | 1.548 ms · 386898B · 35892a | 1.202 ms · 258913B · 2002a | 3.381 ms · 658435B · 81545a | 2.457 ms · 382714B · 34975a | — | 1.79 ms · 445465B · 20669a |
| n-queens | 276.8 µs · 120B · 6a | 317.8 µs · 120B · 6a | 31.6 µs · 120B · 6a | 8.76× | — | 5.997 µs · 0B · 0a | 958.2 µs · 234865B · 17784a | 571.8 µs · 14424B · 63a | 1.098 ms · 7424B · 35a | 1.439 ms · 410346B · 5147a | — | 2.018 ms · 766008B · 33371a |
| naive-checksum | 190.3 µs · 0B · 0a | 108.2 µs · 0B · 0a | 8.72 µs · 0B · 0a | 21.8× | — | 2.759 µs · 0B · 0a | 613.7 µs · 235753B · 18206a | 473.8 µs · 174768B · 682a | 897 µs · 155640B · 19402a | 806.7 µs · 163816B · 20409a | — | 310.1 µs · 8977B · 2071a |
| permutation-flips | 103.9 µs · 7680B · 128a | 104.4 µs · 7680B · 128a | 16.87 µs · 7680B · 128a | 6.16× | — | 1.869 ns · 0B · 0a | 552.3 µs · 292858B · 9856a | 231.7 µs · 78807B · 451a | 520.1 µs · 122504B · 765a | 497.5 µs · 111976B · 2368a | — | 1.045 µs · 528B · 13a |
| recursive-fib-20 | 582 µs · 0B · 0a | 580.7 µs · 0B · 0a | 47.33 µs · 0B · 0a | 12.3× | 42.71 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.953 ms · 319345B · 28655a | 2.188 ms · 704B · 2a | 2.962 ms · 4680B · 39a | 11.02 ms · 9807907B · 109494a | — | 11.14 ms · 8302713B · 192848a |
| recursive-fib-35 | 798.3 ms · 0B · 0a | 793.8 ms · 0B · 0a | 63.91 ms · 0B · 0a | 12.5× | 58.22 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.64 s · 312797424B · 39088168a | 2.94 s · 971008B · 3793a | 3.998 s · 375360B · 46373a | 15.21 s · 13378017264B · 149349963a | — | — |
| sieve | 15.17 µs · 1048B · 2a | 15.21 µs · 1048B · 2a | 915.5 ns · 1048B · 2a | 16.6× | 1.02 µs · 8B · 1a | 350.7 ns · 0B · 0a | 137.8 µs · 122504B · 1611a | 50.61 µs · 18416B · 44a | 84.19 µs · 1872B · 25a | 77.41 µs · 5704B · 30a | — | 80.88 µs · 4368B · 795a |
| sort-stress | 386.8 µs · 5136B · 512a | 371.1 µs · 5136B · 512a | 12.73 µs · 5136B · 512a | 30.4× | — | 5.8 µs · 1024B · 2a | 1.311 ms · 270945B · 19965a | 855.3 µs · 36567B · 365a | 1.789 ms · 49104B · 3621a | 1.782 ms · 23448B · 2034a | — | 924.9 µs · 17474B · 1708a |
| spectral-norm | 429.9 µs · 648B · 6a | 345.6 µs · 648B · 6a | 8.774 µs · 648B · 6a | 49× | — | 7.051 µs · 576B · 3a | 2.071 ms · 571371B · 54822a | 1.081 ms · 234784B · 925a | 2.471 ms · 275337B · 33729a | 4.605 ms · 2457134B · 52718a | — | 4.223 ms · 2447998B · 74233a |
| string-build | 613.8 µs · 85408B · 4107a | 603.8 µs · 85408B · 4107a | 554 µs · 85408B · 4107a | 1.11× | — | 352.9 µs · 855890B · 5001a | 2.44 ms · 2211276B · 36101a | 2.296 ms · 1078110B · 13859a | 3.159 ms · 1147383B · 26883a | 2.524 ms · 1326243B · 24469a | — | 3.114 ms · 2372787B · 41432a |
| string-compare | 1.012 ms · 21136B · 1284a | 1.009 ms · 21136B · 1284a | 218.9 µs · 21136B · 1284a | 4.62× | — | 64.04 µs · 9632B · 1585a | 1.701 ms · 296281B · 20528a | 1.138 ms · 59712B · 3431a | 2.375 ms · 50744B · 3848a | 1.846 ms · 209521B · 5520a | — | 2.416 ms · 503612B · 31846a |
| struct-tree-walk | 258.9 µs · 768B · 8a | 258 µs · 768B · 8a | 111.5 µs · 768B · 8a | 2.32× | — | 1.894 ns · 0B · 0a | 637.8 µs · 458378B · 5114a | 1.355 ms · 818512B · 11253a | 1.075 ms · 558961B · 6149a | 3.426 ms · 2570662B · 34797a | — | 1.273 µs · 600B · 17a |
| tail-ping-pong | 21.66 µs · 0B · 0a | 21.48 µs · 0B · 0a | 472.9 ns · 0B · 0a | 45.8× | — | 891.3 ns · 0B · 0a | 105.6 µs · 106112B · 2001a | 35.63 µs · 21856B · 85a | 111.2 µs · 13984B · 1726a | 119.7 µs · 14280B · 1731a | — | 567.5 µs · 348834B · 9016a |
| tail-sum | 21.55 µs · 0B · 0a | 22.06 µs · 0B · 0a | 659.9 ns · 0B · 0a | 32.7× | — | 301 ns · 0B · 0a | 106.7 µs · 106112B · 2001a | 35.13 µs · 21855B · 85a | 109.9 µs · 13984B · 1726a | 119.6 µs · 14280B · 1731a | — | 84.11 µs · 4608B · 1017a |
| typed-array-sum | 5.65 µs · 0B · 0a | 5.684 µs · 0B · 0a | 257.2 ns · 0B · 0a | 22× | 259.4 ns · 8B · 1a | 1.864 ns · 0B · 0a | 44.14 µs · 94208B · 513a | 8.296 µs · 4000B · 15a | 27.32 µs · 2080B · 238a | 17.63 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.3 µs · 18424B · 2046a | 107.3 µs · 18424B · 2046a | 1.308 µs · 18424B · 2046a | 81.3× | — | 360.2 ns · 0B · 0a | 101.2 µs · 107608B · 2188a | — | 976.6 µs · 447251B · 12735a | 427.7 µs · 199938B · 7772a | — | 101.9 µs · 13545B · 1317a |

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
