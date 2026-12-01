# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.247 µs · 0B · 0a | 8.266 µs · 0B · 0a | 5.343 µs · 0B · 0a | 1.54× | — | 2.294 µs · 1024B · 128a | 38.07 µs · 96289B · 388a | 17.55 µs · 14376B · 256a | 71.89 µs · 78016B · 770a | 14.65 µs · 5712B · 266a | — | 30.61 µs · 2308B · 276a |
| any-add-fused | 6.212 ms · 0B · 0a | 6.135 ms · 0B · 0a | 434.9 µs · 0B · 0a | 14.3× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.53 ms · 1600952B · 200021a |
| any-add-split | 9.02 ms · 0B · 0a | 8.99 ms · 0B · 0a | 441.4 µs · 0B · 0a | 20.4× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.54 ms · 1600980B · 200021a |
| binary-trees | 1.726 ms · 768B · 8a | 1.719 ms · 768B · 8a | 616.6 µs · 768B · 8a | 2.8× | — | 299.2 µs · 201936B · 8414a | 3.954 ms · 1468186B · 62877a | 10.56 ms · 6995681B · 92703a | 9.108 ms · 5198695B · 69052a | 27.92 ms · 19457589B · 280714a | — | 30.24 ms · 15128169B · 446106a |
| branch-tree | 918.2 ns · 0B · 0a | 19.55 ns · 0B · 0a | 88.73 ns · 0B · 0a | 10.3× | 625.3 ns · 16B · 1a | 161.2 ns · 0B · 0a | 46.37 µs · 95384B · 660a | 15.11 µs · 2463B · 9a | 26.92 µs · 1992B · 196a | 24.53 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| checked-sum | 5.082 ms · 0B · 0a | 4.708 ms · 0B · 0a | 238.8 µs · 0B · 0a | 21.3× | — | 87.98 µs · 0B · 0a | 15.97 ms · 4090053B · 499991a | — | 32.73 ms · 4780619B · 597520a | 17.92 ms · 3982816B · 497781a | — | 16.22 ms · 1600968B · 200022a |
| closure-counter | 5.179 µs · 64B · 2a | 5.158 µs · 64B · 2a | 911.9 ns · 64B · 2a | 5.68× | — | 40.22 ns · 0B · 0a | 40.88 µs · 92272B · 261a | 13.23 µs · 151B · 3a | 19.16 µs · 1264B · 13a | 82.04 µs · 58312B · 659a | — | 93.56 µs · 35629B · 922a |
| coroutine-gen | 58.01 µs · 128B · 2a | 57.9 µs · 128B · 2a | 58.08 µs · 128B · 2a | 0.999× | — | 42.27 µs · 208B · 7a | — | 334.6 µs · 149936B · 649a | 620 µs · 330649B · 6719a | 204.5 µs · 91800B · 3646a | — | — |
| fannkuch | 654.2 µs · 34608B · 1442a | 626.7 µs · 34608B · 1442a | 214.5 µs · 34608B · 1442a | 3.05× | — | 35.78 µs · 17280B · 720a | 2.058 ms · 456578B · 25621a | 1.55 ms · 443137B · 1460a | 19.57 ms · 14005346B · 164946a | 3.441 ms · 1367681B · 16944a | — | 4.898 ms · 2501431B · 88439a |
| fnv1a64 | 117.9 µs · 16400B · 2049a | 117.4 µs · 16400B · 2049a | 1.144 µs · 16400B · 2049a | 103× | — | 903.7 ns · 0B · 0a | 162.5 µs · 120808B · 3838a | — | 1.507 ms · 608257B · 18475a | 400.7 µs · 162921B · 7429a | — | 155.8 µs · 17282B · 2074a |
| host-call | 486 µs · 41752B · 3080a | 492.2 µs · 41752B · 3080a | 480.6 µs · 41752B · 3080a | 1.01× | — | 3.344 µs · 0B · 0a | 189.4 µs · 139264B · 3073a | 133.5 µs · 22536B · 1079a | 832 µs · 158048B · 14585a | 107.7 µs · 14920B · 1799a | — | 605.5 µs · 340637B · 9231a |
| i64-wide-fib | 26.98 ms · 2913456B · 364178a | 20.22 ms · 1942288B · 242785a | 681.6 µs · 16B · 1a | 39.6× | — | 239.4 µs · 0B · 0a | 23.47 µs · 90520B · 52a | — | 162.7 ms · 64193200B · 1942305a | 348.1 ms · 253472800B · 4248841a | — | 135.3 ms · 98686565B · 2138708a |
| indirect-recursive-fib | 973.7 µs · 0B · 0a | 975.4 µs · 0B · 0a | 60.51 µs · 0B · 0a | 16.1× | 99.66 µs · 8B · 1a | 35.03 µs · 0B · 0a | 2.115 ms · 319346B · 28655a | 1.946 ms · 704B · 2a | 2.578 ms · 4680B · 39a | 11.89 ms · 10158181B · 109494a | — | 25.96 ms · 13061359B · 394062a |
| iterative-fib | 887.4 ns · 0B · 0a | 872.3 ns · 0B · 0a | 81.47 ns · 0B · 0a | 10.9× | 85.62 ns · 8B · 1a | 11.9 ns · 0B · 0a | 24.57 µs · 90592B · 61a | 1.148 µs · 160B · 0a | 4.278 µs · 368B · 20a | 6.23 µs · 2448B · 88a | — | 6.179 µs · 944B · 81a |
| mandelbrot | 228.1 µs · 0B · 0a | 190.7 µs · 0B · 0a | 11.28 µs · 0B · 0a | 20.2× | — | 6.321 µs · 0B · 0a | 983.8 µs · 292345B · 25008a | 495.6 µs · 169408B · 661a | 8.434 ms · 5558653B · 104191a | 1.539 ms · 324978B · 23643a | — | 1.565 ms · 365405B · 22513a |
| map-churn | 2.52 ms · 786608B · 49a | 2.521 ms · 786608B · 49a | 699.8 µs · 786608B · 49a | 3.6× | — | 690 µs · 19024B · 5a | — | 11.51 ms · 7213819B · 6563a | 15.89 ms · 2369300B · 176707a | — | — | 54.41 ms · 24395154B · 725811a |
| map-iter | 3.061 ms · 249040B · 24645a | 3.083 ms · 249040B · 24645a | 2.996 ms · 249040B · 24645a | 1.02× | — | 537.2 µs · 19024B · 5a | — | 12.67 ms · 6177866B · 26325a | 23.24 ms · 13957110B · 201529a | — | — | 6.034 ms · 972953B · 93724a |
| map-ops | 62.87 µs · 12976B · 4a | 61.71 µs · 12976B · 4a | 12.04 µs · 12976B · 4a | 5.22× | — | 11.12 µs · 4904B · 3a | — | 282.7 µs · 114328B · 198a | 387.8 µs · 66728B · 4078a | — | — | 1.2 ms · 501520B · 15813a |
| map-string | 6.552 ms · 174184B · 9244a | 6.551 ms · 174184B · 9244a | 2.085 ms · 698496B · 13788a | 3.14× | — | 1.117 ms · 52632B · 2112a | 8.408 ms · 1463603B · 126292a | 9.548 ms · 967134B · 9917a | 16.22 ms · 590601B · 59508a | 8.846 ms · 1037334B · 80210a | — | 9.405 ms · 1281244B · 94104a |
| mat-mul | 313 µs · 6216B · 6a | 312.2 µs · 6216B · 6a | 8.833 µs · 6216B · 6a | 35.4× | — | 5.757 µs · 6144B · 3a | 1.391 ms · 431714B · 34871a | 669.5 µs · 143168B · 478a | 1.218 ms · 61304B · 537a | 1.461 ms · 90712B · 9350a | — | 935.1 µs · 36615B · 6036a |
| n-body | 501.2 µs · 504B · 14a | 414 µs · 504B · 14a | 18.96 µs · 504B · 14a | 26.4× | — | 7.344 µs · 0B · 0a | 1.549 ms · 386898B · 35892a | 1.23 ms · 258913B · 2002a | 3.45 ms · 658435B · 81545a | 2.493 ms · 382715B · 34975a | — | 1.781 ms · 445467B · 20669a |
| n-queens | 272.9 µs · 120B · 6a | 314.8 µs · 120B · 6a | 31.7 µs · 120B · 6a | 8.61× | — | 6.037 µs · 0B · 0a | 975.8 µs · 234865B · 17784a | 572 µs · 14423B · 63a | 1.104 ms · 7424B · 35a | 1.47 ms · 410346B · 5147a | — | 2.033 ms · 766001B · 33371a |
| naive-checksum | 188.4 µs · 0B · 0a | 107.9 µs · 0B · 0a | 8.695 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 631.3 µs · 235753B · 18206a | 483.9 µs · 174768B · 682a | 894 µs · 155640B · 19402a | 818.3 µs · 163817B · 20409a | — | 314.1 µs · 8977B · 2071a |
| permutation-flips | 104.5 µs · 7680B · 128a | 104 µs · 7680B · 128a | 17.33 µs · 7680B · 128a | 6.03× | — | 1.876 ns · 0B · 0a | 572.1 µs · 292858B · 9856a | 237.3 µs · 78808B · 451a | 532.2 µs · 122504B · 765a | 504.5 µs · 111976B · 2368a | — | 1.066 µs · 528B · 13a |
| recursive-fib-20 | 574.4 µs · 0B · 0a | 581.9 µs · 0B · 0a | 47.6 µs · 0B · 0a | 12.1× | 42.76 µs · 8B · 1a | 21.41 µs · 0B · 0a | 1.989 ms · 319346B · 28655a | 2.16 ms · 704B · 2a | 3.065 ms · 4680B · 39a | 12.01 ms · 9807916B · 109494a | — | 11.06 ms · 8302690B · 192848a |
| recursive-fib-35 | 784.2 ms · 0B · 0a | 793.3 ms · 0B · 0a | 64.04 ms · 0B · 0a | 12.2× | 58.19 ms · 8B · 1a | 29.09 ms · 0B · 0a | 2.651 s · 312797392B · 39088168a | 2.954 s · 971008B · 3793a | 4.178 s · 375360B · 46373a | 16.38 s · 13378015056B · 149349954a | — | — |
| sieve | 15.13 µs · 1048B · 2a | 15.17 µs · 1048B · 2a | 947 ns · 1048B · 2a | 16× | 1.029 µs · 8B · 1a | 351.6 ns · 0B · 0a | 142.7 µs · 122504B · 1611a | 51.07 µs · 18416B · 44a | 84.38 µs · 1872B · 25a | 76.54 µs · 5704B · 30a | — | 82.11 µs · 4368B · 795a |
| sort-stress | 389.2 µs · 5136B · 512a | 371.9 µs · 5136B · 512a | 12.8 µs · 5136B · 512a | 30.4× | — | 5.835 µs · 1024B · 2a | 1.326 ms · 270945B · 19965a | 855.8 µs · 36568B · 365a | 1.799 ms · 49104B · 3621a | 1.773 ms · 23448B · 2034a | — | 927.8 µs · 17474B · 1708a |
| spectral-norm | 426.5 µs · 648B · 6a | 344.3 µs · 648B · 6a | 8.333 µs · 648B · 6a | 51.2× | — | 7.067 µs · 576B · 3a | 2.107 ms · 571370B · 54822a | 1.094 ms · 234784B · 925a | 2.528 ms · 275337B · 33729a | 4.741 ms · 2457132B · 52718a | — | 4.189 ms · 2447997B · 74233a |
| string-build | 623.3 µs · 85408B · 4107a | 615 µs · 85408B · 4107a | 559.9 µs · 85408B · 4107a | 1.11× | — | 389.8 µs · 855888B · 5001a | 2.494 ms · 2211272B · 36101a | 2.351 ms · 1078112B · 13859a | 3.217 ms · 1147387B · 26883a | 2.518 ms · 1326244B · 24469a | — | 3.132 ms · 2372791B · 41432a |
| string-compare | 1.004 ms · 21136B · 1284a | 1.003 ms · 21136B · 1284a | 219.1 µs · 21136B · 1284a | 4.58× | — | 63.48 µs · 9632B · 1585a | 1.71 ms · 296282B · 20528a | 1.148 ms · 59712B · 3431a | 2.339 ms · 50744B · 3848a | 1.829 ms · 209521B · 5520a | — | 2.38 ms · 503616B · 31846a |
| struct-tree-walk | 258.4 µs · 768B · 8a | 258.9 µs · 768B · 8a | 111.3 µs · 768B · 8a | 2.32× | — | 1.875 ns · 0B · 0a | 662.9 µs · 458379B · 5114a | 1.373 ms · 818512B · 11253a | 1.112 ms · 558960B · 6149a | 3.582 ms · 2570665B · 34797a | — | 1.24 µs · 600B · 17a |
| tail-ping-pong | 21.72 µs · 0B · 0a | 21.72 µs · 0B · 0a | 478.3 ns · 0B · 0a | 45.4× | — | 891 ns · 0B · 0a | 109.8 µs · 106112B · 2001a | 36.06 µs · 21856B · 85a | 113.1 µs · 13984B · 1726a | 117.6 µs · 14280B · 1731a | — | 573.2 µs · 348834B · 9016a |
| tail-sum | 21.68 µs · 0B · 0a | 21.74 µs · 0B · 0a | 672 ns · 0B · 0a | 32.3× | — | 302.1 ns · 0B · 0a | 108.9 µs · 106112B · 2001a | 36.02 µs · 21856B · 85a | 113.4 µs · 13984B · 1726a | 117.2 µs · 14280B · 1731a | — | 84.91 µs · 4608B · 1017a |
| typed-array-sum | 5.594 µs · 0B · 0a | 5.607 µs · 0B · 0a | 259.5 ns · 0B · 0a | 21.6× | 264.5 ns · 8B · 1a | 1.88 ns · 0B · 0a | 46.68 µs · 94208B · 513a | 8.378 µs · 4000B · 15a | 27.3 µs · 2080B · 238a | 17.34 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.5 µs · 18424B · 2046a | 106.2 µs · 18424B · 2046a | 1.34 µs · 18424B · 2046a | 79.5× | — | 361.4 ns · 0B · 0a | 104.5 µs · 107608B · 2188a | — | 1.016 ms · 447254B · 12736a | 449.3 µs · 199938B · 7772a | — | 102.4 µs · 13545B · 1317a |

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
