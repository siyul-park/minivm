# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.392 µs · 0B · 0a | 8.309 µs · 0B · 0a | 5.426 µs · 0B · 0a | 1.55× | — | 2.259 µs · 1024B · 128a | 37.68 µs · 96288B · 388a | 17.35 µs · 14376B · 256a | 69.56 µs · 78016B · 770a | 15.19 µs · 5712B · 266a | — | 31.22 µs · 2308B · 276a |
| any-add-fused | 6.216 ms · 0B · 0a | 6.157 ms · 0B · 0a | 435 µs · 0B · 0a | 14.3× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.46 ms · 1600974B · 200021a |
| any-add-split | 8.904 ms · 0B · 0a | 8.835 ms · 0B · 0a | 437.1 µs · 0B · 0a | 20.4× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.42 ms · 1600910B · 200021a |
| binary-trees | 1.698 ms · 768B · 8a | 1.696 ms · 768B · 8a | 616 µs · 768B · 8a | 2.76× | — | 300.5 µs · 201936B · 8414a | 3.846 ms · 1468183B · 62877a | 10.63 ms · 6995682B · 92703a | 8.989 ms · 5198700B · 69052a | 28.06 ms · 19457638B · 280714a | — | 28.34 ms · 15128169B · 446106a |
| branch-tree | 1.024 µs · 0B · 0a | 16.76 ns · 0B · 0a | 88.92 ns · 0B · 0a | 11.5× | 627.2 ns · 16B · 1a | 160.4 ns · 0B · 0a | 46.04 µs · 95384B · 660a | 15.28 µs · 2464B · 9a | 26.35 µs · 1992B · 196a | 23.93 µs · 2168B · 203a | — | 20.67 µs · 1640B · 219a |
| checked-sum | 5.063 ms · 0B · 0a | 4.714 ms · 0B · 0a | 238.8 µs · 0B · 0a | 21.2× | — | 87.96 µs · 0B · 0a | 15.8 ms · 4090061B · 499991a | — | 31.21 ms · 4780625B · 597520a | 17.99 ms · 3982820B · 497781a | — | 16.09 ms · 1600985B · 200022a |
| closure-counter | 5.244 µs · 64B · 2a | 5.203 µs · 64B · 2a | 896.5 ns · 64B · 2a | 5.85× | — | 40.12 ns · 0B · 0a | 43.08 µs · 92272B · 261a | 13.13 µs · 152B · 3a | 19.18 µs · 1264B · 13a | 81.52 µs · 58312B · 659a | — | 89.27 µs · 35628B · 922a |
| coroutine-gen | 58.08 µs · 128B · 2a | 57.91 µs · 128B · 2a | 58.04 µs · 128B · 2a | 1× | — | 42.36 µs · 208B · 7a | — | 331.9 µs · 149936B · 649a | 602.1 µs · 330649B · 6719a | 199.3 µs · 91800B · 3646a | — | — |
| fannkuch | 656.3 µs · 34608B · 1442a | 623.8 µs · 34608B · 1442a | 207.7 µs · 34608B · 1442a | 3.16× | — | 35.68 µs · 17280B · 720a | 2.004 ms · 456578B · 25621a | 1.547 ms · 443136B · 1460a | 19.54 ms · 14005342B · 164946a | 3.342 ms · 1367679B · 16944a | — | 4.802 ms · 2501438B · 88439a |
| fnv1a64 | 114.9 µs · 16400B · 2049a | 115.8 µs · 16400B · 2049a | 1.144 µs · 16400B · 2049a | 100× | — | 902.6 ns · 0B · 0a | 163.1 µs · 120808B · 3838a | — | 1.464 ms · 608254B · 18475a | 398.8 µs · 162921B · 7429a | — | 153.7 µs · 17282B · 2074a |
| host-call | 449.2 µs · 41752B · 3080a | 464.4 µs · 41752B · 3080a | 476.2 µs · 41752B · 3080a | 0.943× | — | 3.321 µs · 0B · 0a | 182.2 µs · 139264B · 3073a | 129.4 µs · 22536B · 1079a | 775.5 µs · 158049B · 14585a | 106.7 µs · 14920B · 1799a | — | 553.9 µs · 340636B · 9231a |
| i64-wide-fib | 26.59 ms · 2913440B · 364178a | 19.46 ms · 1942304B · 242785a | 680.1 µs · 16B · 1a | 39.1× | — | 239.7 µs · 0B · 0a | 23.31 µs · 90520B · 52a | — | 158.5 ms · 64193248B · 1942305a | 352.1 ms · 253472832B · 4248840a | — | 130.8 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 972.1 µs · 0B · 0a | 975 µs · 0B · 0a | 60.47 µs · 0B · 0a | 16.1× | 99 µs · 8B · 1a | 35.12 µs · 0B · 0a | 2.084 ms · 319345B · 28655a | 1.959 ms · 703B · 2a | 2.552 ms · 4680B · 39a | 11.5 ms · 10158180B · 109494a | — | 25.93 ms · 13061290B · 394061a |
| iterative-fib | 890.4 ns · 0B · 0a | 880.5 ns · 0B · 0a | 82.45 ns · 0B · 0a | 10.8× | 87.03 ns · 8B · 1a | 11.91 ns · 0B · 0a | 23.7 µs · 90592B · 61a | 1.16 µs · 159B · 0a | 4.257 µs · 368B · 20a | 6.228 µs · 2448B · 88a | — | 6.209 µs · 944B · 81a |
| mandelbrot | 227.6 µs · 0B · 0a | 191.3 µs · 0B · 0a | 11.26 µs · 0B · 0a | 20.2× | — | 6.319 µs · 0B · 0a | 971.9 µs · 292345B · 25008a | 484.4 µs · 169408B · 661a | 7.987 ms · 5558657B · 104191a | 1.534 ms · 324977B · 23643a | — | 1.557 ms · 365407B · 22513a |
| map-churn | 2.457 ms · 786608B · 49a | 2.477 ms · 786608B · 49a | 646.5 µs · 786608B · 49a | 3.8× | — | 686.2 µs · 19024B · 5a | — | 11.47 ms · 7213815B · 6563a | 16.09 ms · 2369296B · 176707a | — | — | 56.02 ms · 24395154B · 725811a |
| map-iter | 3.053 ms · 249040B · 24645a | 3.023 ms · 249040B · 24645a | 2.98 ms · 249040B · 24645a | 1.02× | — | 534.4 µs · 19024B · 5a | — | 12.61 ms · 6177864B · 26325a | 22.84 ms · 13957118B · 201529a | — | — | 5.998 ms · 972938B · 93724a |
| map-ops | 60.5 µs · 12976B · 4a | 60.54 µs · 12976B · 4a | 11.32 µs · 12976B · 4a | 5.35× | — | 10.79 µs · 4904B · 3a | — | 276.9 µs · 114328B · 198a | 387.2 µs · 66728B · 4078a | — | — | 1.163 ms · 501519B · 15813a |
| map-string | 6.56 ms · 174184B · 9244a | 6.569 ms · 174184B · 9244a | 2.087 ms · 548512B · 11897a | 3.14× | — | 1.113 ms · 52632B · 2112a | 8.419 ms · 1463604B · 126292a | 9.45 ms · 967154B · 9917a | 15.97 ms · 590607B · 59508a | 8.781 ms · 1037324B · 80210a | — | 9.318 ms · 1281265B · 94104a |
| mat-mul | 313.2 µs · 6216B · 6a | 312.8 µs · 6216B · 6a | 8.568 µs · 6216B · 6a | 36.6× | — | 5.478 µs · 6144B · 3a | 1.368 ms · 431714B · 34871a | 668.2 µs · 143168B · 478a | 1.198 ms · 61304B · 537a | 1.446 ms · 90713B · 9350a | — | 924 µs · 36614B · 6036a |
| n-body | 496.6 µs · 504B · 14a | 412.4 µs · 504B · 14a | 18.88 µs · 504B · 14a | 26.3× | — | 7.346 µs · 0B · 0a | 1.488 ms · 386897B · 35892a | 1.216 ms · 258913B · 2002a | 3.383 ms · 658435B · 81545a | 2.496 ms · 382715B · 34975a | — | 1.759 ms · 445467B · 20669a |
| n-queens | 278.9 µs · 120B · 6a | 318.3 µs · 120B · 6a | 31.56 µs · 120B · 6a | 8.84× | — | 5.997 µs · 0B · 0a | 965.7 µs · 234865B · 17784a | 571.1 µs · 14423B · 63a | 1.097 ms · 7424B · 35a | 1.424 ms · 410345B · 5147a | — | 2.037 ms · 766000B · 33371a |
| naive-checksum | 189.7 µs · 0B · 0a | 108.4 µs · 0B · 0a | 8.739 µs · 0B · 0a | 21.7× | — | 2.759 µs · 0B · 0a | 613.5 µs · 235753B · 18206a | 480 µs · 174768B · 682a | 896.8 µs · 155640B · 19402a | 806.9 µs · 163816B · 20409a | — | 311.9 µs · 8977B · 2071a |
| permutation-flips | 103.8 µs · 7680B · 128a | 104.8 µs · 7680B · 128a | 17.1 µs · 7680B · 128a | 6.07× | — | 1.869 ns · 0B · 0a | 555 µs · 292857B · 9856a | 231.9 µs · 78808B · 451a | 522.6 µs · 122504B · 765a | 497.5 µs · 111976B · 2368a | — | 1.043 µs · 528B · 13a |
| recursive-fib-20 | 609.1 µs · 0B · 0a | 582.3 µs · 0B · 0a | 47.12 µs · 0B · 0a | 12.9× | 42.75 µs · 8B · 1a | 21.73 µs · 0B · 0a | 1.958 ms · 319346B · 28655a | 2.172 ms · 704B · 2a | 2.963 ms · 4680B · 39a | 11.4 ms · 9807910B · 109494a | — | 11.83 ms · 8302698B · 192848a |
| recursive-fib-35 | 805.8 ms · 0B · 0a | 793.7 ms · 0B · 0a | 63.91 ms · 0B · 0a | 12.6× | 58.2 ms · 8B · 1a | 29.15 ms · 0B · 0a | 2.57 s · 312797120B · 39088167a | 2.961 s · 971008B · 3793a | 4.028 s · 375360B · 46373a | 15.61 s · 13378017104B · 149349964a | — | — |
| sieve | 15.18 µs · 1048B · 2a | 15.13 µs · 1048B · 2a | 922.8 ns · 1048B · 2a | 16.5× | 1.039 µs · 8B · 1a | 352.1 ns · 0B · 0a | 136.7 µs · 122504B · 1611a | 50.52 µs · 18416B · 44a | 84 µs · 1872B · 25a | 76.6 µs · 5704B · 30a | — | 80.7 µs · 4368B · 795a |
| sort-stress | 386.3 µs · 5136B · 512a | 368.1 µs · 5136B · 512a | 12.77 µs · 5136B · 512a | 30.3× | — | 5.783 µs · 1024B · 2a | 1.312 ms · 270945B · 19965a | 856.8 µs · 36567B · 365a | 1.79 ms · 49104B · 3621a | 1.772 ms · 23448B · 2034a | — | 927.1 µs · 17473B · 1708a |
| spectral-norm | 429.8 µs · 648B · 6a | 348.9 µs · 648B · 6a | 8.286 µs · 648B · 6a | 51.9× | — | 7.035 µs · 576B · 3a | 2.105 ms · 571371B · 54822a | 1.075 ms · 234784B · 925a | 2.498 ms · 275337B · 33729a | 4.645 ms · 2457135B · 52718a | — | 4.246 ms · 2448019B · 74233a |
| string-build | 615.2 µs · 85408B · 4107a | 600.9 µs · 85408B · 4107a | 552.7 µs · 85408B · 4107a | 1.11× | — | 363.9 µs · 855889B · 5001a | 2.387 ms · 2211273B · 36101a | 2.298 ms · 1078110B · 13859a | 3.162 ms · 1147384B · 26883a | 2.451 ms · 1326244B · 24469a | — | 3.12 ms · 2372779B · 41432a |
| string-compare | 996.5 µs · 21136B · 1284a | 994.4 µs · 21136B · 1284a | 218.1 µs · 21136B · 1284a | 4.57× | — | 63.61 µs · 9632B · 1585a | 1.722 ms · 296281B · 20528a | 1.137 ms · 59712B · 3431a | 2.319 ms · 50744B · 3848a | 1.852 ms · 209521B · 5520a | — | 2.39 ms · 503619B · 31846a |
| struct-tree-walk | 261.4 µs · 768B · 8a | 257.4 µs · 768B · 8a | 111.4 µs · 768B · 8a | 2.35× | — | 1.895 ns · 0B · 0a | 636 µs · 458379B · 5114a | 1.349 ms · 818511B · 11253a | 1.074 ms · 558960B · 6149a | 3.425 ms · 2570664B · 34797a | — | 1.246 µs · 600B · 17a |
| tail-ping-pong | 21.63 µs · 0B · 0a | 21.63 µs · 0B · 0a | 467 ns · 0B · 0a | 46.3× | — | 891.5 ns · 0B · 0a | 108.7 µs · 106112B · 2001a | 35.4 µs · 21856B · 85a | 111.4 µs · 13984B · 1726a | 119 µs · 14280B · 1731a | — | 566.7 µs · 348836B · 9016a |
| tail-sum | 21.59 µs · 0B · 0a | 21.6 µs · 0B · 0a | 663.3 ns · 0B · 0a | 32.6× | — | 302.4 ns · 0B · 0a | 107.4 µs · 106112B · 2001a | 36 µs · 21856B · 85a | 112.5 µs · 13984B · 1726a | 120.2 µs · 14280B · 1731a | — | 84.64 µs · 4608B · 1017a |
| typed-array-sum | 5.636 µs · 0B · 0a | 5.691 µs · 0B · 0a | 262.4 ns · 0B · 0a | 21.5× | 268.8 ns · 8B · 1a | 1.864 ns · 0B · 0a | 45.36 µs · 94208B · 513a | 8.359 µs · 4000B · 15a | 27.43 µs · 2080B · 238a | 17.59 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.1 µs · 18424B · 2046a | 108.1 µs · 18424B · 2046a | 1.334 µs · 18424B · 2046a | 80.3× | — | 360.3 ns · 0B · 0a | 103.4 µs · 107608B · 2188a | — | 1.003 ms · 447251B · 12735a | 440.2 µs · 199938B · 7772a | — | 102.8 µs · 13545B · 1317a |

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
