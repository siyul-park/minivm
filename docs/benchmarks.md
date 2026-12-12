# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.617 µs · 0B · 0a | 8.592 µs · 0B · 0a | 5.281 µs · 0B · 0a | 1.63× | — | 1.688 µs · 1024B · 128a | 35.82 µs · 96288B · 388a | 17.07 µs · 14376B · 256a | 72.25 µs · 78016B · 770a | 12.08 µs · 5712B · 266a | — | 30.49 µs · 2308B · 276a |
| any-add-fused | 5.912 ms · 0B · 0a | 5.914 ms · 0B · 0a | 144.7 µs · 0B · 0a | 40.8× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.28 ms · 1600955B · 200021a |
| any-add-split | 8.326 ms · 0B · 0a | 5.913 ms · 0B · 0a | 146.1 µs · 0B · 0a | 57× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.27 ms · 1600954B · 200021a |
| async-gather | 212.6 µs · 97400B · 429a | 211.7 µs · 97400B · 429a | 214.7 µs · 142752B · 1156a | 0.99× | — | 179 µs · 3377B · 66a | — | 2.268 ms · 7219466B · 3249a | 1.506 ms · 777243B · 9707a | 431.3 µs · 186107B · 4529a | — | 378.7 µs · 58784B · 2596a |
| binary-trees | 1.733 ms · 768B · 8a | 1.726 ms · 768B · 8a | 580.9 µs · 768B · 8a | 2.98× | — | 241.4 µs · 201936B · 8414a | 3.599 ms · 1468185B · 62877a | 10.11 ms · 6995678B · 92703a | 8.75 ms · 5198702B · 69052a | 25.56 ms · 19457596B · 280714a | — | 28.51 ms · 14926198B · 437692a |
| branch-tree | 976.7 ns · 0B · 0a | 19.8 ns · 0B · 0a | 101.5 ns · 0B · 0a | 9.62× | 622.4 ns · 16B · 1a | 164.7 ns · 0B · 0a | 42.83 µs · 95384B · 660a | 15.11 µs · 2464B · 9a | 25.91 µs · 1992B · 196a | 23.52 µs · 2168B · 203a | — | 20.57 µs · 1640B · 219a |
| channel-pingpong | 469.3 µs · 60600B · 2081a | 478 µs · 60600B · 2081a | 557.8 µs · 60600B · 2081a | 0.841× | — | 184.7 µs · 262B · 3a | — | — | — | — | — | 379.3 µs · 34962B · 3117a |
| checked-sum | 5.25 ms · 0B · 0a | 4.879 ms · 0B · 0a | 238.8 µs · 0B · 0a | 22× | — | 87.98 µs · 0B · 0a | 15.11 ms · 4090061B · 499991a | — | 30.81 ms · 4781181B · 597520a | 17.38 ms · 3982821B · 497781a | — | 15.79 ms · 1600976B · 200022a |
| closure-counter | 5.238 µs · 64B · 2a | 5.246 µs · 64B · 2a | 898.2 ns · 64B · 2a | 5.83× | — | 40.84 ns · 0B · 0a | 39.56 µs · 92272B · 261a | 12.88 µs · 151B · 3a | 19.04 µs · 1264B · 13a | 79.11 µs · 58312B · 659a | — | 88.94 µs · 35628B · 922a |
| coroutine-gen | 55.98 µs · 240B · 3a | 55.92 µs · 240B · 3a | 9.55 µs · 240B · 3a | 5.86× | — | 42.41 µs · 208B · 7a | — | 322.7 µs · 149935B · 649a | 608.6 µs · 330649B · 6719a | 202.4 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150.6 µs · 672B · 6a | 151.6 µs · 688B · 6a | 48.63 µs · 672B · 6a | 3.1× | — | 89.55 µs · 400B · 13a | — | 730.1 µs · 299928B · 1300a | 2.935 ms · 1822977B · 27767a | 1.163 ms · 772900B · 14463a | — | — |
| fannkuch | 654.9 µs · 34608B · 1442a | 619.5 µs · 34608B · 1442a | 171.1 µs · 34608B · 1442a | 3.83× | — | 33.32 µs · 17280B · 720a | 1.918 ms · 456578B · 25621a | 1.543 ms · 443136B · 1460a | 19.12 ms · 14005344B · 164946a | 3.394 ms · 1367677B · 16944a | — | 4.594 ms · 2501399B · 88439a |
| fnv1a64 | 108.9 µs · 16400B · 2049a | 108.9 µs · 16400B · 2049a | 1.134 µs · 16400B · 2049a | 96× | — | 902.6 ns · 0B · 0a | 155.4 µs · 120808B · 3838a | — | 1.413 ms · 649043B · 20522a | 364.7 µs · 162921B · 7429a | — | 152.6 µs · 17282B · 2074a |
| host-call | 77.95 µs · 0B · 0a | 77.85 µs · 0B · 0a | 77.72 µs · 0B · 0a | 1× | — | 3.312 µs · 0B · 0a | 168.9 µs · 139264B · 3073a | 129.5 µs · 22536B · 1079a | 754.8 µs · 158048B · 14585a | 105.2 µs · 14920B · 1799a | — | 561.9 µs · 340632B · 9231a |
| i64-wide-fib | 25.62 ms · 2913456B · 364178a | 19.47 ms · 1942304B · 242785a | 679.5 µs · 16B · 1a | 37.7× | — | 239.7 µs · 0B · 0a | 23.06 µs · 90520B · 52a | — | 150.4 ms · 64192824B · 1942303a | 336.2 ms · 253472608B · 4248839a | — | 127.2 ms · 98686549B · 2138708a |
| indirect-recursive-fib | 1.003 ms · 0B · 0a | 1.003 ms · 0B · 0a | 60.52 µs · 0B · 0a | 16.6× | 107.3 µs · 8B · 1a | 35.05 µs · 0B · 0a | 1.855 ms · 319346B · 28655a | 1.953 ms · 703B · 2a | 2.515 ms · 4680B · 39a | 11.25 ms · 10158184B · 109494a | — | 22.22 ms · 12535920B · 372170a |
| iterative-fib | 918 ns · 0B · 0a | 907 ns · 0B · 0a | 95.7 ns · 0B · 0a | 9.59× | 83.52 ns · 8B · 1a | 11.82 ns · 0B · 0a | 23.61 µs · 90592B · 61a | 1.172 µs · 159B · 0a | 4.175 µs · 368B · 20a | 5.794 µs · 2448B · 88a | — | 6.136 µs · 944B · 81a |
| mandelbrot | 219.5 µs · 0B · 0a | 180.4 µs · 0B · 0a | 11.23 µs · 0B · 0a | 19.5× | — | 6.325 µs · 0B · 0a | 901 µs · 292345B · 25008a | 483 µs · 169408B · 661a | 8.055 ms · 5558649B · 104191a | 1.437 ms · 324978B · 23643a | — | 1.499 ms · 365394B · 22513a |
| map-churn | 2.535 ms · 786608B · 49a | 2.536 ms · 786608B · 49a | 670.6 µs · 786608B · 49a | 3.78× | — | 678.7 µs · 19024B · 5a | — | 11.4 ms · 7213776B · 6563a | 14.93 ms · 2369296B · 176707a | — | — | 47.06 ms · 23233886B · 677427a |
| map-items | 2.443 ms · 163232B · 4228a | 2.446 ms · 163232B · 4228a | 774.9 µs · 169984B · 4580a | 3.15× | — | 351.8 µs · 57584B · 929a | 6.076 ms · 4080456B · 69972a | — | 98.19 ms · 82246860B · 954372a | 6.843 ms · 3412788B · 134876a | — | 6.655 ms · 1722601B · 138246a |
| map-iter | 1.886 ms · 58320B · 101a | 1.88 ms · 58320B · 101a | 278.2 µs · 58320B · 101a | 6.78× | — | 537.7 µs · 19024B · 5a | — | 12.31 ms · 6177884B · 26325a | 21.94 ms · 13957101B · 201529a | — | — | 5.702 ms · 942215B · 92444a |
| map-ops | 62.82 µs · 12976B · 4a | 63.03 µs · 12976B · 4a | 11.88 µs · 12976B · 4a | 5.29× | — | 10.94 µs · 4904B · 3a | — | 284.8 µs · 114327B · 198a | 373.7 µs · 66728B · 4078a | — | — | 1.034 ms · 478475B · 14853a |
| map-string | 6.563 ms · 174184B · 9244a | 6.563 ms · 174184B · 9244a | 1.937 ms · 597776B · 11754a | 3.39× | — | 1.039 ms · 52632B · 2112a | 7.542 ms · 1463606B · 126292a | 9.242 ms · 967107B · 9917a | 15.52 ms · 590602B · 59508a | 8.454 ms · 1037364B · 80210a | — | 8.883 ms · 1225925B · 91800a |
| mat-mul | 316.5 µs · 6216B · 6a | 316.7 µs · 6216B · 6a | 8.743 µs · 6216B · 6a | 36.2× | — | 5.469 µs · 6144B · 3a | 1.23 ms · 431714B · 34871a | 668 µs · 143168B · 478a | 1.213 ms · 61304B · 537a | 1.441 ms · 90712B · 9350a | — | 907.8 µs · 36613B · 6036a |
| n-body | 494.9 µs · 504B · 14a | 406.6 µs · 504B · 14a | 18.42 µs · 504B · 14a | 26.9× | — | 7.367 µs · 0B · 0a | 1.388 ms · 386898B · 35892a | 1.202 ms · 258914B · 2002a | 3.154 ms · 658435B · 81545a | 2.33 ms · 382715B · 34975a | — | 1.685 ms · 421217B · 19659a |
| n-queens | 286.9 µs · 120B · 6a | 330.3 µs · 120B · 6a | 31.1 µs · 120B · 6a | 9.22× | — | 5.955 µs · 0B · 0a | 884.3 µs · 234865B · 17784a | 566.6 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.433 ms · 410346B · 5147a | — | 1.963 ms · 765997B · 33371a |
| naive-checksum | 190.9 µs · 0B · 0a | 109.4 µs · 0B · 0a | 8.703 µs · 0B · 0a | 21.9× | — | 2.759 µs · 0B · 0a | 581.2 µs · 235753B · 18206a | 471.8 µs · 174768B · 682a | 842.1 µs · 155641B · 19402a | 730.6 µs · 163816B · 20409a | — | 305.9 µs · 8977B · 2071a |
| parallel-fanout | 2.41 ms · 30280B · 461a | 2.422 ms · 30280B · 461a | 380.6 µs · 30280B · 461a | 6.33× | — | 260.3 µs · 432B · 10a | 37.16 ms · 10262760B · 1271576a | 29.91 ms · 12562176B · 49071a | 50.58 ms · 10460912B · 1307575a | 43.84 ms · 10461931B · 1307592a | — | 10.49 ms · 1055902B · 262404a |
| permutation-flips | 105.3 µs · 7680B · 128a | 105.3 µs · 7680B · 128a | 15.08 µs · 7680B · 128a | 6.98× | — | 1.876 ns · 0B · 0a | 528.8 µs · 292857B · 9856a | 233.5 µs · 78808B · 451a | 538.6 µs · 122504B · 765a | 482.6 µs · 111976B · 2368a | — | 999 ns · 528B · 13a |
| recursive-fib-20 | 606.6 µs · 0B · 0a | 614.3 µs · 0B · 0a | 47.4 µs · 0B · 0a | 12.8× | 42.74 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.767 ms · 319346B · 28655a | 2.132 ms · 704B · 2a | 2.935 ms · 4680B · 39a | 11.23 ms · 9807912B · 109494a | — | 10.73 ms · 8302683B · 192848a |
| recursive-fib-35 | 824.3 ms · 0B · 0a | 837.3 ms · 0B · 0a | 64.02 ms · 0B · 0a | 12.9× | 58.21 ms · 8B · 1a | 29.12 ms · 0B · 0a | 2.336 s · 312797600B · 39088169a | 2.909 s · 971008B · 3793a | 3.986 s · 375360B · 46373a | 15.44 s · 13378015664B · 149349957a | — | — |
| sieve | 15.69 µs · 1048B · 2a | 15.47 µs · 1048B · 2a | 930.3 ns · 1048B · 2a | 16.9× | 1.032 µs · 8B · 1a | 354.1 ns · 0B · 0a | 134.3 µs · 122504B · 1611a | 50.54 µs · 18415B · 44a | 83.64 µs · 1872B · 25a | 77.69 µs · 5704B · 30a | — | 81.09 µs · 4368B · 795a |
| sort-stress | 392.8 µs · 5136B · 512a | 379 µs · 5136B · 512a | 12.61 µs · 5136B · 512a | 31.1× | — | 5.857 µs · 1024B · 2a | 1.221 ms · 270945B · 19965a | 836 µs · 36568B · 365a | 1.787 ms · 49104B · 3621a | 1.794 ms · 23448B · 2034a | — | 914.4 µs · 17425B · 1706a |
| spectral-norm | 415 µs · 648B · 6a | 342.1 µs · 648B · 6a | 8.243 µs · 648B · 6a | 50.3× | — | 7.054 µs · 576B · 3a | 1.847 ms · 571370B · 54822a | 1.074 ms · 234784B · 925a | 2.409 ms · 275337B · 33729a | 4.596 ms · 2457135B · 52718a | — | 4.17 ms · 2447968B · 74232a |
| string-build | 591.1 µs · 85408B · 4107a | 592.2 µs · 85408B · 4107a | 477 µs · 85408B · 4107a | 1.24× | — | 370.2 µs · 855889B · 5001a | 2.289 ms · 2211271B · 36101a | 2.249 ms · 1078109B · 13859a | 3.131 ms · 1147384B · 26883a | 2.422 ms · 1326244B · 24469a | — | 2.935 ms · 2360479B · 40920a |
| string-compare | 1.018 ms · 21136B · 1284a | 1.019 ms · 21136B · 1284a | 193.5 µs · 21136B · 1284a | 5.26× | — | 57.44 µs · 9632B · 1585a | 1.598 ms · 296281B · 20528a | 1.101 ms · 59712B · 3431a | 2.288 ms · 50744B · 3848a | 1.819 ms · 209521B · 5520a | — | 2.244 ms · 495925B · 31526a |
| struct-tree-walk | 260.9 µs · 768B · 8a | 261.1 µs · 768B · 8a | 105.7 µs · 768B · 8a | 2.47× | — | 1.89 ns · 0B · 0a | 621.6 µs · 458379B · 5114a | 1.338 ms · 818512B · 11253a | 1.066 ms · 558961B · 6149a | 3.304 ms · 2570664B · 34797a | — | 1.193 µs · 600B · 17a |
| tail-ping-pong | 21.89 µs · 0B · 0a | 21.97 µs · 0B · 0a | 464.7 ns · 0B · 0a | 47.1× | — | 891.1 ns · 0B · 0a | 103.5 µs · 106112B · 2001a | 35.84 µs · 21855B · 85a | 108.9 µs · 13984B · 1726a | 115 µs · 14280B · 1731a | — | 554.5 µs · 348832B · 9016a |
| tail-sum | 21.89 µs · 0B · 0a | 21.79 µs · 0B · 0a | 670.9 ns · 0B · 0a | 32.6× | — | 300.9 ns · 0B · 0a | 105.3 µs · 106112B · 2001a | 35.68 µs · 21855B · 85a | 111.1 µs · 13984B · 1726a | 114.6 µs · 14280B · 1731a | — | 82.22 µs · 4608B · 1017a |
| typed-array-sum | 5.863 µs · 0B · 0a | 5.867 µs · 0B · 0a | 283.9 ns · 0B · 0a | 20.7× | 256.9 ns · 8B · 1a | 1.876 ns · 0B · 0a | 43.68 µs · 94208B · 513a | 8.46 µs · 3999B · 15a | 26.64 µs · 2080B · 238a | 16.95 µs · 2496B · 246a | — | — |
| xorshift-i64 | 102.7 µs · 18424B · 2046a | 103 µs · 18424B · 2046a | 1.352 µs · 18424B · 2046a | 76× | — | 360.4 ns · 0B · 0a | 99.97 µs · 107608B · 2188a | — | 970.5 µs · 467522B · 13755a | 390 µs · 199937B · 7772a | — | 100.6 µs · 13545B · 1317a |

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
