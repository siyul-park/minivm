# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.293 µs · 0B · 0a | 8.374 µs · 0B · 0a | 5.328 µs · 0B · 0a | 1.56× | — | 2.249 µs · 1024B · 128a | 36.53 µs · 96289B · 388a | 17.02 µs · 14376B · 256a | 69.5 µs · 78016B · 770a | 14.08 µs · 5712B · 266a | — | 30.72 µs · 2308B · 276a |
| any-add-fused | 6.249 ms · 0B · 0a | 6.217 ms · 0B · 0a | 434.8 µs · 0B · 0a | 14.4× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.45 ms · 1600961B · 200021a |
| any-add-split | 8.846 ms · 0B · 0a | 8.846 ms · 0B · 0a | 438 µs · 0B · 0a | 20.2× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.49 ms · 1600952B · 200021a |
| binary-trees | 1.709 ms · 768B · 8a | 1.718 ms · 768B · 8a | 614.4 µs · 768B · 8a | 2.78× | — | 291 µs · 201936B · 8414a | 3.818 ms · 1468183B · 62877a | 10.44 ms · 6995675B · 92703a | 9.005 ms · 5198696B · 69052a | 27.34 ms · 19457588B · 280714a | — | 28.4 ms · 15128161B · 446106a |
| branch-tree | 1.008 µs · 0B · 0a | 16.44 ns · 0B · 0a | 82.34 ns · 0B · 0a | 12.2× | 626.1 ns · 16B · 1a | 160.6 ns · 0B · 0a | 45.91 µs · 95384B · 660a | 15.02 µs · 2464B · 9a | 26.41 µs · 1992B · 196a | 24.3 µs · 2168B · 203a | — | 20.64 µs · 1640B · 219a |
| checked-sum | 5.085 ms · 0B · 0a | 4.711 ms · 0B · 0a | 240.3 µs · 0B · 0a | 21.2× | — | 89.01 µs · 0B · 0a | 16.07 ms · 4090056B · 499991a | — | 31.26 ms · 4780619B · 597520a | 18.12 ms · 3982815B · 497781a | — | 16.12 ms · 1601013B · 200022a |
| closure-counter | 5.158 µs · 64B · 2a | 5.146 µs · 64B · 2a | 946.9 ns · 64B · 2a | 5.45× | — | 40.14 ns · 0B · 0a | 40.28 µs · 92272B · 261a | 12.95 µs · 151B · 3a | 19.16 µs · 1264B · 13a | 77.96 µs · 58312B · 659a | — | 90.32 µs · 35629B · 922a |
| coroutine-gen | 57.92 µs · 128B · 2a | 58.22 µs · 128B · 2a | 58.07 µs · 128B · 2a | 0.997× | — | 42.53 µs · 208B · 7a | — | 344.6 µs · 149936B · 649a | 608.9 µs · 330650B · 6719a | 203.5 µs · 91800B · 3646a | — | — |
| fannkuch | 656.7 µs · 34608B · 1442a | 622.3 µs · 34608B · 1442a | 213.4 µs · 34608B · 1442a | 3.08× | — | 35.69 µs · 17280B · 720a | 2.06 ms · 456579B · 25621a | 1.527 ms · 443136B · 1460a | 19.43 ms · 14005371B · 164946a | 3.357 ms · 1367677B · 16944a | — | 4.725 ms · 2501438B · 88439a |
| fnv1a64 | 113.1 µs · 16400B · 2049a | 112.9 µs · 16400B · 2049a | 1.147 µs · 16400B · 2049a | 98.6× | — | 902.5 ns · 0B · 0a | 161.9 µs · 120808B · 3838a | — | 1.401 ms · 608252B · 18475a | 372.5 µs · 162921B · 7429a | — | 153.4 µs · 17282B · 2074a |
| host-call | 453.7 µs · 41752B · 3080a | 464.1 µs · 41752B · 3080a | 463.2 µs · 41752B · 3080a | 0.98× | — | 3.311 µs · 0B · 0a | 180 µs · 139264B · 3073a | 130.2 µs · 22536B · 1079a | 767.4 µs · 158048B · 14585a | 105.2 µs · 14920B · 1799a | — | 547.5 µs · 340638B · 9231a |
| i64-wide-fib | 26.15 ms · 2913456B · 364178a | 19.6 ms · 1942304B · 242785a | 679.7 µs · 16B · 1a | 38.5× | — | 239.5 µs · 0B · 0a | 25.14 µs · 90520B · 52a | — | 158.4 ms · 64193208B · 1942305a | 345.3 ms · 253472608B · 4248841a | — | 119.2 ms · 98686586B · 2138708a |
| indirect-recursive-fib | 973.4 µs · 0B · 0a | 974.1 µs · 0B · 0a | 60.5 µs · 0B · 0a | 16.1× | 99.4 µs · 8B · 1a | 34.75 µs · 0B · 0a | 2.056 ms · 319345B · 28655a | 1.944 ms · 704B · 2a | 2.563 ms · 4680B · 39a | 11.5 ms · 10158188B · 109494a | — | 24.02 ms · 13061316B · 394061a |
| iterative-fib | 891.8 ns · 0B · 0a | 876.3 ns · 0B · 0a | 80.22 ns · 0B · 0a | 11.1× | 84.32 ns · 8B · 1a | 11.89 ns · 0B · 0a | 25.07 µs · 90592B · 61a | 1.144 µs · 160B · 0a | 4.243 µs · 368B · 20a | 5.973 µs · 2448B · 88a | — | 6.117 µs · 944B · 81a |
| mandelbrot | 228.5 µs · 0B · 0a | 191.6 µs · 0B · 0a | 11.27 µs · 0B · 0a | 20.3× | — | 6.325 µs · 0B · 0a | 933.9 µs · 292346B · 25008a | 477.2 µs · 169408B · 661a | 8.022 ms · 5558649B · 104191a | 1.447 ms · 324978B · 23643a | — | 1.516 ms · 365399B · 22513a |
| map-churn | 2.438 ms · 786608B · 49a | 2.445 ms · 786608B · 49a | 656.7 µs · 786608B · 49a | 3.71× | — | 685.7 µs · 19024B · 5a | — | 11.37 ms · 7213799B · 6563a | 15.51 ms · 2369296B · 176707a | — | — | 52.21 ms · 24395173B · 725811a |
| map-iter | 3.02 ms · 249040B · 24645a | 3.015 ms · 249040B · 24645a | 2.96 ms · 249040B · 24645a | 1.02× | — | 535.1 µs · 19024B · 5a | — | 12.49 ms · 6177866B · 26325a | 22.18 ms · 13957103B · 201529a | — | — | 5.943 ms · 972956B · 93724a |
| map-ops | 60.73 µs · 12976B · 4a | 60.7 µs · 12976B · 4a | 11.66 µs · 12976B · 4a | 5.21× | — | 10.82 µs · 4904B · 3a | — | 277.2 µs · 114328B · 198a | 373.9 µs · 66728B · 4078a | — | — | 1.084 ms · 501518B · 15813a |
| map-string | 6.594 ms · 174184B · 9244a | 6.529 ms · 174184B · 9244a | 2.076 ms · 472056B · 12098a | 3.18× | — | 1.115 ms · 52632B · 2112a | 8.112 ms · 1463605B · 126292a | 9.42 ms · 967156B · 9917a | 16.02 ms · 590605B · 59508a | 8.658 ms · 1037327B · 80210a | — | 9.292 ms · 1281243B · 94104a |
| mat-mul | 312 µs · 6216B · 6a | 311.7 µs · 6216B · 6a | 8.707 µs · 6216B · 6a | 35.8× | — | 5.476 µs · 6144B · 3a | 1.342 ms · 431714B · 34871a | 661.5 µs · 143168B · 478a | 1.204 ms · 61304B · 537a | 1.453 ms · 90713B · 9350a | — | 930 µs · 36614B · 6036a |
| n-body | 498.7 µs · 504B · 14a | 414.1 µs · 504B · 14a | 18.83 µs · 504B · 14a | 26.5× | — | 7.346 µs · 0B · 0a | 1.452 ms · 386898B · 35892a | 1.213 ms · 258913B · 2002a | 3.242 ms · 658435B · 81545a | 2.387 ms · 382715B · 34975a | — | 1.734 ms · 445468B · 20669a |
| n-queens | 274.7 µs · 120B · 6a | 317.8 µs · 120B · 6a | 31.72 µs · 120B · 6a | 8.66× | — | 6.002 µs · 0B · 0a | 930 µs · 234866B · 17784a | 567.9 µs · 14423B · 63a | 1.107 ms · 7424B · 35a | 1.375 ms · 410346B · 5147a | — | 1.998 ms · 766002B · 33371a |
| naive-checksum | 188.2 µs · 0B · 0a | 108.1 µs · 0B · 0a | 8.712 µs · 0B · 0a | 21.6× | — | 2.758 µs · 0B · 0a | 587.3 µs · 235753B · 18206a | 471.4 µs · 174768B · 682a | 850.4 µs · 155640B · 19402a | 757.8 µs · 163816B · 20409a | — | 310.9 µs · 8977B · 2071a |
| permutation-flips | 103.2 µs · 7680B · 128a | 103.5 µs · 7680B · 128a | 16.32 µs · 7680B · 128a | 6.32× | — | 1.876 ns · 0B · 0a | 555.2 µs · 292857B · 9856a | 229.9 µs · 78808B · 451a | 524 µs · 122504B · 765a | 479.8 µs · 111976B · 2368a | — | 975.7 ns · 528B · 13a |
| recursive-fib-20 | 574.5 µs · 0B · 0a | 596.2 µs · 0B · 0a | 47.38 µs · 0B · 0a | 12.1× | 42.75 µs · 8B · 1a | 21.42 µs · 0B · 0a | 1.904 ms · 319347B · 28655a | 2.194 ms · 703B · 2a | 2.999 ms · 4680B · 39a | 11.5 ms · 9807920B · 109494a | — | 10.86 ms · 8302728B · 192848a |
| recursive-fib-35 | 784.2 ms · 0B · 0a | 788.9 ms · 0B · 0a | 64.56 ms · 0B · 0a | 12.1× | 58.2 ms · 8B · 1a | 29.72 ms · 0B · 0a | 2.553 s · 312797488B · 39088169a | 2.953 s · 971008B · 3793a | 4.077 s · 375360B · 46373a | 15.48 s · 13378019392B · 149349973a | — | — |
| sieve | 15.14 µs · 1048B · 2a | 15.2 µs · 1048B · 2a | 930.4 ns · 1048B · 2a | 16.3× | 1.036 µs · 8B · 1a | 351.4 ns · 0B · 0a | 139.6 µs · 122504B · 1611a | 50.84 µs · 18416B · 44a | 84.23 µs · 1872B · 25a | 76.56 µs · 5704B · 30a | — | 81.44 µs · 4368B · 795a |
| sort-stress | 390.4 µs · 5136B · 512a | 371.5 µs · 5136B · 512a | 12.71 µs · 5136B · 512a | 30.7× | — | 5.811 µs · 1024B · 2a | 1.261 ms · 270945B · 19965a | 853.4 µs · 36568B · 365a | 1.804 ms · 49104B · 3621a | 1.774 ms · 23448B · 2034a | — | 930.1 µs · 17473B · 1708a |
| spectral-norm | 432.9 µs · 648B · 6a | 349.2 µs · 648B · 6a | 8.358 µs · 648B · 6a | 51.8× | — | 7.042 µs · 576B · 3a | 1.994 ms · 571370B · 54822a | 1.085 ms · 234784B · 925a | 2.448 ms · 275337B · 33729a | 4.496 ms · 2457136B · 52718a | — | 4.036 ms · 2448010B · 74233a |
| string-build | 598.1 µs · 85408B · 4107a | 586 µs · 85408B · 4107a | 536.3 µs · 85408B · 4107a | 1.12× | — | 362 µs · 855888B · 5001a | 2.467 ms · 2211271B · 36101a | 2.307 ms · 1078109B · 13859a | 3.13 ms · 1147382B · 26883a | 2.439 ms · 1326243B · 24469a | — | 3.05 ms · 2372778B · 41432a |
| string-compare | 1.005 ms · 21136B · 1284a | 1.006 ms · 21136B · 1284a | 216.2 µs · 21136B · 1284a | 4.65× | — | 61.86 µs · 9632B · 1585a | 1.661 ms · 296282B · 20528a | 1.125 ms · 59713B · 3431a | 2.333 ms · 50744B · 3848a | 1.823 ms · 209521B · 5520a | — | 2.348 ms · 503618B · 31846a |
| struct-tree-walk | 257.1 µs · 768B · 8a | 257.2 µs · 768B · 8a | 111.6 µs · 768B · 8a | 2.3× | — | 1.875 ns · 0B · 0a | 642.6 µs · 458379B · 5114a | 1.319 ms · 818513B · 11253a | 1.056 ms · 558960B · 6149a | 3.383 ms · 2570663B · 34797a | — | 1.169 µs · 600B · 17a |
| tail-ping-pong | 21.5 µs · 0B · 0a | 21.63 µs · 0B · 0a | 476.3 ns · 0B · 0a | 45.1× | — | 894.3 ns · 0B · 0a | 123.5 µs · 106112B · 2001a | 35.69 µs · 21856B · 85a | 110.2 µs · 13984B · 1726a | 117.2 µs · 14280B · 1731a | — | 528.4 µs · 348833B · 9016a |
| tail-sum | 21.63 µs · 0B · 0a | 21.68 µs · 0B · 0a | 673.3 ns · 0B · 0a | 32.1× | — | 301 ns · 0B · 0a | 108.6 µs · 106112B · 2001a | 35.65 µs · 21856B · 85a | 109.9 µs · 13984B · 1726a | 117.4 µs · 14280B · 1731a | — | 84.39 µs · 4608B · 1017a |
| typed-array-sum | 5.625 µs · 0B · 0a | 5.623 µs · 0B · 0a | 260.8 ns · 0B · 0a | 21.6× | 267.1 ns · 8B · 1a | 1.879 ns · 0B · 0a | 46.19 µs · 94208B · 513a | 8.344 µs · 4000B · 15a | 27.33 µs · 2080B · 238a | 16.96 µs · 2496B · 246a | — | — |
| xorshift-i64 | 101.6 µs · 18424B · 2046a | 101.4 µs · 18424B · 2046a | 1.366 µs · 18424B · 2046a | 74.4× | — | 361.7 ns · 0B · 0a | 103.7 µs · 107608B · 2188a | — | 931.3 µs · 447255B · 12735a | 415.6 µs · 199938B · 7772a | — | 101.5 µs · 13545B · 1317a |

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
