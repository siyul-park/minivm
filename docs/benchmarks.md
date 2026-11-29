# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.214 µs · 0B · 0a | 8.198 µs · 0B · 0a | 5.375 µs · 0B · 0a | 1.53× | — | 2.224 µs · 1024B · 128a | 37.43 µs · 96288B · 388a | 17.14 µs · 14375B · 256a | 70.47 µs · 78017B · 770a | 14.4 µs · 5712B · 266a | — | 30.96 µs · 2308B · 276a |
| binary-trees | 1.65 ms · 768B · 8a | 1.652 ms · 768B · 8a | 562.9 µs · 768B · 8a | 2.93× | — | 292.7 µs · 201936B · 8414a | 3.85 ms · 1468185B · 62877a | 10.52 ms · 6995672B · 92703a | 8.982 ms · 5198697B · 69052a | 27.58 ms · 19457597B · 280714a | — | 28.35 ms · 15128170B · 446106a |
| branch-tree | 992.2 ns · 0B · 0a | 16.83 ns · 0B · 0a | 88.76 ns · 0B · 0a | 11.2× | 627.1 ns · 16B · 1a | 160.6 ns · 0B · 0a | 45.58 µs · 95384B · 660a | 15.29 µs · 2463B · 9a | 26.45 µs · 1992B · 196a | 24.09 µs · 2168B · 203a | — | 20.74 µs · 1640B · 219a |
| closure-counter | 5.146 µs · 64B · 2a | 5.153 µs · 64B · 2a | 891 ns · 64B · 2a | 5.78× | — | 40.45 ns · 0B · 0a | 40.78 µs · 92272B · 261a | 13.12 µs · 151B · 3a | 19.32 µs · 1264B · 13a | 78.83 µs · 58312B · 659a | — | 90.89 µs · 35629B · 922a |
| coroutine-gen | 58.67 µs · 128B · 2a | 58.02 µs · 128B · 2a | 58.12 µs · 128B · 2a | 1.01× | — | 42.96 µs · 208B · 7a | — | 330.5 µs · 149936B · 649a | 596.6 µs · 330649B · 6719a | 201.8 µs · 91800B · 3646a | — | — |
| fannkuch | 657 µs · 34608B · 1442a | 631.2 µs · 34608B · 1442a | 219.4 µs · 34608B · 1442a | 2.99× | — | 35.59 µs · 17280B · 720a | 2.008 ms · 456578B · 25621a | 1.54 ms · 443135B · 1460a | 19.09 ms · 14005332B · 164946a | 3.371 ms · 1367677B · 16944a | — | 4.783 ms · 2501444B · 88439a |
| fnv1a64 | 114.6 µs · 16400B · 2049a | 115 µs · 16400B · 2049a | 1.148 µs · 16400B · 2049a | 99.8× | — | 903.1 ns · 0B · 0a | 173.4 µs · 120808B · 3838a | — | 1.468 ms · 608258B · 18475a | 388.6 µs · 162921B · 7429a | — | 154.7 µs · 17282B · 2074a |
| host-call | 462.7 µs · 41752B · 3080a | 472.2 µs · 41752B · 3080a | 473.5 µs · 41752B · 3080a | 0.977× | — | 3.32 µs · 0B · 0a | 184.3 µs · 139264B · 3073a | 133.7 µs · 22536B · 1079a | 792.3 µs · 158048B · 14585a | 106.9 µs · 14920B · 1799a | — | 592.8 µs · 340637B · 9231a |
| i64-wide-fib | 27.03 ms · 2913456B · 364178a | 20.4 ms · 1942304B · 242785a | 680.3 µs · 16B · 1a | 39.7× | — | 238.6 µs · 0B · 0a | 23.6 µs · 90520B · 52a | — | 157.6 ms · 64193256B · 1942305a | 345.2 ms · 253472944B · 4248842a | — | 130.2 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 972.8 µs · 0B · 0a | 971 µs · 0B · 0a | 60.48 µs · 0B · 0a | 16.1× | 99.11 µs · 8B · 1a | 35.18 µs · 0B · 0a | 2.1 ms · 319346B · 28655a | 1.953 ms · 703B · 2a | 2.564 ms · 4680B · 39a | 11.26 ms · 10158205B · 109494a | — | 25.52 ms · 13061310B · 394061a |
| iterative-fib | 885.9 ns · 0B · 0a | 875.4 ns · 0B · 0a | 84.05 ns · 0B · 0a | 10.5× | 86.01 ns · 8B · 1a | 12.47 ns · 0B · 0a | 24.7 µs · 90592B · 61a | 1.156 µs · 160B · 0a | 4.279 µs · 368B · 20a | 6.175 µs · 2448B · 88a | — | 6.146 µs · 944B · 81a |
| mandelbrot | 228.6 µs · 0B · 0a | 191.4 µs · 0B · 0a | 11.25 µs · 0B · 0a | 20.3× | — | 6.324 µs · 0B · 0a | 963.8 µs · 292345B · 25008a | 493.2 µs · 169407B · 661a | 8.32 ms · 5558646B · 104191a | 1.499 ms · 324977B · 23643a | — | 1.522 ms · 365400B · 22513a |
| map-churn | 2.47 ms · 786608B · 49a | 2.475 ms · 786608B · 49a | 661.7 µs · 786608B · 49a | 3.73× | — | 687.6 µs · 19024B · 5a | — | 11.81 ms · 7213838B · 6564a | 15.57 ms · 2369293B · 176707a | — | — | 51.46 ms · 24395133B · 725811a |
| map-iter | 3.137 ms · 249040B · 24645a | 3.062 ms · 249040B · 24645a | 3.036 ms · 249040B · 24645a | 1.03× | — | 536.2 µs · 19024B · 5a | — | 12.38 ms · 6177856B · 26325a | 23.13 ms · 13957136B · 201529a | — | — | 6.001 ms · 972938B · 93724a |
| map-ops | 60.78 µs · 12976B · 4a | 60.69 µs · 12976B · 4a | 11.73 µs · 12976B · 4a | 5.18× | — | 11.12 µs · 4904B · 3a | — | 286.2 µs · 114327B · 198a | 381.4 µs · 66728B · 4078a | — | — | 1.169 ms · 501515B · 15813a |
| map-string | 6.504 ms · 174184B · 9244a | 6.491 ms · 174184B · 9244a | 2.091 ms · 630992B · 13020a | 3.11× | — | 1.115 ms · 52632B · 2112a | 8.363 ms · 1463601B · 126292a | 9.656 ms · 967158B · 9917a | 16.34 ms · 590609B · 59508a | 8.818 ms · 1037334B · 80210a | — | 9.365 ms · 1281250B · 94104a |
| mat-mul | 311.9 µs · 6216B · 6a | 311.3 µs · 6216B · 6a | 8.68 µs · 6216B · 6a | 35.9× | — | 5.558 µs · 6144B · 3a | 1.363 ms · 431714B · 34871a | 672.4 µs · 143168B · 478a | 1.209 ms · 61304B · 537a | 1.445 ms · 90713B · 9350a | — | 929.1 µs · 36613B · 6036a |
| n-body | 498 µs · 504B · 14a | 413.3 µs · 504B · 14a | 18.9 µs · 504B · 14a | 26.3× | — | 7.358 µs · 0B · 0a | 1.484 ms · 386897B · 35892a | 1.215 ms · 258913B · 2002a | 3.348 ms · 658435B · 81545a | 2.438 ms · 382715B · 34975a | — | 1.756 ms · 445464B · 20669a |
| n-queens | 286.4 µs · 120B · 6a | 277.6 µs · 120B · 6a | 31.78 µs · 120B · 6a | 9.01× | — | 6.008 µs · 0B · 0a | 966.6 µs · 234865B · 17784a | 572.4 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.442 ms · 410346B · 5147a | — | 2.034 ms · 766005B · 33371a |
| naive-checksum | 188.9 µs · 0B · 0a | 108.3 µs · 0B · 0a | 8.735 µs · 0B · 0a | 21.6× | — | 2.76 µs · 0B · 0a | 615.7 µs · 235753B · 18206a | 480.5 µs · 174768B · 682a | 868.7 µs · 155640B · 19402a | 775.7 µs · 163817B · 20409a | — | 311.7 µs · 8977B · 2071a |
| permutation-flips | 103.4 µs · 7680B · 128a | 104 µs · 7680B · 128a | 17.23 µs · 7680B · 128a | 6× | — | 1.893 ns · 0B · 0a | 566.5 µs · 292857B · 9856a | 236.7 µs · 78808B · 451a | 530 µs · 122504B · 765a | 494.8 µs · 111976B · 2368a | — | 1.018 µs · 528B · 13a |
| recursive-fib-20 | 580 µs · 0B · 0a | 582.1 µs · 0B · 0a | 47.39 µs · 0B · 0a | 12.2× | 42.73 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.963 ms · 319346B · 28655a | 2.168 ms · 704B · 2a | 2.992 ms · 4680B · 39a | 11.52 ms · 9807911B · 109494a | — | 10.98 ms · 8302713B · 192848a |
| recursive-fib-35 | 792.5 ms · 0B · 0a | 789.9 ms · 0B · 0a | 63.9 ms · 0B · 0a | 12.4× | 58.23 ms · 8B · 1a | 29.19 ms · 0B · 0a | 2.605 s · 312797376B · 39088167a | 2.957 s · 971008B · 3793a | 4.051 s · 375360B · 46373a | 15.73 s · 13378018208B · 149349989a | — | — |
| sieve | 15.32 µs · 1048B · 2a | 15.26 µs · 1048B · 2a | 961.9 ns · 1048B · 2a | 15.9× | 1.021 µs · 8B · 1a | 371.8 ns · 0B · 0a | 141.3 µs · 122504B · 1611a | 51.2 µs · 18416B · 44a | 84.32 µs · 1872B · 25a | 76.91 µs · 5704B · 30a | — | 81.22 µs · 4368B · 795a |
| sort-stress | 388.1 µs · 5136B · 512a | 369.7 µs · 5136B · 512a | 12.79 µs · 5136B · 512a | 30.3× | — | 5.306 µs · 1024B · 2a | 1.3 ms · 270945B · 19965a | 844.9 µs · 36568B · 365a | 1.795 ms · 49104B · 3621a | 1.782 ms · 23448B · 2034a | — | 924.9 µs · 17473B · 1708a |
| spectral-norm | 433.8 µs · 648B · 6a | 343.8 µs · 648B · 6a | 8.763 µs · 648B · 6a | 49.5× | — | 7.037 µs · 576B · 3a | 2.069 ms · 571371B · 54822a | 1.088 ms · 234784B · 925a | 2.48 ms · 275337B · 33729a | 4.68 ms · 2457136B · 52718a | — | 4.148 ms · 2448002B · 74233a |
| string-build | 607.3 µs · 85408B · 4107a | 594 µs · 85408B · 4107a | 474.5 µs · 85408B · 4107a | 1.28× | — | 371 µs · 855889B · 5001a | 2.485 ms · 2211274B · 36101a | 2.33 ms · 1078110B · 13859a | 3.193 ms · 1147381B · 26883a | 2.739 ms · 1326243B · 24469a | — | 3.122 ms · 2372771B · 41432a |
| string-compare | 991.1 µs · 21136B · 1284a | 992 µs · 21136B · 1284a | 218.8 µs · 21136B · 1284a | 4.53× | — | 65.16 µs · 9632B · 1585a | 1.672 ms · 296281B · 20528a | 1.131 ms · 59712B · 3431a | 2.331 ms · 50744B · 3848a | 1.819 ms · 209521B · 5520a | — | 2.361 ms · 503613B · 31846a |
| struct-tree-walk | 249.5 µs · 768B · 8a | 249.7 µs · 768B · 8a | 102.1 µs · 768B · 8a | 2.44× | — | 1.893 ns · 0B · 0a | 649.6 µs · 458379B · 5114a | 1.379 ms · 818512B · 11253a | 1.08 ms · 558960B · 6149a | 3.476 ms · 2570669B · 34797a | — | 1.201 µs · 600B · 17a |
| tail-ping-pong | 21.7 µs · 0B · 0a | 21.72 µs · 0B · 0a | 481.1 ns · 0B · 0a | 45.1× | — | 891.1 ns · 0B · 0a | 111.3 µs · 106112B · 2001a | 35.83 µs · 21856B · 85a | 112.3 µs · 13984B · 1726a | 116.1 µs · 14280B · 1731a | — | 554.5 µs · 348831B · 9016a |
| tail-sum | 21.62 µs · 0B · 0a | 21.72 µs · 0B · 0a | 657.4 ns · 0B · 0a | 32.9× | — | 302.6 ns · 0B · 0a | 108.1 µs · 106112B · 2001a | 35.71 µs · 21856B · 85a | 113.4 µs · 13984B · 1726a | 116.7 µs · 14280B · 1731a | — | 83.73 µs · 4608B · 1017a |
| typed-array-sum | 5.737 µs · 0B · 0a | 5.667 µs · 0B · 0a | 262.7 ns · 0B · 0a | 21.8× | 265.8 ns · 8B · 1a | 1.864 ns · 0B · 0a | 45.54 µs · 94208B · 513a | 8.338 µs · 4000B · 15a | 27.48 µs · 2080B · 238a | 17.53 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108.2 µs · 18424B · 2046a | 107.9 µs · 18424B · 2046a | 1.37 µs · 18424B · 2046a | 79× | — | 356.3 ns · 0B · 0a | 103.7 µs · 107608B · 2188a | — | 993.7 µs · 447253B · 12735a | 436.2 µs · 199938B · 7772a | — | 101.5 µs · 13545B · 1317a |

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
