# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.496 µs · 0B · 0a | 8.491 µs · 0B · 0a | 5.329 µs · 0B · 0a | 1.59× | — | 2.266 µs · 1024B · 128a | 35.75 µs · 96289B · 388a | 16.73 µs · 14376B · 256a | 69.36 µs · 78016B · 770a | 14.86 µs · 5712B · 266a | — | 31.05 µs · 2308B · 276a |
| any-add-fused | 5.928 ms · 0B · 0a | 5.919 ms · 0B · 0a | 144.7 µs · 0B · 0a | 41× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.5 ms · 1600959B · 200021a |
| any-add-split | 8.311 ms · 0B · 0a | 5.935 ms · 0B · 0a | 144.7 µs · 0B · 0a | 57.4× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.5 ms · 1600933B · 200021a |
| async-gather | 202.8 µs · 97400B · 429a | 202.1 µs · 97400B · 429a | 209.2 µs · 164104B · 1050a | 0.969× | — | 154.4 µs · 3371B · 66a | — | 1.731 ms · 7219453B · 3249a | 1.37 ms · 777239B · 9707a | 423 µs · 186106B · 4529a | — | 326.1 µs · 60319B · 2660a |
| binary-trees | 1.803 ms · 768B · 8a | 1.763 ms · 768B · 8a | 608.4 µs · 768B · 8a | 2.96× | — | 293.6 µs · 201936B · 8414a | 3.846 ms · 1468184B · 62877a | 10.3 ms · 6995673B · 92703a | 9.11 ms · 5198698B · 69052a | 27.06 ms · 19457588B · 280714a | — | 28.98 ms · 15128176B · 446106a |
| branch-tree | 1.089 µs · 0B · 0a | 21.15 ns · 0B · 0a | 98.34 ns · 0B · 0a | 11.1× | 627.7 ns · 16B · 1a | 160.6 ns · 0B · 0a | 44.41 µs · 95384B · 660a | 15.27 µs · 2463B · 9a | 26.33 µs · 1992B · 196a | 23.97 µs · 2168B · 203a | — | 20.54 µs · 1640B · 219a |
| channel-pingpong | 457.3 µs · 60600B · 2081a | 466.4 µs · 60600B · 2081a | 560.6 µs · 60600B · 2081a | 0.816× | — | 188.3 µs · 264B · 3a | — | — | — | — | — | 394.4 µs · 34964B · 3117a |
| checked-sum | 5.338 ms · 0B · 0a | 4.93 ms · 0B · 0a | 238.7 µs · 0B · 0a | 22.4× | — | 87.93 µs · 0B · 0a | 16.01 ms · 4090061B · 499991a | — | 31.91 ms · 4780620B · 597520a | 18.44 ms · 3982816B · 497781a | — | 16.2 ms · 1600970B · 200022a |
| closure-counter | 5.292 µs · 64B · 2a | 5.267 µs · 64B · 2a | 931.4 ns · 64B · 2a | 5.68× | — | 40.11 ns · 0B · 0a | 39.26 µs · 92272B · 261a | 13 µs · 151B · 3a | 18.93 µs · 1264B · 13a | 80.49 µs · 58312B · 659a | — | 91.5 µs · 35628B · 922a |
| coroutine-gen | 57.98 µs · 240B · 3a | 57.93 µs · 240B · 3a | 9.61 µs · 240B · 3a | 6.03× | — | 42.63 µs · 208B · 7a | — | 326.9 µs · 149935B · 649a | 610.3 µs · 330649B · 6719a | 205 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.9 µs · 672B · 6a | 156.4 µs · 688B · 6a | 50.42 µs · 672B · 6a | 3.05× | — | 87.54 µs · 400B · 13a | — | 747.8 µs · 299927B · 1300a | 3.012 ms · 1822979B · 27767a | 1.181 ms · 772900B · 14463a | — | — |
| fannkuch | 671.1 µs · 34608B · 1442a | 640.7 µs · 34608B · 1442a | 184.6 µs · 34608B · 1442a | 3.64× | — | 35.67 µs · 17280B · 720a | 2.04 ms · 456579B · 25621a | 1.526 ms · 443136B · 1460a | 19.58 ms · 14005344B · 164946a | 3.399 ms · 1367678B · 16944a | — | 4.876 ms · 2501448B · 88439a |
| fnv1a64 | 116.8 µs · 16400B · 2049a | 116.5 µs · 16400B · 2049a | 1.134 µs · 16400B · 2049a | 103× | — | 902.5 ns · 0B · 0a | 162.3 µs · 120808B · 3838a | — | 1.517 ms · 608273B · 18475a | 403.1 µs · 162921B · 7429a | — | 154.7 µs · 17282B · 2074a |
| host-call | 81.57 µs · 0B · 0a | 81.59 µs · 0B · 0a | 81.73 µs · 0B · 0a | 0.998× | — | 3.312 µs · 0B · 0a | 185.8 µs · 139264B · 3073a | 129.4 µs · 22536B · 1079a | 787.5 µs · 158048B · 14585a | 106.2 µs · 14920B · 1799a | — | 554.6 µs · 340635B · 9231a |
| i64-wide-fib | 26.79 ms · 2913440B · 364178a | 20.3 ms · 1942304B · 242785a | 680.6 µs · 16B · 1a | 39.4× | — | 238.9 µs · 0B · 0a | 21.33 µs · 90520B · 52a | — | 158.7 ms · 64193296B · 1942305a | 347.8 ms · 253472816B · 4248839a | — | 124.8 ms · 98686602B · 2138708a |
| indirect-recursive-fib | 1.012 ms · 0B · 0a | 1.013 ms · 0B · 0a | 60.44 µs · 0B · 0a | 16.8× | 100.4 µs · 8B · 1a | 35.3 µs · 0B · 0a | 2.06 ms · 319345B · 28655a | 1.956 ms · 703B · 2a | 2.475 ms · 4680B · 39a | 11.25 ms · 10158183B · 109494a | — | 23.92 ms · 13061321B · 394061a |
| iterative-fib | 930.1 ns · 0B · 0a | 926.2 ns · 0B · 0a | 90.58 ns · 0B · 0a | 10.3× | 86.09 ns · 8B · 1a | 11.9 ns · 0B · 0a | 23.4 µs · 90592B · 61a | 1.198 µs · 160B · 0a | 4.231 µs · 368B · 20a | 6.174 µs · 2448B · 88a | — | 6.157 µs · 944B · 81a |
| mandelbrot | 236.6 µs · 0B · 0a | 196.4 µs · 0B · 0a | 11.22 µs · 0B · 0a | 21.1× | — | 6.346 µs · 0B · 0a | 955.8 µs · 292345B · 25008a | 487 µs · 169408B · 661a | 8.308 ms · 5558656B · 104191a | 1.493 ms · 324978B · 23643a | — | 1.52 ms · 365398B · 22513a |
| map-churn | 2.562 ms · 786608B · 49a | 2.504 ms · 786608B · 49a | 656.9 µs · 786608B · 49a | 3.9× | — | 688.1 µs · 19024B · 5a | — | 11.31 ms · 7213812B · 6563a | 15.6 ms · 2369301B · 176707a | — | — | 51.99 ms · 24395125B · 725811a |
| map-items | 2.502 ms · 163232B · 4228a | 2.495 ms · 163232B · 4228a | 836 µs · 169984B · 4580a | 2.99× | — | 349.1 µs · 57584B · 929a | 6.416 ms · 4080453B · 69972a | — | 100.3 ms · 82246898B · 954372a | 7.365 ms · 3412859B · 134877a | — | 7.265 ms · 1747196B · 139270a |
| map-iter | 1.919 ms · 58320B · 101a | 1.916 ms · 58320B · 101a | 277.4 µs · 58320B · 101a | 6.92× | — | 536.3 µs · 19024B · 5a | — | 12.43 ms · 6177879B · 26325a | 22.63 ms · 13957117B · 201529a | — | — | 5.929 ms · 972928B · 93724a |
| map-ops | 63.31 µs · 12976B · 4a | 63.08 µs · 12976B · 4a | 11.84 µs · 12976B · 4a | 5.35× | — | 11.09 µs · 4904B · 3a | — | 278.6 µs · 114327B · 198a | 385.2 µs · 66728B · 4078a | — | — | 1.169 ms · 501519B · 15813a |
| map-string | 6.66 ms · 174184B · 9244a | 6.672 ms · 174184B · 9244a | 2.005 ms · 681216B · 14919a | 3.32× | — | 1.119 ms · 52632B · 2112a | 8.27 ms · 1463606B · 126292a | 9.516 ms · 967152B · 9917a | 16.47 ms · 590611B · 59508a | 8.806 ms · 1037364B · 80210a | — | 9.32 ms · 1281233B · 94104a |
| mat-mul | 326.3 µs · 6216B · 6a | 325.9 µs · 6216B · 6a | 8.64 µs · 6216B · 6a | 37.8× | — | 5.468 µs · 6144B · 3a | 1.369 ms · 431714B · 34871a | 669.5 µs · 143168B · 478a | 1.207 ms · 61304B · 537a | 1.463 ms · 90712B · 9350a | — | 924.1 µs · 36613B · 6036a |
| n-body | 513.2 µs · 504B · 14a | 428.3 µs · 504B · 14a | 18.32 µs · 504B · 14a | 28× | — | 7.359 µs · 0B · 0a | 1.521 ms · 386898B · 35892a | 1.207 ms · 258913B · 2002a | 3.401 ms · 658436B · 81545a | 2.459 ms · 382716B · 34975a | — | 1.751 ms · 445464B · 20669a |
| n-queens | 289.3 µs · 120B · 6a | 333.2 µs · 120B · 6a | 31.21 µs · 120B · 6a | 9.27× | — | 6.007 µs · 0B · 0a | 953.1 µs · 234865B · 17784a | 571.6 µs · 14423B · 63a | 1.095 ms · 7424B · 35a | 1.452 ms · 410347B · 5147a | — | 2.008 ms · 766011B · 33371a |
| naive-checksum | 197.8 µs · 0B · 0a | 112.2 µs · 0B · 0a | 8.692 µs · 0B · 0a | 22.8× | — | 2.759 µs · 0B · 0a | 619.8 µs · 235753B · 18206a | 482.7 µs · 174768B · 682a | 892.8 µs · 155640B · 19402a | 805.6 µs · 163817B · 20409a | — | 313 µs · 8977B · 2071a |
| parallel-fanout | 2.426 ms · 30280B · 461a | 2.442 ms · 30280B · 461a | 368.5 µs · 30280B · 461a | 6.58× | — | 257.2 µs · 432B · 10a | 41.76 ms · 10262770B · 1271576a | 29.74 ms · 12562176B · 49071a | 55.05 ms · 10460901B · 1307575a | 47.27 ms · 10461938B · 1307592a | — | 9.516 ms · 1056094B · 262412a |
| permutation-flips | 106.6 µs · 7680B · 128a | 106.5 µs · 7680B · 128a | 15.5 µs · 7680B · 128a | 6.87× | — | 1.88 ns · 0B · 0a | 562.1 µs · 292857B · 9856a | 235.6 µs · 78808B · 451a | 533.6 µs · 122504B · 765a | 490 µs · 111976B · 2368a | — | 976.2 ns · 528B · 13a |
| recursive-fib-20 | 613.2 µs · 0B · 0a | 619.4 µs · 0B · 0a | 47.12 µs · 0B · 0a | 13× | 42.73 µs · 8B · 1a | 21.41 µs · 0B · 0a | 1.939 ms · 319345B · 28655a | 2.163 ms · 704B · 2a | 2.965 ms · 4680B · 39a | 11.37 ms · 9807910B · 109494a | — | 10.92 ms · 8302694B · 192848a |
| recursive-fib-35 | 834 ms · 0B · 0a | 838.8 ms · 0B · 0a | 63.89 ms · 0B · 0a | 13.1× | 58.17 ms · 8B · 1a | 29.11 ms · 0B · 0a | 2.562 s · 312797232B · 39088167a | 2.946 s · 971008B · 3793a | 4.024 s · 375360B · 46373a | 15.49 s · 13378017440B · 149349945a | — | — |
| sieve | 15.64 µs · 1048B · 2a | 15.68 µs · 1048B · 2a | 918.5 ns · 1048B · 2a | 17× | 1.028 µs · 8B · 1a | 352.2 ns · 0B · 0a | 139.5 µs · 122504B · 1611a | 50.83 µs · 18416B · 44a | 84.17 µs · 1872B · 25a | 77.61 µs · 5704B · 30a | — | 81.24 µs · 4368B · 795a |
| sort-stress | 394.5 µs · 5136B · 512a | 377.4 µs · 5136B · 512a | 12.56 µs · 5136B · 512a | 31.4× | — | 5.852 µs · 1024B · 2a | 1.249 ms · 270945B · 19965a | 843.7 µs · 36567B · 365a | 1.794 ms · 49104B · 3621a | 1.782 ms · 23448B · 2034a | — | 927.4 µs · 17473B · 1708a |
| spectral-norm | 444.9 µs · 648B · 6a | 355 µs · 648B · 6a | 8.159 µs · 648B · 6a | 54.5× | — | 7.036 µs · 576B · 3a | 1.999 ms · 571370B · 54822a | 1.075 ms · 234784B · 925a | 2.438 ms · 275337B · 33729a | 4.623 ms · 2457135B · 52718a | — | 3.988 ms · 2447988B · 74233a |
| string-build | 618.1 µs · 85408B · 4107a | 608 µs · 85408B · 4107a | 506.4 µs · 85408B · 4107a | 1.22× | — | 357.8 µs · 855889B · 5001a | 2.416 ms · 2211272B · 36101a | 2.33 ms · 1078109B · 13859a | 3.212 ms · 1147383B · 26883a | 2.513 ms · 1326244B · 24469a | — | 3.094 ms · 2372775B · 41432a |
| string-compare | 1.028 ms · 21136B · 1284a | 1.047 ms · 21136B · 1284a | 205.6 µs · 21136B · 1284a | 5× | — | 63.11 µs · 9632B · 1585a | 1.65 ms · 296281B · 20528a | 1.123 ms · 59711B · 3431a | 2.347 ms · 50744B · 3848a | 1.826 ms · 209521B · 5520a | — | 2.363 ms · 503610B · 31846a |
| struct-tree-walk | 269.4 µs · 768B · 8a | 270.4 µs · 768B · 8a | 110.8 µs · 768B · 8a | 2.43× | — | 1.898 ns · 0B · 0a | 643.5 µs · 458378B · 5114a | 1.362 ms · 818511B · 11253a | 1.075 ms · 558961B · 6149a | 3.374 ms · 2570662B · 34797a | — | 1.14 µs · 600B · 17a |
| tail-ping-pong | 22 µs · 0B · 0a | 22.07 µs · 0B · 0a | 476.1 ns · 0B · 0a | 46.2× | — | 890.9 ns · 0B · 0a | 107.4 µs · 106112B · 2001a | 35.93 µs · 21856B · 85a | 111.1 µs · 13984B · 1726a | 116.4 µs · 14280B · 1731a | — | 527 µs · 348830B · 9016a |
| tail-sum | 22.06 µs · 0B · 0a | 22.05 µs · 0B · 0a | 681.9 ns · 0B · 0a | 32.3× | — | 300.9 ns · 0B · 0a | 107.5 µs · 106112B · 2001a | 35.62 µs · 21856B · 85a | 110.4 µs · 13984B · 1726a | 116.6 µs · 14280B · 1731a | — | 84.67 µs · 4608B · 1017a |
| typed-array-sum | 6.001 µs · 0B · 0a | 5.946 µs · 0B · 0a | 278.8 ns · 0B · 0a | 21.5× | 266.5 ns · 8B · 1a | 1.876 ns · 0B · 0a | 42.99 µs · 94208B · 513a | 8.287 µs · 4000B · 15a | 26.99 µs · 2080B · 238a | 17.18 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.1 µs · 18424B · 2046a | 104.7 µs · 18424B · 2046a | 1.286 µs · 18424B · 2046a | 81× | — | 361.4 ns · 0B · 0a | 104.7 µs · 107608B · 2188a | — | 980.6 µs · 447265B · 12736a | 425.2 µs · 199938B · 7772a | — | 101.5 µs · 13545B · 1317a |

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
