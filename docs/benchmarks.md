# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.718 µs · 0B · 0a | 8.563 µs · 0B · 0a | 5.282 µs · 0B · 0a | 1.65× | — | 1.74 µs · 1024B · 128a | 36.14 µs · 96288B · 388a | 18.04 µs · 14376B · 256a | 74.12 µs · 78016B · 770a | 12.56 µs · 5712B · 266a | — | 30.47 µs · 2308B · 276a |
| any-add-fused | 5.923 ms · 0B · 0a | 5.874 ms · 0B · 0a | 144.4 µs · 0B · 0a | 41× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.28 ms · 1600925B · 200021a |
| any-add-split | 8.342 ms · 0B · 0a | 5.916 ms · 0B · 0a | 145.3 µs · 0B · 0a | 57.4× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.36 ms · 1600948B · 200021a |
| async-gather | 214.8 µs · 97400B · 429a | 214.6 µs · 97400B · 429a | 218.6 µs · 171000B · 1114a | 0.983× | — | 211.1 µs · 3386B · 66a | — | 1.947 ms · 7219454B · 3249a | 1.531 ms · 777242B · 9707a | 471.1 µs · 186107B · 4529a | — | 485 µs · 58784B · 2596a |
| binary-trees | 1.73 ms · 768B · 8a | 1.728 ms · 768B · 8a | 580.8 µs · 768B · 8a | 2.98× | — | 246.9 µs · 201936B · 8414a | 3.664 ms · 1468185B · 62877a | 10.31 ms · 6995683B · 92703a | 9.03 ms · 5198705B · 69052a | 26.44 ms · 19457588B · 280714a | — | 28.54 ms · 14926197B · 437692a |
| branch-tree | 1.029 µs · 0B · 0a | 18.74 ns · 0B · 0a | 98.76 ns · 0B · 0a | 10.4× | 624.7 ns · 16B · 1a | 165 ns · 0B · 0a | 43.47 µs · 95384B · 660a | 15.13 µs · 2464B · 9a | 26 µs · 1992B · 196a | 23.68 µs · 2168B · 203a | — | 20.47 µs · 1640B · 219a |
| channel-pingpong | 476.4 µs · 60600B · 2081a | 480.7 µs · 60600B · 2081a | 554.3 µs · 60600B · 2081a | 0.859× | — | 187.5 µs · 263B · 3a | — | — | — | — | — | 387.8 µs · 34960B · 3117a |
| checked-sum | 5.257 ms · 0B · 0a | 4.891 ms · 0B · 0a | 238.6 µs · 0B · 0a | 22× | — | 87.95 µs · 0B · 0a | 14.58 ms · 4090056B · 499991a | — | 30.65 ms · 4780622B · 597520a | 17.06 ms · 3982820B · 497781a | — | 15.79 ms · 1600960B · 200022a |
| closure-counter | 5.211 µs · 64B · 2a | 5.231 µs · 64B · 2a | 896.8 ns · 64B · 2a | 5.81× | — | 40.46 ns · 0B · 0a | 39.67 µs · 92272B · 261a | 12.66 µs · 151B · 3a | 19.12 µs · 1264B · 13a | 81.14 µs · 58312B · 659a | — | 87.22 µs · 35628B · 922a |
| coroutine-gen | 56.04 µs · 240B · 3a | 55.92 µs · 240B · 3a | 9.598 µs · 240B · 3a | 5.84× | — | 42.85 µs · 208B · 7a | — | 325.6 µs · 149935B · 649a | 613.2 µs · 330650B · 6719a | 202.2 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150.8 µs · 672B · 6a | 151.7 µs · 688B · 6a | 48.54 µs · 672B · 6a | 3.11× | — | 86.67 µs · 400B · 13a | — | 734.8 µs · 299927B · 1300a | 3.035 ms · 1822978B · 27767a | 1.182 ms · 772900B · 14463a | — | — |
| fannkuch | 656 µs · 34608B · 1442a | 620.7 µs · 34608B · 1442a | 184.1 µs · 34608B · 1442a | 3.56× | — | 33.51 µs · 17280B · 720a | 1.943 ms · 456578B · 25621a | 1.552 ms · 443136B · 1460a | 19.76 ms · 14005344B · 164946a | 3.454 ms · 1367678B · 16944a | — | 4.755 ms · 2501409B · 88439a |
| fnv1a64 | 111.3 µs · 16400B · 2049a | 111.3 µs · 16400B · 2049a | 1.135 µs · 16400B · 2049a | 98× | — | 902.4 ns · 0B · 0a | 155.3 µs · 120808B · 3838a | — | 1.464 ms · 649043B · 20522a | 380.8 µs · 162921B · 7429a | — | 152.9 µs · 17281B · 2074a |
| host-call | 77.8 µs · 0B · 0a | 78.08 µs · 0B · 0a | 78.07 µs · 0B · 0a | 0.997× | — | 3.313 µs · 0B · 0a | 172.6 µs · 139264B · 3073a | 131 µs · 22536B · 1079a | 763.5 µs · 158048B · 14585a | 106.4 µs · 14920B · 1799a | — | 591.6 µs · 340634B · 9231a |
| i64-wide-fib | 26.18 ms · 2913456B · 364178a | 19.65 ms · 1942288B · 242785a | 680 µs · 16B · 1a | 38.5× | — | 238.9 µs · 0B · 0a | 24.07 µs · 90520B · 52a | — | 153.6 ms · 64192840B · 1942302a | 343.6 ms · 253472736B · 4248840a | — | 133.4 ms · 98686576B · 2138708a |
| indirect-recursive-fib | 1.001 ms · 0B · 0a | 1.003 ms · 0B · 0a | 60.46 µs · 0B · 0a | 16.6× | 98.53 µs · 8B · 1a | 35.33 µs · 0B · 0a | 1.899 ms · 319346B · 28655a | 1.957 ms · 703B · 2a | 2.519 ms · 4680B · 39a | 11.61 ms · 10158187B · 109494a | — | 23.19 ms · 12535920B · 372170a |
| iterative-fib | 916.3 ns · 0B · 0a | 904.8 ns · 0B · 0a | 96.2 ns · 0B · 0a | 9.52× | 84.2 ns · 8B · 1a | 11.82 ns · 0B · 0a | 23.97 µs · 90592B · 61a | 1.169 µs · 160B · 0a | 4.206 µs · 368B · 20a | 5.931 µs · 2448B · 88a | — | 6.104 µs · 944B · 81a |
| mandelbrot | 218.6 µs · 0B · 0a | 180.4 µs · 0B · 0a | 11.26 µs · 0B · 0a | 19.4× | — | 6.322 µs · 0B · 0a | 897.6 µs · 292345B · 25008a | 486.2 µs · 169408B · 661a | 8.13 ms · 5558654B · 104191a | 1.477 ms · 324979B · 23643a | — | 1.518 ms · 365399B · 22513a |
| map-churn | 2.481 ms · 786608B · 49a | 2.49 ms · 786608B · 49a | 662.2 µs · 786608B · 49a | 3.75× | — | 677.8 µs · 19024B · 5a | — | 11.75 ms · 7213790B · 6563a | 15.69 ms · 2369301B · 176707a | — | — | 51.55 ms · 23233893B · 677427a |
| map-items | 2.461 ms · 163232B · 4228a | 2.462 ms · 163232B · 4228a | 787.2 µs · 169984B · 4580a | 3.13× | — | 352.9 µs · 57584B · 929a | 6.184 ms · 4080458B · 69972a | — | 100.5 ms · 82246952B · 954373a | 6.863 ms · 3412792B · 134876a | — | 6.775 ms · 1722613B · 138246a |
| map-iter | 1.888 ms · 58320B · 101a | 1.881 ms · 58320B · 101a | 279.1 µs · 58320B · 101a | 6.76× | — | 538 µs · 19024B · 5a | — | 12.23 ms · 6177874B · 26325a | 22.69 ms · 13957123B · 201529a | — | — | 5.715 ms · 942214B · 92444a |
| map-ops | 62.44 µs · 12976B · 4a | 62.34 µs · 12976B · 4a | 11.57 µs · 12976B · 4a | 5.4× | — | 10.83 µs · 4904B · 3a | — | 278.5 µs · 114328B · 198a | 381.8 µs · 66728B · 4078a | — | — | 1.075 ms · 478473B · 14853a |
| map-string | 6.558 ms · 174184B · 9244a | 6.569 ms · 174184B · 9244a | 1.93 ms · 394056B · 9713a | 3.4× | — | 1.037 ms · 52632B · 2112a | 7.698 ms · 1463603B · 126292a | 9.254 ms · 967102B · 9917a | 15.51 ms · 590606B · 59508a | 8.559 ms · 1037328B · 80210a | — | 8.896 ms · 1225923B · 91800a |
| mat-mul | 317.2 µs · 6216B · 6a | 317 µs · 6216B · 6a | 8.671 µs · 6216B · 6a | 36.6× | — | 5.332 µs · 6144B · 3a | 1.241 ms · 431715B · 34871a | 661.9 µs · 143168B · 478a | 1.208 ms · 61304B · 537a | 1.447 ms · 90712B · 9350a | — | 905.1 µs · 36614B · 6036a |
| n-body | 492.9 µs · 504B · 14a | 405.8 µs · 504B · 14a | 18.64 µs · 504B · 14a | 26.4× | — | 7.371 µs · 0B · 0a | 1.42 ms · 386898B · 35892a | 1.211 ms · 258913B · 2002a | 3.255 ms · 658437B · 81545a | 2.4 ms · 382715B · 34975a | — | 1.693 ms · 421216B · 19659a |
| n-queens | 287.4 µs · 120B · 6a | 329 µs · 120B · 6a | 31.22 µs · 120B · 6a | 9.21× | — | 5.957 µs · 0B · 0a | 922 µs · 234865B · 17784a | 567.6 µs · 14423B · 63a | 1.101 ms · 7424B · 35a | 1.445 ms · 410346B · 5147a | — | 1.991 ms · 765995B · 33371a |
| naive-checksum | 191.3 µs · 0B · 0a | 109.3 µs · 0B · 0a | 8.653 µs · 0B · 0a | 22.1× | — | 2.758 µs · 0B · 0a | 596.9 µs · 235753B · 18206a | 477 µs · 174768B · 682a | 871.4 µs · 155640B · 19402a | 764.1 µs · 163817B · 20409a | — | 305.7 µs · 8977B · 2071a |
| parallel-fanout | 2.517 ms · 30280B · 461a | 2.417 ms · 30280B · 461a | 368.2 µs · 30336B · 461a | 6.84× | — | 266.7 µs · 432B · 10a | 38.46 ms · 10262764B · 1271576a | 29.71 ms · 12562176B · 49071a | 53.3 ms · 10460904B · 1307575a | 45.69 ms · 10461936B · 1307592a | — | 10.03 ms · 1055908B · 262404a |
| permutation-flips | 105.5 µs · 7680B · 128a | 105.5 µs · 7680B · 128a | 15.43 µs · 7680B · 128a | 6.84× | — | 1.876 ns · 0B · 0a | 528.2 µs · 292857B · 9856a | 234.9 µs · 78808B · 451a | 546 µs · 122504B · 765a | 493.1 µs · 111976B · 2368a | — | 1.027 µs · 528B · 13a |
| recursive-fib-20 | 608.5 µs · 0B · 0a | 631.9 µs · 0B · 0a | 47.19 µs · 0B · 0a | 12.9× | 42.74 µs · 8B · 1a | 21.43 µs · 0B · 0a | 1.79 ms · 319345B · 28655a | 2.142 ms · 704B · 2a | 2.937 ms · 4680B · 39a | 11.45 ms · 9807914B · 109494a | — | 11.3 ms · 8302674B · 192848a |
| recursive-fib-35 | 825.6 ms · 0B · 0a | 833.7 ms · 0B · 0a | 64.31 ms · 0B · 0a | 12.8× | 58.24 ms · 8B · 1a | 28.98 ms · 0B · 0a | 2.387 s · 312797120B · 39088167a | 2.972 s · 971008B · 3793a | 4 s · 375360B · 46373a | 15.67 s · 13378019504B · 149349983a | — | — |
| sieve | 15.6 µs · 1048B · 2a | 15.47 µs · 1048B · 2a | 925.8 ns · 1048B · 2a | 16.8× | 1.023 µs · 8B · 1a | 354.3 ns · 0B · 0a | 135.8 µs · 122504B · 1611a | 53.01 µs · 18416B · 44a | 83.83 µs · 1872B · 25a | 77.38 µs · 5704B · 30a | — | 80.77 µs · 4368B · 795a |
| sort-stress | 392.9 µs · 5136B · 512a | 377.3 µs · 5136B · 512a | 12.61 µs · 5136B · 512a | 31.2× | — | 5.834 µs · 1024B · 2a | 1.233 ms · 270945B · 19965a | 834.8 µs · 36568B · 365a | 1.795 ms · 49104B · 3621a | 1.799 ms · 23448B · 2034a | — | 914.1 µs · 17425B · 1706a |
| spectral-norm | 415.8 µs · 648B · 6a | 341.3 µs · 648B · 6a | 8.187 µs · 648B · 6a | 50.8× | — | 7.057 µs · 576B · 3a | 1.9 ms · 571371B · 54822a | 1.072 ms · 234784B · 925a | 2.42 ms · 275337B · 33729a | 4.743 ms · 2457136B · 52718a | — | 4.303 ms · 2447963B · 74232a |
| string-build | 612.9 µs · 85408B · 4107a | 587.4 µs · 85408B · 4107a | 483.2 µs · 85408B · 4107a | 1.27× | — | 363.2 µs · 855888B · 5001a | 2.294 ms · 2211270B · 36101a | 2.247 ms · 1078112B · 13859a | 3.112 ms · 1147381B · 26883a | 2.424 ms · 1326244B · 24469a | — | 2.957 ms · 2360477B · 40920a |
| string-compare | 1.015 ms · 21136B · 1284a | 1.017 ms · 21136B · 1284a | 195.2 µs · 21136B · 1284a | 5.2× | — | 58.65 µs · 9632B · 1585a | 1.63 ms · 296281B · 20528a | 1.113 ms · 59712B · 3431a | 2.288 ms · 50744B · 3848a | 1.834 ms · 209521B · 5520a | — | 2.275 ms · 495922B · 31526a |
| struct-tree-walk | 260 µs · 768B · 8a | 260.9 µs · 768B · 8a | 106.2 µs · 768B · 8a | 2.45× | — | 1.889 ns · 0B · 0a | 645 µs · 458379B · 5114a | 1.352 ms · 818511B · 11253a | 1.078 ms · 558961B · 6149a | 3.394 ms · 2570662B · 34797a | — | 1.186 µs · 600B · 17a |
| tail-ping-pong | 22.58 µs · 0B · 0a | 21.76 µs · 0B · 0a | 462 ns · 0B · 0a | 48.9× | — | 891 ns · 0B · 0a | 104.3 µs · 106112B · 2001a | 37.44 µs · 21856B · 85a | 111.2 µs · 13984B · 1726a | 115.8 µs · 14280B · 1731a | — | 572.5 µs · 348830B · 9016a |
| tail-sum | 21.98 µs · 0B · 0a | 21.93 µs · 0B · 0a | 667.1 ns · 0B · 0a | 32.9× | — | 300.9 ns · 0B · 0a | 103.9 µs · 106112B · 2001a | 37.46 µs · 21856B · 85a | 111.1 µs · 13984B · 1726a | 116.3 µs · 14280B · 1731a | — | 82.7 µs · 4608B · 1017a |
| typed-array-sum | 5.929 µs · 0B · 0a | 5.852 µs · 0B · 0a | 277.2 ns · 0B · 0a | 21.4× | 257.2 ns · 8B · 1a | 1.877 ns · 0B · 0a | 43.02 µs · 94208B · 513a | 8.758 µs · 3999B · 15a | 26.8 µs · 2080B · 238a | 17.17 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.2 µs · 18424B · 2046a | 103.2 µs · 18424B · 2046a | 1.309 µs · 18424B · 2046a | 78.8× | — | 361.2 ns · 0B · 0a | 99.32 µs · 107608B · 2188a | — | 972.9 µs · 467522B · 13755a | 396.4 µs · 199938B · 7772a | — | 100.9 µs · 13545B · 1317a |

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
