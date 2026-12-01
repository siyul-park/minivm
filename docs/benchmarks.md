# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.294 µs · 0B · 0a | 8.26 µs · 0B · 0a | 5.331 µs · 0B · 0a | 1.56× | — | 2.195 µs · 1024B · 128a | 35.93 µs · 96288B · 388a | 17.14 µs · 14376B · 256a | 69.73 µs · 78017B · 770a | 14.44 µs · 5712B · 266a | — | 31.31 µs · 2308B · 276a |
| any-add-fused | 6.233 ms · 0B · 0a | 6.192 ms · 0B · 0a | 435.7 µs · 0B · 0a | 14.3× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.86 ms · 1600963B · 200021a |
| any-add-split | 8.935 ms · 0B · 0a | 8.881 ms · 0B · 0a | 440 µs · 0B · 0a | 20.3× | — | 42.88 µs · 0B · 0a | — | — | — | — | — | 14.85 ms · 1600933B · 200021a |
| binary-trees | 1.704 ms · 768B · 8a | 1.731 ms · 768B · 8a | 617.8 µs · 768B · 8a | 2.76× | — | 289.5 µs · 201936B · 8414a | 3.828 ms · 1468184B · 62877a | 10.38 ms · 6995670B · 92703a | 8.811 ms · 5198695B · 69052a | 26.82 ms · 19457585B · 280714a | — | 30.13 ms · 15128168B · 446106a |
| branch-tree | 986.2 ns · 0B · 0a | 19.62 ns · 0B · 0a | 87.33 ns · 0B · 0a | 11.3× | 628.4 ns · 16B · 1a | 160.8 ns · 0B · 0a | 44.67 µs · 95384B · 660a | 15.22 µs · 2464B · 9a | 26.78 µs · 1992B · 196a | 24.32 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| checked-sum | 5.096 ms · 0B · 0a | 4.705 ms · 0B · 0a | 239 µs · 0B · 0a | 21.3× | — | 88.04 µs · 0B · 0a | 15.75 ms · 4090055B · 499991a | — | 32.83 ms · 4780620B · 597520a | 18.15 ms · 3982817B · 497781a | — | 16.44 ms · 1601027B · 200022a |
| closure-counter | 5.181 µs · 64B · 2a | 5.225 µs · 64B · 2a | 939.2 ns · 64B · 2a | 5.52× | — | 40.16 ns · 0B · 0a | 41.63 µs · 92272B · 261a | 13.18 µs · 151B · 3a | 19.23 µs · 1264B · 13a | 81.43 µs · 58312B · 659a | — | 92.27 µs · 35628B · 922a |
| coroutine-gen | 58.19 µs · 128B · 2a | 58.2 µs · 128B · 2a | 58.33 µs · 128B · 2a | 0.998× | — | 42.23 µs · 208B · 7a | — | 331.6 µs · 149936B · 649a | 598.4 µs · 330649B · 6719a | 199.5 µs · 91800B · 3646a | — | — |
| fannkuch | 672 µs · 34608B · 1442a | 631.5 µs · 34608B · 1442a | 225.9 µs · 34608B · 1442a | 2.97× | — | 35.35 µs · 17280B · 720a | 2.059 ms · 456578B · 25621a | 1.541 ms · 443136B · 1460a | 19.18 ms · 14005368B · 164946a | 3.337 ms · 1367677B · 16944a | — | 4.85 ms · 2501428B · 88439a |
| fnv1a64 | 116.3 µs · 16400B · 2049a | 116.8 µs · 16400B · 2049a | 1.155 µs · 16400B · 2049a | 101× | — | 903.5 ns · 0B · 0a | 163.4 µs · 120808B · 3838a | — | 1.477 ms · 608250B · 18475a | 395.6 µs · 162921B · 7429a | — | 157.6 µs · 17282B · 2074a |
| host-call | 467.9 µs · 41752B · 3080a | 484.6 µs · 41752B · 3080a | 483.4 µs · 41752B · 3080a | 0.968× | — | 3.317 µs · 0B · 0a | 177.6 µs · 139264B · 3073a | 133.3 µs · 22536B · 1079a | 848.5 µs · 158048B · 14585a | 107.8 µs · 14920B · 1799a | — | 577.1 µs · 340640B · 9231a |
| i64-wide-fib | 27.07 ms · 2913456B · 364178a | 19.71 ms · 1942304B · 242785a | 681.7 µs · 16B · 1a | 39.7× | — | 239.3 µs · 0B · 0a | 22.77 µs · 90520B · 52a | — | 157.8 ms · 64193376B · 1942306a | 349 ms · 253473072B · 4248842a | — | 132.3 ms · 98686602B · 2138708a |
| indirect-recursive-fib | 971.6 µs · 0B · 0a | 971.4 µs · 0B · 0a | 60.56 µs · 0B · 0a | 16× | 99 µs · 8B · 1a | 34.86 µs · 0B · 0a | 2.113 ms · 319345B · 28655a | 1.957 ms · 703B · 2a | 2.554 ms · 4680B · 39a | 11.07 ms · 10158196B · 109494a | — | 26.47 ms · 13061308B · 394061a |
| iterative-fib | 889.1 ns · 0B · 0a | 879.6 ns · 0B · 0a | 83.12 ns · 0B · 0a | 10.7× | 87.56 ns · 8B · 1a | 11.93 ns · 0B · 0a | 24.03 µs · 90592B · 61a | 1.169 µs · 160B · 0a | 4.284 µs · 368B · 20a | 6.051 µs · 2448B · 88a | — | 6.295 µs · 944B · 81a |
| mandelbrot | 227.6 µs · 0B · 0a | 191.4 µs · 0B · 0a | 11.26 µs · 0B · 0a | 20.2× | — | 6.358 µs · 0B · 0a | 970.7 µs · 292345B · 25008a | 483.4 µs · 169408B · 661a | 8.007 ms · 5558657B · 104191a | 1.504 ms · 324978B · 23643a | — | 1.561 ms · 365396B · 22513a |
| map-churn | 2.401 ms · 786608B · 49a | 2.394 ms · 786608B · 49a | 640.9 µs · 786608B · 49a | 3.75× | — | 688.6 µs · 19024B · 5a | — | 11.45 ms · 7213841B · 6564a | 15.89 ms · 2369294B · 176707a | — | — | 55.55 ms · 24395136B · 725811a |
| map-iter | 3.041 ms · 249040B · 24645a | 3.041 ms · 249040B · 24645a | 2.987 ms · 249040B · 24645a | 1.02× | — | 535 µs · 19024B · 5a | — | 12.5 ms · 6177863B · 26325a | 22.37 ms · 13957109B · 201529a | — | — | 6.133 ms · 972963B · 93724a |
| map-ops | 61.05 µs · 12976B · 4a | 61.03 µs · 12976B · 4a | 11.7 µs · 12976B · 4a | 5.22× | — | 11.09 µs · 4904B · 3a | — | 279.7 µs · 114327B · 198a | 384.5 µs · 66728B · 4078a | — | — | 1.189 ms · 501523B · 15813a |
| map-string | 6.56 ms · 174184B · 9244a | 6.597 ms · 174184B · 9244a | 2.088 ms · 590944B · 12822a | 3.14× | — | 1.119 ms · 52632B · 2112a | 8.436 ms · 1463601B · 126292a | 9.552 ms · 967168B · 9917a | 16.27 ms · 590600B · 59508a | 8.89 ms · 1037373B · 80210a | — | 9.463 ms · 1281255B · 94104a |
| mat-mul | 315 µs · 6216B · 6a | 315.1 µs · 6216B · 6a | 8.654 µs · 6216B · 6a | 36.4× | — | 5.475 µs · 6144B · 3a | 1.39 ms · 431715B · 34871a | 680.6 µs · 143168B · 478a | 1.209 ms · 61304B · 537a | 1.469 ms · 90712B · 9350a | — | 924.2 µs · 36616B · 6036a |
| n-body | 499.3 µs · 504B · 14a | 413.2 µs · 504B · 14a | 18.95 µs · 504B · 14a | 26.4× | — | 7.355 µs · 0B · 0a | 1.522 ms · 386898B · 35892a | 1.224 ms · 258913B · 2002a | 3.364 ms · 658435B · 81545a | 2.473 ms · 382715B · 34975a | — | 1.795 ms · 445472B · 20669a |
| n-queens | 276.5 µs · 120B · 6a | 319.6 µs · 120B · 6a | 31.79 µs · 120B · 6a | 8.7× | — | 6.001 µs · 0B · 0a | 976 µs · 234865B · 17784a | 572.8 µs · 14423B · 63a | 1.096 ms · 7424B · 35a | 1.446 ms · 410346B · 5147a | — | 2.005 ms · 765999B · 33371a |
| naive-checksum | 188.8 µs · 0B · 0a | 108.3 µs · 0B · 0a | 8.767 µs · 0B · 0a | 21.5× | — | 2.762 µs · 0B · 0a | 617.5 µs · 235753B · 18206a | 473.3 µs · 174768B · 682a | 894.9 µs · 155640B · 19402a | 798.1 µs · 163816B · 20409a | — | 312.7 µs · 8977B · 2071a |
| permutation-flips | 104.7 µs · 7680B · 128a | 104.7 µs · 7680B · 128a | 17.09 µs · 7680B · 128a | 6.13× | — | 1.873 ns · 0B · 0a | 561.6 µs · 292858B · 9856a | 234.6 µs · 78808B · 451a | 526.6 µs · 122504B · 765a | 496.6 µs · 111976B · 2368a | — | 1.043 µs · 528B · 13a |
| recursive-fib-20 | 583 µs · 0B · 0a | 584.2 µs · 0B · 0a | 47.37 µs · 0B · 0a | 12.3× | 42.77 µs · 8B · 1a | 21.57 µs · 0B · 0a | 1.963 ms · 319346B · 28655a | 2.175 ms · 704B · 2a | 2.965 ms · 4680B · 39a | 11.22 ms · 9807911B · 109494a | — | 10.95 ms · 8302702B · 192848a |
| recursive-fib-35 | 792.6 ms · 0B · 0a | 802 ms · 0B · 0a | 63.91 ms · 0B · 0a | 12.4× | 58.24 ms · 8B · 1a | 29.3 ms · 0B · 0a | 2.637 s · 312797408B · 39088168a | 2.979 s · 971008B · 3793a | 4.013 s · 375360B · 46373a | 15.36 s · 13378018752B · 149349966a | — | — |
| sieve | 15.22 µs · 1048B · 2a | 15.14 µs · 1048B · 2a | 912.6 ns · 1048B · 2a | 16.7× | 1.029 µs · 8B · 1a | 352.4 ns · 0B · 0a | 138.2 µs · 122504B · 1611a | 50.66 µs · 18416B · 44a | 84.36 µs · 1872B · 25a | 77.54 µs · 5704B · 30a | — | 81.16 µs · 4368B · 795a |
| sort-stress | 386.5 µs · 5136B · 512a | 370.5 µs · 5136B · 512a | 12.77 µs · 5136B · 512a | 30.3× | — | 5.816 µs · 1024B · 2a | 1.305 ms · 270945B · 19965a | 857.8 µs · 36567B · 365a | 1.799 ms · 49104B · 3621a | 1.775 ms · 23448B · 2034a | — | 928.8 µs · 17473B · 1708a |
| spectral-norm | 430.9 µs · 648B · 6a | 344.9 µs · 648B · 6a | 8.359 µs · 648B · 6a | 51.5× | — | 7.074 µs · 576B · 3a | 2.11 ms · 571370B · 54822a | 1.082 ms · 234784B · 925a | 2.516 ms · 275337B · 33729a | 4.631 ms · 2457135B · 52718a | — | 4.314 ms · 2448014B · 74233a |
| string-build | 623.3 µs · 85408B · 4107a | 613.8 µs · 85408B · 4107a | 568.2 µs · 85408B · 4107a | 1.1× | — | 347.9 µs · 855891B · 5001a | 2.352 ms · 2211273B · 36101a | 2.303 ms · 1078111B · 13859a | 3.18 ms · 1147382B · 26883a | 2.422 ms · 1326243B · 24469a | — | 3.078 ms · 2372777B · 41432a |
| string-compare | 1.002 ms · 21136B · 1284a | 997 µs · 21136B · 1284a | 220.9 µs · 21136B · 1284a | 4.54× | — | 64.9 µs · 9632B · 1585a | 1.684 ms · 296281B · 20528a | 1.149 ms · 59712B · 3431a | 2.348 ms · 50744B · 3848a | 1.863 ms · 209521B · 5520a | — | 2.449 ms · 503610B · 31846a |
| struct-tree-walk | 258.7 µs · 768B · 8a | 257.8 µs · 768B · 8a | 111.3 µs · 768B · 8a | 2.32× | — | 1.897 ns · 0B · 0a | 630.2 µs · 458379B · 5114a | 1.342 ms · 818512B · 11253a | 1.063 ms · 558960B · 6149a | 3.415 ms · 2570664B · 34797a | — | 1.257 µs · 600B · 17a |
| tail-ping-pong | 21.78 µs · 0B · 0a | 21.74 µs · 0B · 0a | 481.4 ns · 0B · 0a | 45.2× | — | 892.3 ns · 0B · 0a | 106.8 µs · 106112B · 2001a | 35.25 µs · 21855B · 85a | 114.7 µs · 13984B · 1726a | 120.1 µs · 14280B · 1731a | — | 562.9 µs · 348834B · 9016a |
| tail-sum | 21.83 µs · 0B · 0a | 21.76 µs · 0B · 0a | 658.8 ns · 0B · 0a | 33.1× | — | 302.4 ns · 0B · 0a | 107.7 µs · 106112B · 2001a | 35.2 µs · 21856B · 85a | 114.8 µs · 13984B · 1726a | 119.9 µs · 14280B · 1731a | — | 85.41 µs · 4608B · 1017a |
| typed-array-sum | 5.695 µs · 0B · 0a | 5.702 µs · 0B · 0a | 261 ns · 0B · 0a | 21.8× | 266.6 ns · 8B · 1a | 1.867 ns · 0B · 0a | 43.07 µs · 94208B · 513a | 8.249 µs · 4000B · 15a | 27.83 µs · 2080B · 238a | 17.65 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.6 µs · 18424B · 2046a | 106 µs · 18424B · 2046a | 1.281 µs · 18424B · 2046a | 82.4× | — | 361.7 ns · 0B · 0a | 103.1 µs · 107608B · 2188a | — | 1.004 ms · 447254B · 12735a | 431.6 µs · 199938B · 7772a | — | 104.7 µs · 13545B · 1317a |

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
