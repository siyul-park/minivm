# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.619 µs · 0B · 0a | 8.563 µs · 0B · 0a | 5.219 µs · 0B · 0a | 1.65× | — | 1.652 µs · 1024B · 128a | 36.94 µs · 96288B · 388a | 16.86 µs · 14376B · 256a | 71.68 µs · 78016B · 770a | 11.42 µs · 5712B · 266a | — | 30.21 µs · 2308B · 276a |
| any-add-fused | 5.97 ms · 0B · 0a | 5.947 ms · 0B · 0a | 144.6 µs · 0B · 0a | 41.3× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.34 ms · 1600955B · 200021a |
| any-add-split | 8.374 ms · 0B · 0a | 5.979 ms · 0B · 0a | 145.1 µs · 0B · 0a | 57.7× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.34 ms · 1600916B · 200021a |
| async-gather | 217.8 µs · 97400B · 429a | 219.3 µs · 97400B · 429a | 219.1 µs · 169232B · 1022a | 0.994× | — | 171 µs · 3377B · 66a | — | 2.051 ms · 7219449B · 3249a | 1.36 ms · 777237B · 9707a | 406.3 µs · 186106B · 4529a | — | 390.9 µs · 58784B · 2596a |
| binary-trees | 1.73 ms · 768B · 8a | 1.726 ms · 768B · 8a | 581.4 µs · 768B · 8a | 2.98× | — | 234.4 µs · 201936B · 8414a | 3.416 ms · 1468185B · 62877a | 10.06 ms · 6995674B · 92703a | 8.703 ms · 5198828B · 69052a | 25.3 ms · 19457590B · 280714a | — | 26.49 ms · 14926197B · 437692a |
| branch-tree | 1.006 µs · 0B · 0a | 18.47 ns · 0B · 0a | 97.83 ns · 0B · 0a | 10.3× | 623.4 ns · 16B · 1a | 165 ns · 0B · 0a | 43.86 µs · 95384B · 660a | 15.06 µs · 2464B · 9a | 25.72 µs · 1992B · 196a | 23.55 µs · 2168B · 203a | — | 20.33 µs · 1640B · 219a |
| channel-pingpong | 467.6 µs · 60600B · 2081a | 469.6 µs · 60600B · 2081a | 557.6 µs · 60600B · 2081a | 0.839× | — | 186.8 µs · 262B · 3a | — | — | — | — | — | 383 µs · 34964B · 3117a |
| checked-sum | 5.254 ms · 0B · 0a | 4.876 ms · 0B · 0a | 238.7 µs · 0B · 0a | 22× | — | 87.95 µs · 0B · 0a | 14.42 ms · 4090058B · 499991a | — | 30.36 ms · 4780627B · 597520a | 17.23 ms · 3982820B · 497781a | — | 15.71 ms · 1600959B · 200022a |
| closure-counter | 5.232 µs · 64B · 2a | 5.208 µs · 64B · 2a | 885.5 ns · 64B · 2a | 5.91× | — | 40.47 ns · 0B · 0a | 38.12 µs · 92272B · 261a | 12.65 µs · 151B · 3a | 19.08 µs · 1264B · 13a | 80.16 µs · 58312B · 659a | — | 85.33 µs · 35628B · 922a |
| coroutine-gen | 55.8 µs · 240B · 3a | 56.26 µs · 240B · 3a | 9.643 µs · 240B · 3a | 5.79× | — | 43.23 µs · 208B · 7a | — | 328.7 µs · 149936B · 649a | 601.9 µs · 330649B · 6719a | 198.7 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.9 µs · 672B · 6a | 152 µs · 688B · 6a | 48.3 µs · 672B · 6a | 3.1× | — | 88.67 µs · 400B · 13a | — | 727.5 µs · 299928B · 1300a | 2.918 ms · 1822978B · 27767a | 1.149 ms · 772900B · 14463a | — | — |
| fannkuch | 655.2 µs · 34608B · 1442a | 619.6 µs · 34608B · 1442a | 172.1 µs · 34608B · 1442a | 3.81× | — | 33.03 µs · 17280B · 720a | 1.928 ms · 456579B · 25621a | 1.548 ms · 443136B · 1460a | 18.88 ms · 14005338B · 164946a | 3.373 ms · 1367678B · 16944a | — | 4.669 ms · 2501408B · 88439a |
| fnv1a64 | 110.4 µs · 16400B · 2049a | 110.1 µs · 16400B · 2049a | 1.136 µs · 16400B · 2049a | 97.2× | — | 902.8 ns · 0B · 0a | 157.7 µs · 120808B · 3838a | — | 1.428 ms · 649043B · 20522a | 372.8 µs · 162921B · 7429a | — | 152.3 µs · 17282B · 2074a |
| host-call | 78.08 µs · 0B · 0a | 77.91 µs · 0B · 0a | 78.15 µs · 0B · 0a | 0.999× | — | 3.312 µs · 0B · 0a | 166.5 µs · 139264B · 3073a | 127.2 µs · 22536B · 1079a | 743.9 µs · 158048B · 14585a | 105.2 µs · 14920B · 1799a | — | 576.1 µs · 340632B · 9231a |
| i64-wide-fib | 25.88 ms · 2913456B · 364178a | 19.52 ms · 1942304B · 242785a | 679.4 µs · 16B · 1a | 38.1× | — | 239.8 µs · 0B · 0a | 21.74 µs · 90520B · 52a | — | 150.4 ms · 64192776B · 1942302a | 327.7 ms · 253473056B · 4248842a | — | 128.1 ms · 98686592B · 2138708a |
| indirect-recursive-fib | 1.002 ms · 0B · 0a | 1.006 ms · 0B · 0a | 60.47 µs · 0B · 0a | 16.6× | 100.1 µs · 8B · 1a | 34.84 µs · 0B · 0a | 1.86 ms · 319346B · 28655a | 1.953 ms · 703B · 2a | 2.515 ms · 4680B · 39a | 11.05 ms · 10158188B · 109494a | — | 22.06 ms · 12535942B · 372171a |
| iterative-fib | 910.1 ns · 0B · 0a | 902.5 ns · 0B · 0a | 100.6 ns · 0B · 0a | 9.05× | 83.36 ns · 8B · 1a | 11.82 ns · 0B · 0a | 23.31 µs · 90592B · 61a | 1.166 µs · 159B · 0a | 4.178 µs · 368B · 20a | 5.765 µs · 2448B · 88a | — | 6.12 µs · 944B · 81a |
| mandelbrot | 219.8 µs · 0B · 0a | 181 µs · 0B · 0a | 11.24 µs · 0B · 0a | 19.6× | — | 6.324 µs · 0B · 0a | 903.6 µs · 292345B · 25008a | 483.2 µs · 169408B · 661a | 7.832 ms · 5558649B · 104191a | 1.446 ms · 324978B · 23643a | — | 1.497 ms · 365398B · 22513a |
| map-churn | 2.482 ms · 786608B · 49a | 2.47 ms · 786608B · 49a | 660.7 µs · 786608B · 49a | 3.76× | — | 678.6 µs · 19024B · 5a | — | 11.48 ms · 7213795B · 6563a | 15.35 ms · 2369296B · 176707a | — | — | 46.84 ms · 23233870B · 677427a |
| map-items | 2.466 ms · 163232B · 4228a | 2.462 ms · 163232B · 4228a | 781 µs · 169984B · 4580a | 3.16× | — | 352.2 µs · 57584B · 929a | 6.001 ms · 4080451B · 69972a | — | 97.08 ms · 82246944B · 954373a | 6.742 ms · 3412721B · 134876a | — | 6.655 ms · 1722582B · 138246a |
| map-iter | 1.886 ms · 58320B · 101a | 1.88 ms · 58320B · 101a | 277.6 µs · 58320B · 101a | 6.79× | — | 541.3 µs · 19024B · 5a | — | 12.3 ms · 6177882B · 26325a | 21.71 ms · 13957134B · 201529a | — | — | 5.665 ms · 942209B · 92444a |
| map-ops | 62.38 µs · 12976B · 4a | 62.32 µs · 12976B · 4a | 11.45 µs · 12976B · 4a | 5.45× | — | 10.75 µs · 4904B · 3a | — | 278.1 µs · 114327B · 198a | 372.5 µs · 66728B · 4078a | — | — | 1.032 ms · 478474B · 14853a |
| map-string | 6.544 ms · 174184B · 9244a | 6.585 ms · 174184B · 9244a | 1.92 ms · 472024B · 10334a | 3.41× | — | 1.038 ms · 52632B · 2112a | 7.49 ms · 1463602B · 126292a | 9.196 ms · 967108B · 9917a | 15.45 ms · 590605B · 59508a | 8.557 ms · 1037371B · 80210a | — | 8.86 ms · 1225918B · 91800a |
| mat-mul | 316.6 µs · 6216B · 6a | 316.8 µs · 6216B · 6a | 8.629 µs · 6216B · 6a | 36.7× | — | 5.356 µs · 6144B · 3a | 1.216 ms · 431714B · 34871a | 665.7 µs · 143168B · 478a | 1.208 ms · 61304B · 537a | 1.443 ms · 90712B · 9350a | — | 902.2 µs · 36612B · 6036a |
| n-body | 492.9 µs · 504B · 14a | 406.2 µs · 504B · 14a | 18.2 µs · 504B · 14a | 27.1× | — | 7.371 µs · 0B · 0a | 1.405 ms · 386898B · 35892a | 1.213 ms · 258913B · 2002a | 3.149 ms · 658435B · 81545a | 2.344 ms · 382714B · 34975a | — | 1.673 ms · 421223B · 19659a |
| n-queens | 290.2 µs · 120B · 6a | 329.6 µs · 120B · 6a | 31.11 µs · 120B · 6a | 9.33× | — | 5.954 µs · 0B · 0a | 901.9 µs · 234865B · 17784a | 575.1 µs · 14423B · 63a | 1.098 ms · 7424B · 35a | 1.407 ms · 410345B · 5147a | — | 1.963 ms · 765993B · 33371a |
| naive-checksum | 191.8 µs · 0B · 0a | 109.5 µs · 0B · 0a | 8.703 µs · 0B · 0a | 22× | — | 2.758 µs · 0B · 0a | 580 µs · 235753B · 18206a | 479.3 µs · 174768B · 682a | 829.8 µs · 155640B · 19402a | 736.3 µs · 163817B · 20409a | — | 306.2 µs · 8977B · 2071a |
| parallel-fanout | 2.454 ms · 30336B · 461a | 2.452 ms · 30280B · 461a | 368.8 µs · 30392B · 461a | 6.65× | — | 261.9 µs · 432B · 10a | 37.44 ms · 10262766B · 1271576a | 29.69 ms · 12562176B · 49071a | 50.14 ms · 10460912B · 1307575a | 44.08 ms · 10461947B · 1307592a | — | 10.26 ms · 1055879B · 262404a |
| permutation-flips | 105.3 µs · 7680B · 128a | 105.4 µs · 7680B · 128a | 15.6 µs · 7680B · 128a | 6.75× | — | 1.878 ns · 0B · 0a | 521.5 µs · 292857B · 9856a | 231.5 µs · 78808B · 451a | 534.7 µs · 122504B · 765a | 484.2 µs · 111976B · 2368a | — | 998.7 ns · 528B · 13a |
| recursive-fib-20 | 610.6 µs · 0B · 0a | 627.6 µs · 0B · 0a | 47.12 µs · 0B · 0a | 13× | 42.8 µs · 8B · 1a | 21.35 µs · 0B · 0a | 1.747 ms · 319345B · 28655a | 2.143 ms · 704B · 2a | 2.936 ms · 4680B · 39a | 11.12 ms · 9807914B · 109494a | — | 10.63 ms · 8302656B · 192847a |
| recursive-fib-35 | 824.4 ms · 0B · 0a | 834.6 ms · 0B · 0a | 63.88 ms · 0B · 0a | 12.9× | 58.22 ms · 8B · 1a | 29.05 ms · 0B · 0a | 2.319 s · 312797232B · 39088167a | 2.915 s · 971008B · 3793a | 3.993 s · 375360B · 46373a | 15.17 s · 13378013200B · 149349918a | — | — |
| sieve | 15.61 µs · 1048B · 2a | 15.54 µs · 1048B · 2a | 905.2 ns · 1048B · 2a | 17.2× | 1.033 µs · 8B · 1a | 354 ns · 0B · 0a | 136.3 µs · 122504B · 1611a | 50.8 µs · 18416B · 44a | 83.71 µs · 1872B · 25a | 77.53 µs · 5704B · 30a | — | 80.95 µs · 4368B · 795a |
| sort-stress | 408.8 µs · 5136B · 512a | 376.4 µs · 5136B · 512a | 12.62 µs · 5136B · 512a | 32.4× | — | 5.824 µs · 1024B · 2a | 1.207 ms · 270945B · 19965a | 832.7 µs · 36567B · 365a | 1.785 ms · 49104B · 3621a | 1.795 ms · 23448B · 2034a | — | 914.9 µs · 17425B · 1706a |
| spectral-norm | 414.4 µs · 648B · 6a | 341.7 µs · 648B · 6a | 8.148 µs · 648B · 6a | 50.9× | — | 7.056 µs · 576B · 3a | 1.855 ms · 571370B · 54822a | 1.073 ms · 234784B · 925a | 2.364 ms · 275337B · 33729a | 4.621 ms · 2457134B · 52718a | — | 4.085 ms · 2447957B · 74232a |
| string-build | 589.1 µs · 85408B · 4107a | 579 µs · 85408B · 4107a | 478.2 µs · 85408B · 4107a | 1.23× | — | 351.9 µs · 855888B · 5001a | 2.224 ms · 2211272B · 36101a | 2.231 ms · 1078110B · 13859a | 3.087 ms · 1147382B · 26883a | 2.378 ms · 1326240B · 24469a | — | 2.91 ms · 2360466B · 40920a |
| string-compare | 1.016 ms · 21136B · 1284a | 1.017 ms · 21136B · 1284a | 195.8 µs · 21136B · 1284a | 5.19× | — | 58.36 µs · 9632B · 1585a | 1.592 ms · 296281B · 20528a | 1.096 ms · 59712B · 3431a | 2.29 ms · 50744B · 3848a | 1.824 ms · 209521B · 5520a | — | 2.242 ms · 495931B · 31526a |
| struct-tree-walk | 261.1 µs · 768B · 8a | 260.7 µs · 768B · 8a | 105.7 µs · 768B · 8a | 2.47× | — | 1.889 ns · 0B · 0a | 622.9 µs · 458378B · 5114a | 1.303 ms · 818512B · 11253a | 1.061 ms · 558962B · 6149a | 3.215 ms · 2570663B · 34797a | — | 1.185 µs · 600B · 17a |
| tail-ping-pong | 21.82 µs · 0B · 0a | 21.71 µs · 0B · 0a | 464.4 ns · 0B · 0a | 47× | — | 891.1 ns · 0B · 0a | 105.3 µs · 106112B · 2001a | 35.53 µs · 21856B · 85a | 108.4 µs · 13984B · 1726a | 113.9 µs · 14280B · 1731a | — | 539.3 µs · 348829B · 9016a |
| tail-sum | 21.86 µs · 0B · 0a | 21.89 µs · 0B · 0a | 671.6 ns · 0B · 0a | 32.5× | — | 300.9 ns · 0B · 0a | 104.5 µs · 106112B · 2001a | 35.2 µs · 21856B · 85a | 108.3 µs · 13984B · 1726a | 114.5 µs · 14280B · 1731a | — | 83.11 µs · 4608B · 1017a |
| typed-array-sum | 5.89 µs · 0B · 0a | 5.88 µs · 0B · 0a | 273.2 ns · 0B · 0a | 21.6× | 256.9 ns · 8B · 1a | 1.876 ns · 0B · 0a | 42.53 µs · 94208B · 513a | 8.323 µs · 4000B · 15a | 26.66 µs · 2080B · 238a | 16.79 µs · 2496B · 246a | — | — |
| xorshift-i64 | 102.1 µs · 18424B · 2046a | 100.8 µs · 18424B · 2046a | 1.276 µs · 18424B · 2046a | 80× | — | 360.4 ns · 0B · 0a | 97.67 µs · 107608B · 2188a | — | 951.2 µs · 467522B · 13755a | 386.7 µs · 199938B · 7772a | — | 100.4 µs · 13545B · 1317a |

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
