# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.582 µs · 0B · 0a | 8.591 µs · 0B · 0a | 5.134 µs · 0B · 0a | 1.67× | — | 1.694 µs · 1024B · 128a | 34.19 µs · 96288B · 388a | 17.03 µs · 14376B · 256a | 71.8 µs · 78016B · 770a | 12.4 µs · 5712B · 266a | — | 30.86 µs · 2308B · 276a |
| any-add-fused | 6.063 ms · 0B · 0a | 6.058 ms · 0B · 0a | 144.5 µs · 0B · 0a | 42× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.31 ms · 1600945B · 200021a |
| any-add-split | 8.6 ms · 0B · 0a | 6.076 ms · 0B · 0a | 145.4 µs · 0B · 0a | 59.1× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.27 ms · 1600916B · 200021a |
| async-gather | 214.3 µs · 97400B · 429a | 213.3 µs · 97400B · 429a | 217.9 µs · 180416B · 1142a | 0.984× | — | 176.5 µs · 3378B · 66a | — | 2.003 ms · 7219451B · 3249a | 1.395 ms · 777237B · 9707a | 424 µs · 186106B · 4529a | — | 381.1 µs · 58784B · 2596a |
| binary-trees | 1.715 ms · 768B · 8a | 1.719 ms · 768B · 8a | 584.4 µs · 768B · 8a | 2.93× | — | 243.2 µs · 201936B · 8414a | 3.652 ms · 1468183B · 62877a | 10.3 ms · 6995676B · 92703a | 8.963 ms · 5198702B · 69052a | 26.12 ms · 19457617B · 280714a | — | 29.17 ms · 14926217B · 437692a |
| branch-tree | 1.021 µs · 0B · 0a | 18.17 ns · 0B · 0a | 104.4 ns · 0B · 0a | 9.78× | 625.5 ns · 16B · 1a | 165.2 ns · 0B · 0a | 45.81 µs · 95384B · 660a | 15.46 µs · 2464B · 9a | 26.42 µs · 1992B · 196a | 23.93 µs · 2168B · 203a | — | 20.4 µs · 1640B · 219a |
| channel-pingpong | 490.6 µs · 60600B · 2081a | 490.4 µs · 60600B · 2081a | 653 µs · 60600B · 2081a | 0.751× | — | 186.9 µs · 264B · 3a | — | — | — | — | — | 397.5 µs · 34961B · 3117a |
| checked-sum | 5.206 ms · 0B · 0a | 4.822 ms · 0B · 0a | 238.7 µs · 0B · 0a | 21.8× | — | 87.97 µs · 0B · 0a | 14.74 ms · 4090054B · 499991a | — | 30.57 ms · 4780622B · 597520a | 17.43 ms · 3982823B · 497781a | — | 15.84 ms · 1600962B · 200022a |
| closure-counter | 5.329 µs · 64B · 2a | 5.325 µs · 64B · 2a | 912.3 ns · 64B · 2a | 5.84× | — | 40.41 ns · 0B · 0a | 39.42 µs · 92272B · 261a | 12.98 µs · 152B · 3a | 19.34 µs · 1264B · 13a | 81.85 µs · 58312B · 659a | — | 93.51 µs · 35628B · 922a |
| coroutine-gen | 57.69 µs · 240B · 3a | 57.41 µs · 240B · 3a | 9.889 µs · 240B · 3a | 5.83× | — | 42.48 µs · 208B · 7a | — | 331.5 µs · 149936B · 649a | 618.6 µs · 330650B · 6719a | 203.6 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 152.7 µs · 672B · 6a | 155 µs · 688B · 6a | 49.86 µs · 672B · 6a | 3.06× | — | 87.29 µs · 400B · 13a | — | 750.3 µs · 299927B · 1300a | 3.043 ms · 1822977B · 27767a | 1.191 ms · 772900B · 14463a | — | — |
| fannkuch | 669.7 µs · 34608B · 1442a | 634.1 µs · 34608B · 1442a | 176.8 µs · 34608B · 1442a | 3.79× | — | 33.85 µs · 17280B · 720a | 1.965 ms · 456578B · 25621a | 1.589 ms · 443136B · 1460a | 19.53 ms · 14005350B · 164946a | 3.45 ms · 1367677B · 16944a | — | 4.91 ms · 2501416B · 88439a |
| fnv1a64 | 113.4 µs · 16400B · 2049a | 115.5 µs · 16400B · 2049a | 1.138 µs · 16400B · 2049a | 99.7× | — | 902.6 ns · 0B · 0a | 159.4 µs · 120808B · 3838a | — | 1.437 ms · 649043B · 20522a | 375.4 µs · 162921B · 7429a | — | 151.8 µs · 17282B · 2074a |
| host-call | 78.81 µs · 0B · 0a | 78.81 µs · 0B · 0a | 79 µs · 0B · 0a | 0.998× | — | 3.312 µs · 0B · 0a | 172.2 µs · 139264B · 3073a | 130.4 µs · 22536B · 1079a | 774.9 µs · 158048B · 14585a | 106.7 µs · 14920B · 1799a | — | 614.7 µs · 340635B · 9231a |
| i64-wide-fib | 26.59 ms · 2913456B · 364178a | 20.16 ms · 1942304B · 242785a | 682.3 µs · 16B · 1a | 39× | — | 238.7 µs · 0B · 0a | 23.66 µs · 90520B · 52a | — | 153.7 ms · 64192816B · 1942303a | 345.6 ms · 253473376B · 4248844a | — | 135 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 1.036 ms · 0B · 0a | 1.011 ms · 0B · 0a | 60.5 µs · 0B · 0a | 17.1× | 110.1 µs · 8B · 1a | 35.09 µs · 0B · 0a | 1.91 ms · 319345B · 28655a | 1.972 ms · 704B · 2a | 2.524 ms · 4680B · 39a | 11.63 ms · 10158184B · 109494a | — | 24.17 ms · 12535864B · 372170a |
| iterative-fib | 957 ns · 0B · 0a | 921.1 ns · 0B · 0a | 93.95 ns · 0B · 0a | 10.2× | 85.28 ns · 8B · 1a | 11.82 ns · 0B · 0a | 24.59 µs · 90592B · 61a | 1.167 µs · 160B · 0a | 4.266 µs · 368B · 20a | 5.845 µs · 2448B · 88a | — | 6.157 µs · 944B · 81a |
| mandelbrot | 222.6 µs · 0B · 0a | 181.9 µs · 0B · 0a | 11.24 µs · 0B · 0a | 19.8× | — | 6.345 µs · 0B · 0a | 901.4 µs · 292345B · 25008a | 493.6 µs · 169408B · 661a | 8.079 ms · 5558649B · 104191a | 1.496 ms · 324978B · 23643a | — | 1.549 ms · 365398B · 22513a |
| map-churn | 2.542 ms · 786608B · 49a | 2.53 ms · 786608B · 49a | 698.7 µs · 786608B · 49a | 3.64× | — | 682.5 µs · 19024B · 5a | — | 12.12 ms · 7213786B · 6563a | 15.34 ms · 2369293B · 176707a | — | — | 51.91 ms · 23233861B · 677427a |
| map-items | 2.499 ms · 163232B · 4228a | 2.489 ms · 163232B · 4228a | 808 µs · 168064B · 4484a | 3.09× | — | 359.5 µs · 57584B · 929a | 6.163 ms · 4080456B · 69972a | — | 100.4 ms · 82247053B · 954373a | 6.75 ms · 3412798B · 134876a | — | 7.007 ms · 1722591B · 138246a |
| map-iter | 1.85 ms · 58320B · 101a | 1.845 ms · 58320B · 101a | 284.4 µs · 58320B · 101a | 6.51× | — | 539.8 µs · 19024B · 5a | — | 12.59 ms · 6177884B · 26325a | 22.47 ms · 13957113B · 201529a | — | — | 5.836 ms · 942209B · 92444a |
| map-ops | 64.18 µs · 12976B · 4a | 64.28 µs · 12976B · 4a | 11.96 µs · 12976B · 4a | 5.37× | — | 11.21 µs · 4904B · 3a | — | 284.8 µs · 114328B · 198a | 381.9 µs · 66728B · 4078a | — | — | 1.139 ms · 478474B · 14853a |
| map-string | 6.631 ms · 174184B · 9244a | 6.6 ms · 174184B · 9244a | 1.953 ms · 406664B · 10272a | 3.39× | — | 1.041 ms · 52632B · 2112a | 7.648 ms · 1463603B · 126292a | 9.344 ms · 967087B · 9916a | 15.67 ms · 590605B · 59508a | 8.641 ms · 1037319B · 80210a | — | 9.077 ms · 1225917B · 91800a |
| mat-mul | 318.9 µs · 6216B · 6a | 316.7 µs · 6216B · 6a | 8.74 µs · 6216B · 6a | 36.5× | — | 5.648 µs · 6144B · 3a | 1.253 ms · 431714B · 34871a | 676.2 µs · 143168B · 478a | 1.236 ms · 61304B · 537a | 1.455 ms · 90712B · 9350a | — | 897.2 µs · 36613B · 6036a |
| n-body | 503.8 µs · 504B · 14a | 413.3 µs · 504B · 14a | 18.73 µs · 504B · 14a | 26.9× | — | 7.368 µs · 0B · 0a | 1.428 ms · 386899B · 35892a | 1.234 ms · 258913B · 2002a | 3.32 ms · 658435B · 81545a | 2.445 ms · 382715B · 34975a | — | 1.723 ms · 421218B · 19659a |
| n-queens | 286.7 µs · 120B · 6a | 329.6 µs · 120B · 6a | 32.28 µs · 120B · 6a | 8.88× | — | 5.966 µs · 0B · 0a | 915.3 µs · 234865B · 17784a | 567.2 µs · 14423B · 63a | 1.112 ms · 7424B · 35a | 1.453 ms · 410346B · 5147a | — | 2.02 ms · 765997B · 33371a |
| naive-checksum | 196.2 µs · 0B · 0a | 110.3 µs · 0B · 0a | 8.707 µs · 0B · 0a | 22.5× | — | 2.76 µs · 0B · 0a | 580.5 µs · 235753B · 18206a | 483.9 µs · 174768B · 682a | 859.2 µs · 155641B · 19402a | 752.2 µs · 163816B · 20409a | — | 304.9 µs · 8977B · 2071a |
| parallel-fanout | 2.392 ms · 30280B · 461a | 2.728 ms · 30280B · 461a | 483.6 µs · 30224B · 459a | 4.95× | — | 259.6 µs · 432B · 10a | 38.5 ms · 10262764B · 1271576a | 30.15 ms · 12562176B · 49071a | 52.87 ms · 10460901B · 1307575a | 44.74 ms · 10461926B · 1307592a | — | 9.879 ms · 1055873B · 262404a |
| permutation-flips | 107.1 µs · 7680B · 128a | 107.2 µs · 7680B · 128a | 15.66 µs · 7680B · 128a | 6.83× | — | 1.877 ns · 0B · 0a | 534.8 µs · 292857B · 9856a | 239 µs · 78808B · 451a | 545 µs · 122504B · 765a | 496.1 µs · 111976B · 2368a | — | 1.078 µs · 528B · 13a |
| recursive-fib-20 | 612.9 µs · 0B · 0a | 626.4 µs · 0B · 0a | 47.15 µs · 0B · 0a | 13× | 42.73 µs · 8B · 1a | 21.56 µs · 0B · 0a | 1.799 ms · 319346B · 28655a | 2.126 ms · 704B · 2a | 2.95 ms · 4680B · 39a | 11.59 ms · 9807911B · 109494a | — | 11.57 ms · 8302676B · 192848a |
| recursive-fib-35 | 834.7 ms · 0B · 0a | 850.1 ms · 0B · 0a | 64.06 ms · 0B · 0a | 13× | 58.2 ms · 8B · 1a | 29.19 ms · 0B · 0a | 2.409 s · 312797120B · 39088167a | 2.888 s · 971008B · 3793a | 4.011 s · 375360B · 46373a | 15.71 s · 13378012112B · 149349920a | — | — |
| sieve | 15.55 µs · 1048B · 2a | 15.6 µs · 1048B · 2a | 937.2 ns · 1048B · 2a | 16.6× | 1.027 µs · 8B · 1a | 353.1 ns · 0B · 0a | 138.3 µs · 122504B · 1611a | 51.68 µs · 18416B · 44a | 84.61 µs · 1872B · 25a | 77.85 µs · 5704B · 30a | — | 80.64 µs · 4368B · 795a |
| sort-stress | 394.3 µs · 5136B · 512a | 377.8 µs · 5136B · 512a | 12.6 µs · 5136B · 512a | 31.3× | — | 5.955 µs · 1024B · 2a | 1.246 ms · 270945B · 19965a | 842.5 µs · 36568B · 365a | 1.787 ms · 49104B · 3621a | 1.807 ms · 23448B · 2034a | — | 912.6 µs · 17426B · 1706a |
| spectral-norm | 435.3 µs · 648B · 6a | 456.4 µs · 648B · 6a | 8.781 µs · 648B · 6a | 49.6× | — | 7.144 µs · 576B · 3a | 1.929 ms · 571371B · 54822a | 1.09 ms · 234784B · 925a | 2.45 ms · 275338B · 33729a | 4.74 ms · 2457133B · 52718a | — | 4.336 ms · 2447965B · 74232a |
| string-build | 613.8 µs · 85408B · 4107a | 599.4 µs · 85408B · 4107a | 530.7 µs · 85408B · 4107a | 1.16× | — | 390.2 µs · 855890B · 5001a | 2.343 ms · 2211274B · 36101a | 2.324 ms · 1078108B · 13859a | 3.148 ms · 1147382B · 26883a | 2.487 ms · 1326244B · 24469a | — | 3.034 ms · 2360481B · 40920a |
| string-compare | 1 ms · 21136B · 1284a | 999.6 µs · 21136B · 1284a | 197.4 µs · 21136B · 1284a | 5.07× | — | 58.77 µs · 9632B · 1585a | 1.651 ms · 296281B · 20528a | 1.109 ms · 59712B · 3431a | 2.313 ms · 50744B · 3848a | 1.806 ms · 209521B · 5520a | — | 2.332 ms · 495931B · 31526a |
| struct-tree-walk | 260 µs · 768B · 8a | 260.9 µs · 768B · 8a | 105.5 µs · 768B · 8a | 2.46× | — | 1.878 ns · 0B · 0a | 640.5 µs · 458378B · 5114a | 1.338 ms · 818513B · 11253a | 1.078 ms · 558962B · 6149a | 3.349 ms · 2570670B · 34797a | — | 1.286 µs · 600B · 17a |
| tail-ping-pong | 21.87 µs · 0B · 0a | 21.89 µs · 0B · 0a | 463.1 ns · 0B · 0a | 47.2× | — | 891.1 ns · 0B · 0a | 106.1 µs · 106112B · 2001a | 36.55 µs · 21856B · 85a | 109.6 µs · 13984B · 1726a | 116.4 µs · 14280B · 1731a | — | 577 µs · 348829B · 9016a |
| tail-sum | 21.78 µs · 0B · 0a | 21.76 µs · 0B · 0a | 664.6 ns · 0B · 0a | 32.8× | — | 301.8 ns · 0B · 0a | 106 µs · 106112B · 2001a | 36.24 µs · 21856B · 85a | 110.4 µs · 13984B · 1726a | 116.4 µs · 14280B · 1731a | — | 82.45 µs · 4608B · 1017a |
| typed-array-sum | 5.855 µs · 0B · 0a | 5.87 µs · 0B · 0a | 274.4 ns · 0B · 0a | 21.3× | 265.5 ns · 8B · 1a | 1.879 ns · 0B · 0a | 43.76 µs · 94208B · 513a | 8.439 µs · 4000B · 15a | 26.78 µs · 2080B · 238a | 17.17 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.4 µs · 18424B · 2046a | 105.1 µs · 18424B · 2046a | 1.355 µs · 18424B · 2046a | 77× | — | 361.1 ns · 0B · 0a | 98.84 µs · 107608B · 2188a | — | 972.6 µs · 467523B · 13755a | 394.2 µs · 199938B · 7772a | — | 100.7 µs · 13545B · 1317a |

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
