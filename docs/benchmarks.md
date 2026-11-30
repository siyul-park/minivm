# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.256 µs · 0B · 0a | 8.201 µs · 0B · 0a | 5.362 µs · 0B · 0a | 1.54× | — | 2.248 µs · 1024B · 128a | 38.21 µs · 96288B · 388a | 17.32 µs · 14376B · 256a | 71.29 µs · 78017B · 770a | 14.34 µs · 5712B · 266a | — | 30.99 µs · 2308B · 276a |
| binary-trees | 1.705 ms · 768B · 8a | 1.7 ms · 768B · 8a | 620 µs · 768B · 8a | 2.75× | — | 291.4 µs · 201936B · 8414a | 3.843 ms · 1468183B · 62877a | 10.57 ms · 6995695B · 92703a | 10.63 ms · 5198733B · 69052a | 29.71 ms · 19457676B · 280715a | — | 30.21 ms · 15128169B · 446106a |
| branch-tree | 955.6 ns · 0B · 0a | 19.23 ns · 0B · 0a | 91.48 ns · 0B · 0a | 10.4× | 625.1 ns · 16B · 1a | 160.5 ns · 0B · 0a | 45.92 µs · 95384B · 660a | 15.25 µs · 2463B · 9a | 26.65 µs · 1992B · 196a | 24.2 µs · 2168B · 203a | — | 20.53 µs · 1640B · 219a |
| checked-sum | 5.107 ms · 0B · 0a | 4.718 ms · 0B · 0a | 239 µs · 0B · 0a | 21.4× | — | 87.96 µs · 0B · 0a | 15.78 ms · 4090051B · 499991a | — | 31.74 ms · 4780619B · 597520a | 18.37 ms · 3982812B · 497781a | — | 16.08 ms · 1600979B · 200022a |
| closure-counter | 5.144 µs · 64B · 2a | 5.143 µs · 64B · 2a | 908.7 ns · 64B · 2a | 5.66× | — | 40.48 ns · 0B · 0a | 40.62 µs · 92272B · 261a | 12.92 µs · 151B · 3a | 19.11 µs · 1264B · 13a | 80.45 µs · 58312B · 659a | — | 91.66 µs · 35629B · 922a |
| coroutine-gen | 58.08 µs · 128B · 2a | 58.07 µs · 128B · 2a | 57.83 µs · 128B · 2a | 1× | — | 42.02 µs · 208B · 7a | — | 334 µs · 149936B · 649a | 596.9 µs · 330649B · 6719a | 202.5 µs · 91800B · 3646a | — | — |
| fannkuch | 656.8 µs · 34608B · 1442a | 629.7 µs · 34608B · 1442a | 227.2 µs · 34608B · 1442a | 2.89× | — | 35.95 µs · 17280B · 720a | 2.058 ms · 456579B · 25621a | 1.527 ms · 443136B · 1460a | 19 ms · 14005348B · 164946a | 3.352 ms · 1367679B · 16944a | — | 4.902 ms · 2501444B · 88439a |
| fnv1a64 | 115 µs · 16400B · 2049a | 115.5 µs · 16400B · 2049a | 1.147 µs · 16400B · 2049a | 100× | — | 902.3 ns · 0B · 0a | 162.6 µs · 120808B · 3838a | — | 1.499 ms · 608256B · 18475a | 403 µs · 162921B · 7429a | — | 154.3 µs · 17282B · 2074a |
| host-call | 463.7 µs · 41752B · 3080a | 476.6 µs · 41752B · 3080a | 474.1 µs · 41752B · 3080a | 0.978× | — | 3.311 µs · 0B · 0a | 179.5 µs · 139264B · 3073a | 132 µs · 22536B · 1079a | 816.6 µs · 158048B · 14585a | 110.1 µs · 14920B · 1799a | — | 592.6 µs · 340634B · 9231a |
| i64-wide-fib | 26.67 ms · 2913456B · 364178a | 19.8 ms · 1942304B · 242785a | 682 µs · 16B · 1a | 39.1× | — | 239.5 µs · 0B · 0a | 22.56 µs · 90520B · 52a | — | 159.3 ms · 64193392B · 1942306a | 341.5 ms · 253472752B · 4248840a | — | 130.7 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 974.9 µs · 0B · 0a | 971.8 µs · 0B · 0a | 60.49 µs · 0B · 0a | 16.1× | 99.02 µs · 8B · 1a | 35.44 µs · 0B · 0a | 2.105 ms · 319345B · 28655a | 1.947 ms · 704B · 2a | 2.546 ms · 4680B · 39a | 11.24 ms · 10158188B · 109494a | — | 25.38 ms · 13061308B · 394061a |
| iterative-fib | 885.3 ns · 0B · 0a | 880.3 ns · 0B · 0a | 76.34 ns · 0B · 0a | 11.6× | 85.19 ns · 8B · 1a | 12.47 ns · 0B · 0a | 23.97 µs · 90592B · 61a | 1.157 µs · 160B · 0a | 4.282 µs · 368B · 20a | 6.195 µs · 2448B · 88a | — | 6.126 µs · 944B · 81a |
| mandelbrot | 228.3 µs · 0B · 0a | 190.5 µs · 0B · 0a | 11.25 µs · 0B · 0a | 20.3× | — | 6.328 µs · 0B · 0a | 974.1 µs · 292345B · 25008a | 487.2 µs · 169408B · 661a | 8 ms · 5558644B · 104191a | 1.518 ms · 324978B · 23643a | — | 1.518 ms · 365399B · 22513a |
| map-churn | 2.449 ms · 786608B · 49a | 2.47 ms · 786608B · 49a | 657.1 µs · 786608B · 49a | 3.73× | — | 687.7 µs · 19024B · 5a | — | 11.48 ms · 7213815B · 6563a | 15.93 ms · 2369295B · 176707a | — | — | 54.12 ms · 24395149B · 725811a |
| map-iter | 3.06 ms · 249040B · 24645a | 3.043 ms · 249040B · 24645a | 3.011 ms · 249040B · 24645a | 1.02× | — | 535.4 µs · 19024B · 5a | — | 12.41 ms · 6177860B · 26325a | 22.83 ms · 13957107B · 201529a | — | — | 6.094 ms · 972956B · 93724a |
| map-ops | 61.03 µs · 12976B · 4a | 60.86 µs · 12976B · 4a | 11.43 µs · 12976B · 4a | 5.34× | — | 10.9 µs · 4904B · 3a | — | 280.1 µs · 114328B · 198a | 390.5 µs · 66728B · 4078a | — | — | 1.142 ms · 501516B · 15813a |
| map-string | 6.619 ms · 174184B · 9244a | 6.529 ms · 174184B · 9244a | 2.1 ms · 656080B · 13481a | 3.15× | — | 1.115 ms · 52632B · 2112a | 8.339 ms · 1463605B · 126292a | 9.546 ms · 967150B · 9917a | 16.34 ms · 590605B · 59508a | 8.828 ms · 1037307B · 80210a | — | 9.309 ms · 1281183B · 94103a |
| mat-mul | 311.9 µs · 6216B · 6a | 310.2 µs · 6216B · 6a | 8.558 µs · 6216B · 6a | 36.4× | — | 5.451 µs · 6144B · 3a | 1.376 ms · 431714B · 34871a | 669.1 µs · 143168B · 478a | 1.207 ms · 61304B · 537a | 1.473 ms · 90712B · 9350a | — | 925.8 µs · 36615B · 6036a |
| n-body | 494.8 µs · 504B · 14a | 412.1 µs · 504B · 14a | 18.81 µs · 504B · 14a | 26.3× | — | 7.359 µs · 0B · 0a | 1.527 ms · 386898B · 35892a | 1.212 ms · 258913B · 2002a | 3.35 ms · 658435B · 81545a | 2.459 ms · 382714B · 34975a | — | 1.738 ms · 445472B · 20669a |
| n-queens | 276.4 µs · 120B · 6a | 277.1 µs · 120B · 6a | 31.66 µs · 120B · 6a | 8.73× | — | 6.02 µs · 0B · 0a | 959.2 µs · 234865B · 17784a | 568.4 µs · 14423B · 63a | 1.096 ms · 7424B · 35a | 1.454 ms · 410345B · 5147a | — | 2.01 ms · 766006B · 33371a |
| naive-checksum | 188.8 µs · 0B · 0a | 108.5 µs · 0B · 0a | 8.73 µs · 0B · 0a | 21.6× | — | 2.758 µs · 0B · 0a | 631.7 µs · 235753B · 18206a | 482.2 µs · 174767B · 682a | 887.2 µs · 155640B · 19402a | 806.3 µs · 163817B · 20409a | — | 310.9 µs · 8976B · 2071a |
| permutation-flips | 103.9 µs · 7680B · 128a | 103.6 µs · 7680B · 128a | 16.94 µs · 7680B · 128a | 6.14× | — | 1.864 ns · 0B · 0a | 560.3 µs · 292857B · 9856a | 240.9 µs · 78808B · 451a | 524.7 µs · 122504B · 765a | 496.5 µs · 111976B · 2368a | — | 1.026 µs · 528B · 13a |
| recursive-fib-20 | 581.4 µs · 0B · 0a | 583.6 µs · 0B · 0a | 47.5 µs · 0B · 0a | 12.2× | 42.74 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.972 ms · 319345B · 28655a | 2.156 ms · 704B · 2a | 2.96 ms · 4680B · 39a | 11.49 ms · 9807914B · 109494a | — | 11.6 ms · 8302737B · 192848a |
| recursive-fib-35 | 792.4 ms · 0B · 0a | 793.1 ms · 0B · 0a | 64 ms · 0B · 0a | 12.4× | 58.18 ms · 8B · 1a | 29.3 ms · 0B · 0a | 2.568 s · 312797408B · 39088168a | 2.976 s · 971008B · 3793a | 4.023 s · 375360B · 46373a | 15.7 s · 13378016912B · 149349963a | — | — |
| sieve | 15.2 µs · 1048B · 2a | 15.15 µs · 1048B · 2a | 953.2 ns · 1048B · 2a | 15.9× | 1.033 µs · 8B · 1a | 371.7 ns · 0B · 0a | 140.4 µs · 122504B · 1611a | 50.96 µs · 18416B · 44a | 83.95 µs · 1872B · 25a | 76.93 µs · 5704B · 30a | — | 81.29 µs · 4368B · 795a |
| sort-stress | 386.7 µs · 5136B · 512a | 371.6 µs · 5136B · 512a | 12.74 µs · 5136B · 512a | 30.3× | — | 5.339 µs · 1024B · 2a | 1.292 ms · 270945B · 19965a | 844.9 µs · 36568B · 365a | 1.783 ms · 49104B · 3621a | 1.79 ms · 23448B · 2034a | — | 926.7 µs · 17473B · 1708a |
| spectral-norm | 428.2 µs · 648B · 6a | 345.5 µs · 648B · 6a | 8.317 µs · 648B · 6a | 51.5× | — | 7.032 µs · 576B · 3a | 2.08 ms · 571370B · 54822a | 1.083 ms · 234783B · 925a | 2.408 ms · 275337B · 33729a | 4.651 ms · 2457133B · 52718a | — | 4.14 ms · 2447997B · 74233a |
| string-build | 604.3 µs · 85408B · 4107a | 590.6 µs · 85408B · 4107a | 470.6 µs · 85408B · 4107a | 1.28× | — | 364.7 µs · 855889B · 5001a | 2.424 ms · 2211272B · 36101a | 2.286 ms · 1078111B · 13859a | 3.14 ms · 1147386B · 26883a | 2.482 ms · 1326246B · 24469a | — | 3.089 ms · 2372784B · 41432a |
| string-compare | 1.003 ms · 21136B · 1284a | 1.003 ms · 21136B · 1284a | 215.9 µs · 21136B · 1284a | 4.64× | — | 63.86 µs · 9632B · 1585a | 1.67 ms · 296281B · 20528a | 1.125 ms · 59712B · 3431a | 2.328 ms · 50744B · 3848a | 1.768 ms · 209521B · 5520a | — | 2.363 ms · 503611B · 31846a |
| struct-tree-walk | 257.8 µs · 768B · 8a | 257.2 µs · 768B · 8a | 110.8 µs · 768B · 8a | 2.33× | — | 1.864 ns · 0B · 0a | 642.5 µs · 458379B · 5114a | 1.367 ms · 818512B · 11253a | 1.079 ms · 558961B · 6149a | 3.522 ms · 2570665B · 34797a | — | 1.193 µs · 600B · 17a |
| tail-ping-pong | 21.7 µs · 0B · 0a | 21.64 µs · 0B · 0a | 474.7 ns · 0B · 0a | 45.7× | — | 890.9 ns · 0B · 0a | 109.4 µs · 106112B · 2001a | 36.21 µs · 21856B · 85a | 110.2 µs · 13984B · 1726a | 118.9 µs · 14280B · 1731a | — | 548.1 µs · 348834B · 9016a |
| tail-sum | 21.72 µs · 0B · 0a | 21.71 µs · 0B · 0a | 664.4 ns · 0B · 0a | 32.7× | — | 302.5 ns · 0B · 0a | 109.5 µs · 106112B · 2001a | 35.69 µs · 21856B · 85a | 109.9 µs · 13984B · 1726a | 119 µs · 14280B · 1731a | — | 84.19 µs · 4608B · 1017a |
| typed-array-sum | 5.62 µs · 0B · 0a | 5.68 µs · 0B · 0a | 262.2 ns · 0B · 0a | 21.4× | 261.1 ns · 8B · 1a | 1.876 ns · 0B · 0a | 44.55 µs · 94208B · 513a | 8.324 µs · 4000B · 15a | 27.35 µs · 2080B · 238a | 17.6 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.2 µs · 18424B · 2046a | 105.8 µs · 18424B · 2046a | 1.314 µs · 18424B · 2046a | 79.3× | — | 356.9 ns · 0B · 0a | 103.9 µs · 107608B · 2188a | — | 987.3 µs · 447251B · 12735a | 434.4 µs · 199938B · 7772a | — | 101.5 µs · 13545B · 1317a |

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
