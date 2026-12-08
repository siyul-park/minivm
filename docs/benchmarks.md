# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.565 µs · 0B · 0a | 8.582 µs · 0B · 0a | 5.322 µs · 0B · 0a | 1.61× | — | 2.093 µs · 1024B · 128a | 39.76 µs · 96288B · 388a | 17.2 µs · 14376B · 256a | 72.98 µs · 78016B · 770a | 13.85 µs · 5712B · 266a | — | 31.02 µs · 2308B · 276a |
| any-add-fused | 5.958 ms · 0B · 0a | 5.946 ms · 0B · 0a | 144.7 µs · 0B · 0a | 41.2× | — | 42.87 µs · 0B · 0a | — | — | — | — | — | 14.65 ms · 1600969B · 200021a |
| any-add-split | 8.387 ms · 0B · 0a | 5.98 ms · 0B · 0a | 145.3 µs · 0B · 0a | 57.7× | — | 43.1 µs · 0B · 0a | — | — | — | — | — | 14.72 ms · 1600971B · 200021a |
| async-gather | 233.3 µs · 107608B · 1132a | 230.2 µs · 107608B · 1132a | 234 µs · 107688B · 1133a | 0.997× | — | 196.4 µs · 3381B · 66a | — | 2.096 ms · 7219453B · 3249a | 1.433 ms · 777238B · 9707a | 439.4 µs · 186113B · 4529a | — | — |
| binary-trees | 1.758 ms · 768B · 8a | 1.755 ms · 768B · 8a | 615.8 µs · 768B · 8a | 2.86× | — | 304.7 µs · 201936B · 8414a | 3.801 ms · 1468184B · 62877a | 10.69 ms · 6995676B · 92703a | 9.178 ms · 5198704B · 69052a | 27.77 ms · 19457598B · 280714a | — | 28.31 ms · 15128164B · 446106a |
| branch-tree | 999.6 ns · 0B · 0a | 18.63 ns · 0B · 0a | 107.4 ns · 0B · 0a | 9.31× | 629.8 ns · 16B · 1a | 160.5 ns · 0B · 0a | 49.41 µs · 95384B · 660a | 15.47 µs · 2464B · 9a | 26.69 µs · 1992B · 196a | 24.09 µs · 2168B · 203a | — | 20.77 µs · 1640B · 219a |
| channel-pingpong | 538.4 µs · 133832B · 5156a | 543.5 µs · 133832B · 5156a | 568.4 µs · 133832B · 5156a | 0.947× | — | 188.9 µs · 261B · 3a | — | — | — | — | — | 401.1 µs · 34961B · 3117a |
| checked-sum | 5.343 ms · 0B · 0a | 4.947 ms · 0B · 0a | 239.1 µs · 0B · 0a | 22.3× | — | 88 µs · 0B · 0a | 15.26 ms · 4090055B · 499991a | — | 31.29 ms · 4780622B · 597520a | 17.47 ms · 3982816B · 497781a | — | 16.24 ms · 1600990B · 200022a |
| closure-counter | 5.265 µs · 64B · 2a | 5.221 µs · 64B · 2a | 931.9 ns · 64B · 2a | 5.65× | — | 40.11 ns · 0B · 0a | 42.52 µs · 92272B · 261a | 12.74 µs · 151B · 3a | 19.32 µs · 1264B · 13a | 85.66 µs · 58312B · 659a | — | 88.82 µs · 35628B · 922a |
| coroutine-gen | 56.33 µs · 240B · 3a | 56.28 µs · 240B · 3a | 9.75 µs · 240B · 3a | 5.78× | — | 42.66 µs · 208B · 7a | — | 340.2 µs · 149936B · 649a | 644.7 µs · 330649B · 6719a | 202.9 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.9 µs · 672B · 6a | 152.4 µs · 688B · 6a | 48.25 µs · 672B · 6a | 3.11× | — | 87.44 µs · 400B · 13a | — | 758.2 µs · 299928B · 1300a | 3.025 ms · 1822978B · 27767a | 1.215 ms · 772900B · 14463a | — | — |
| fannkuch | 675.3 µs · 34608B · 1442a | 642.2 µs · 34608B · 1442a | 181.9 µs · 34608B · 1442a | 3.71× | — | 37.61 µs · 17280B · 720a | 2.012 ms · 456578B · 25621a | 1.585 ms · 443136B · 1460a | 20.2 ms · 14005352B · 164946a | 3.398 ms · 1367677B · 16944a | — | 4.723 ms · 2501434B · 88439a |
| fnv1a64 | 115.8 µs · 16400B · 2049a | 115.9 µs · 16400B · 2049a | 1.145 µs · 16400B · 2049a | 101× | — | 902.6 ns · 0B · 0a | 173.5 µs · 120808B · 3838a | — | 1.428 ms · 608272B · 18475a | 388.2 µs · 162921B · 7429a | — | 156.6 µs · 17282B · 2074a |
| host-call | 76.18 µs · 0B · 0a | 75.96 µs · 0B · 0a | 76.02 µs · 0B · 0a | 1× | — | 3.313 µs · 0B · 0a | 186.8 µs · 139264B · 3073a | 131.1 µs · 22536B · 1079a | 782.3 µs · 158049B · 14585a | 109.9 µs · 14920B · 1799a | — | 557.7 µs · 340633B · 9231a |
| i64-wide-fib | 26.58 ms · 2913456B · 364178a | 20.22 ms · 1942304B · 242785a | 679.5 µs · 16B · 1a | 39.1× | — | 239.5 µs · 0B · 0a | 25.23 µs · 90520B · 52a | — | 148.7 ms · 64193392B · 1942306a | 349.3 ms · 253473168B · 4248841a | — | 120.7 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 1.012 ms · 0B · 0a | 1.103 ms · 0B · 0a | 60.46 µs · 0B · 0a | 16.7× | 98.83 µs · 8B · 1a | 34.78 µs · 0B · 0a | 2.062 ms · 319346B · 28655a | 1.946 ms · 704B · 2a | 2.552 ms · 4680B · 39a | 11.55 ms · 10158184B · 109494a | — | 24.38 ms · 13061286B · 394061a |
| iterative-fib | 935.6 ns · 0B · 0a | 925 ns · 0B · 0a | 96.95 ns · 0B · 0a | 9.65× | 85.77 ns · 8B · 1a | 11.91 ns · 0B · 0a | 25.25 µs · 90592B · 61a | 1.161 µs · 160B · 0a | 4.286 µs · 368B · 20a | 6.168 µs · 2448B · 88a | — | 6.18 µs · 944B · 81a |
| mandelbrot | 237.9 µs · 0B · 0a | 196.7 µs · 0B · 0a | 11.28 µs · 0B · 0a | 21.1× | — | 6.351 µs · 0B · 0a | 933.7 µs · 292345B · 25008a | 497.4 µs · 169408B · 661a | 8.491 ms · 5558660B · 104191a | 1.486 ms · 324979B · 23643a | — | 1.526 ms · 365397B · 22513a |
| map-churn | 2.582 ms · 786608B · 49a | 2.561 ms · 786608B · 49a | 713.7 µs · 786608B · 49a | 3.62× | — | 691.8 µs · 19024B · 5a | — | 11.97 ms · 7213780B · 6563a | 15.44 ms · 2369297B · 176707a | — | — | 51.76 ms · 24395141B · 725811a |
| map-items | 2.476 ms · 163232B · 4228a | 2.474 ms · 163232B · 4228a | 849.7 µs · 169992B · 4580a | 2.91× | — | 359 µs · 57584B · 929a | 6.676 ms · 4080457B · 69972a | — | 104.7 ms · 82247042B · 954373a | 7.418 ms · 3412846B · 134877a | — | 7.327 ms · 1747210B · 139270a |
| map-iter | 1.835 ms · 58320B · 101a | 1.835 ms · 58320B · 101a | 285.2 µs · 58320B · 101a | 6.43× | — | 538.9 µs · 19024B · 5a | — | 12.9 ms · 6177865B · 26325a | 22.98 ms · 13957115B · 201529a | — | — | 5.991 ms · 972945B · 93724a |
| map-ops | 65.62 µs · 12976B · 4a | 65.17 µs · 12976B · 4a | 12.59 µs · 12976B · 4a | 5.21× | — | 11.46 µs · 4904B · 3a | — | 287 µs · 114328B · 198a | 380.3 µs · 66728B · 4078a | — | — | 1.131 ms · 501518B · 15813a |
| map-string | 6.706 ms · 174184B · 9244a | 6.704 ms · 174184B · 9244a | 2.014 ms · 273648B · 9909a | 3.33× | — | 1.12 ms · 52632B · 2112a | 8.222 ms · 1463603B · 126292a | 9.587 ms · 967179B · 9917a | 16.19 ms · 590600B · 59508a | 8.81 ms · 1037297B · 80209a | — | 9.41 ms · 1281229B · 94104a |
| mat-mul | 325.6 µs · 6216B · 6a | 326 µs · 6216B · 6a | 9.38 µs · 6216B · 6a | 34.7× | — | 6.251 µs · 6144B · 3a | 1.325 ms · 431714B · 34871a | 694.7 µs · 143169B · 478a | 1.229 ms · 61305B · 537a | 1.456 ms · 90712B · 9350a | — | 922.1 µs · 36613B · 6036a |
| n-body | 515.3 µs · 504B · 14a | 431.1 µs · 504B · 14a | 18.7 µs · 504B · 14a | 27.6× | — | 7.344 µs · 0B · 0a | 1.472 ms · 386899B · 35892a | 1.232 ms · 258913B · 2002a | 3.297 ms · 658440B · 81545a | 2.417 ms · 382715B · 34975a | — | 1.774 ms · 445469B · 20669a |
| n-queens | 287.4 µs · 120B · 6a | 333.1 µs · 120B · 6a | 31.21 µs · 120B · 6a | 9.21× | — | 6.005 µs · 0B · 0a | 933.6 µs · 234865B · 17784a | 574.3 µs · 14423B · 63a | 1.101 ms · 7424B · 35a | 1.424 ms · 410346B · 5147a | — | 2.046 ms · 766005B · 33371a |
| naive-checksum | 196.4 µs · 0B · 0a | 112.1 µs · 0B · 0a | 8.73 µs · 0B · 0a | 22.5× | — | 2.763 µs · 0B · 0a | 595.9 µs · 235753B · 18206a | 492.3 µs · 174767B · 682a | 858.8 µs · 155641B · 19402a | 770.5 µs · 163817B · 20409a | — | 310.8 µs · 8977B · 2071a |
| parallel-fanout | 2.49 ms · 29624B · 476a | 2.531 ms · 29608B · 476a | 372.6 µs · 29664B · 478a | 6.68× | — | 259.1 µs · 432B · 10a | 39.25 ms · 10262770B · 1271576a | 30.06 ms · 12562176B · 49071a | 53.76 ms · 10460909B · 1307575a | 45.46 ms · 10461931B · 1307592a | — | 12.17 ms · 1062329B · 262414a |
| permutation-flips | 107.4 µs · 7680B · 128a | 107.1 µs · 7680B · 128a | 15.33 µs · 7680B · 128a | 7.01× | — | 1.865 ns · 0B · 0a | 561.9 µs · 292857B · 9856a | 235.2 µs · 78808B · 451a | 529.4 µs · 122504B · 765a | 493.3 µs · 111976B · 2368a | — | 987.4 ns · 528B · 13a |
| recursive-fib-20 | 618.7 µs · 0B · 0a | 621.6 µs · 0B · 0a | 47.24 µs · 0B · 0a | 13.1× | 42.75 µs · 8B · 1a | 21.49 µs · 0B · 0a | 1.931 ms · 319345B · 28655a | 2.162 ms · 704B · 2a | 2.95 ms · 4680B · 39a | 11.88 ms · 9807910B · 109494a | — | 10.68 ms · 8302651B · 192847a |
| recursive-fib-35 | 840.1 ms · 0B · 0a | 847.5 ms · 0B · 0a | 63.91 ms · 0B · 0a | 13.1× | 58.2 ms · 8B · 1a | 29.23 ms · 0B · 0a | 2.58 s · 312797456B · 39088167a | 2.947 s · 971008B · 3793a | 4.015 s · 375360B · 46373a | 15.71 s · 13378018096B · 149349957a | — | — |
| sieve | 15.54 µs · 1048B · 2a | 15.61 µs · 1048B · 2a | 936.8 ns · 1048B · 2a | 16.6× | 1.038 µs · 8B · 1a | 351 ns · 0B · 0a | 141.8 µs · 122504B · 1611a | 51.94 µs · 18416B · 44a | 84.76 µs · 1872B · 25a | 77.92 µs · 5704B · 30a | — | 81.08 µs · 4368B · 795a |
| sort-stress | 398.3 µs · 5136B · 512a | 382.7 µs · 5136B · 512a | 12.71 µs · 5136B · 512a | 31.3× | — | 5.894 µs · 1024B · 2a | 1.25 ms · 270945B · 19965a | 858.7 µs · 36567B · 365a | 1.791 ms · 49104B · 3621a | 1.788 ms · 23448B · 2034a | — | 927 µs · 17473B · 1708a |
| spectral-norm | 444.4 µs · 648B · 6a | 356.1 µs · 648B · 6a | 8.255 µs · 648B · 6a | 53.8× | — | 7.062 µs · 576B · 3a | 1.976 ms · 571371B · 54822a | 1.08 ms · 234784B · 925a | 2.443 ms · 275337B · 33729a | 4.56 ms · 2457135B · 52718a | — | 4.105 ms · 2448001B · 74233a |
| string-build | 617.7 µs · 85408B · 4107a | 605.1 µs · 85408B · 4107a | 524.7 µs · 85408B · 4107a | 1.18× | — | 410.6 µs · 855888B · 5001a | 2.538 ms · 2211273B · 36101a | 2.317 ms · 1078111B · 13859a | 3.246 ms · 1147384B · 26883a | 2.573 ms · 1326244B · 24469a | — | 3.149 ms · 2372776B · 41432a |
| string-compare | 1.032 ms · 21136B · 1284a | 1.047 ms · 21136B · 1284a | 204.4 µs · 21136B · 1284a | 5.05× | — | 62.52 µs · 9632B · 1585a | 1.664 ms · 296281B · 20528a | 1.134 ms · 59712B · 3431a | 2.33 ms · 50744B · 3848a | 1.833 ms · 209521B · 5520a | — | 2.369 ms · 503611B · 31846a |
| struct-tree-walk | 263.3 µs · 768B · 8a | 264 µs · 768B · 8a | 110.9 µs · 768B · 8a | 2.37× | — | 1.865 ns · 0B · 0a | 663.9 µs · 458380B · 5114a | 1.333 ms · 818512B · 11253a | 1.049 ms · 558961B · 6149a | 3.322 ms · 2570665B · 34797a | — | 1.178 µs · 600B · 17a |
| tail-ping-pong | 22.3 µs · 0B · 0a | 22.24 µs · 0B · 0a | 462.1 ns · 0B · 0a | 48.3× | — | 891.5 ns · 0B · 0a | 109.9 µs · 106112B · 2001a | 36.23 µs · 21856B · 85a | 111.7 µs · 13984B · 1726a | 115.4 µs · 14280B · 1731a | — | 536.8 µs · 348834B · 9016a |
| tail-sum | 22.27 µs · 0B · 0a | 22.2 µs · 0B · 0a | 668.4 ns · 0B · 0a | 33.3× | — | 301.6 ns · 0B · 0a | 109.5 µs · 106112B · 2001a | 35.97 µs · 21856B · 85a | 111.7 µs · 13984B · 1726a | 115.7 µs · 14280B · 1731a | — | 84.02 µs · 4608B · 1017a |
| typed-array-sum | 5.91 µs · 0B · 0a | 5.919 µs · 0B · 0a | 277 ns · 0B · 0a | 21.3× | 267.2 ns · 8B · 1a | 1.893 ns · 0B · 0a | 45.91 µs · 94208B · 513a | 8.496 µs · 4000B · 15a | 27.34 µs · 2080B · 238a | 17.23 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.8 µs · 18424B · 2046a | 103.8 µs · 18424B · 2046a | 1.405 µs · 18424B · 2046a | 73.9× | — | 360.5 ns · 0B · 0a | 104.7 µs · 107608B · 2188a | — | 907.8 µs · 447264B · 12736a | 395.9 µs · 199938B · 7772a | — | 102 µs · 13545B · 1317a |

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
