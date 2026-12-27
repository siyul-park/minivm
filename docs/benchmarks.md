# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.58 µs · 0B · 0a | 8.592 µs · 0B · 0a | 5.131 µs · 0B · 0a | 1.67× | — | 1.668 µs · 1024B · 128a | 37.43 µs · 96289B · 388a | 17.32 µs · 14376B · 256a | 72.95 µs · 78016B · 770a | 12.19 µs · 5712B · 266a | — | 30.1 µs · 2308B · 276a |
| any-add-fused | 6.059 ms · 0B · 0a | 6.067 ms · 0B · 0a | 144.6 µs · 0B · 0a | 41.9× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.06 ms · 1600939B · 200021a |
| any-add-split | 8.604 ms · 0B · 0a | 6.06 ms · 0B · 0a | 145.1 µs · 0B · 0a | 59.3× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.05 ms · 1600909B · 200021a |
| async-gather | 216.9 µs · 97400B · 429a | 216.2 µs · 97400B · 429a | 219.7 µs · 139752B · 718a | 0.987× | — | 175.9 µs · 3378B · 66a | — | 2.065 ms · 7219453B · 3249a | 1.385 ms · 777240B · 9707a | 422.8 µs · 186106B · 4529a | — | 387.8 µs · 58783B · 2596a |
| binary-trees | 1.707 ms · 768B · 8a | 1.708 ms · 768B · 8a | 584.3 µs · 768B · 8a | 2.92× | — | 238.5 µs · 201936B · 8414a | 3.607 ms · 1468185B · 62877a | 10.1 ms · 6995675B · 92703a | 8.88 ms · 5198698B · 69052a | 25.83 ms · 19457588B · 280714a | — | 26.96 ms · 14926197B · 437692a |
| branch-tree | 1.033 µs · 0B · 0a | 19.04 ns · 0B · 0a | 94.55 ns · 0B · 0a | 10.9× | 624.3 ns · 16B · 1a | 165.3 ns · 0B · 0a | 45.57 µs · 95384B · 660a | 15.25 µs · 2464B · 9a | 26.18 µs · 1992B · 196a | 23.71 µs · 2168B · 203a | — | 20.25 µs · 1640B · 219a |
| channel-pingpong | 475.8 µs · 60600B · 2081a | 474.4 µs · 60600B · 2081a | 636.9 µs · 60600B · 2081a | 0.747× | — | 189.3 µs · 263B · 3a | — | — | — | — | — | 381.7 µs · 34962B · 3117a |
| checked-sum | 5.218 ms · 0B · 0a | 4.852 ms · 0B · 0a | 238.6 µs · 0B · 0a | 21.9× | — | 87.97 µs · 0B · 0a | 14.47 ms · 4090054B · 499991a | — | 30.01 ms · 4780620B · 597520a | 17.16 ms · 3982821B · 497781a | — | 15.53 ms · 1600967B · 200022a |
| closure-counter | 5.329 µs · 64B · 2a | 5.303 µs · 64B · 2a | 911.9 ns · 64B · 2a | 5.84× | — | 40.37 ns · 0B · 0a | 40.5 µs · 92272B · 261a | 12.96 µs · 152B · 3a | 19.45 µs · 1264B · 13a | 80.85 µs · 58312B · 659a | — | 86.42 µs · 35628B · 922a |
| coroutine-gen | 57.57 µs · 240B · 3a | 57.49 µs · 240B · 3a | 9.853 µs · 240B · 3a | 5.84× | — | 42.69 µs · 208B · 7a | — | 331.9 µs · 149936B · 649a | 609.5 µs · 330650B · 6719a | 200.5 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 152.9 µs · 672B · 6a | 155.4 µs · 688B · 6a | 49.77 µs · 672B · 6a | 3.07× | — | 87.66 µs · 400B · 13a | — | 740.9 µs · 299927B · 1300a | 3.01 ms · 1822977B · 27767a | 1.181 ms · 772901B · 14463a | — | — |
| fannkuch | 665.5 µs · 34608B · 1442a | 630 µs · 34608B · 1442a | 171.8 µs · 34608B · 1442a | 3.87× | — | 33.39 µs · 17280B · 720a | 1.922 ms · 456578B · 25621a | 1.568 ms · 443135B · 1460a | 19.6 ms · 14005344B · 164946a | 3.434 ms · 1367678B · 16944a | — | 4.621 ms · 2501417B · 88439a |
| fnv1a64 | 111.3 µs · 16400B · 2049a | 110 µs · 16400B · 2049a | 1.131 µs · 16400B · 2049a | 98.4× | — | 902.3 ns · 0B · 0a | 157.8 µs · 120808B · 3838a | — | 1.443 ms · 649043B · 20522a | 374.8 µs · 162921B · 7429a | — | 149.8 µs · 17282B · 2074a |
| host-call | 78.65 µs · 0B · 0a | 78.93 µs · 0B · 0a | 79.04 µs · 0B · 0a | 0.995× | — | 3.312 µs · 0B · 0a | 175.4 µs · 139264B · 3073a | 128.3 µs · 22536B · 1079a | 748.7 µs · 158048B · 14585a | 104.3 µs · 14920B · 1799a | — | 552.9 µs · 340635B · 9231a |
| i64-wide-fib | 25.93 ms · 2913456B · 364178a | 19.74 ms · 1942304B · 242785a | 679.9 µs · 16B · 1a | 38.1× | — | 239.2 µs · 0B · 0a | 23.57 µs · 90520B · 52a | — | 151.1 ms · 64192792B · 1942302a | 344.2 ms · 253472704B · 4248839a | — | 130 ms · 98686554B · 2138708a |
| indirect-recursive-fib | 1.013 ms · 0B · 0a | 1.015 ms · 0B · 0a | 60.51 µs · 0B · 0a | 16.7× | 100.1 µs · 8B · 1a | 34.81 µs · 0B · 0a | 1.87 ms · 319345B · 28655a | 1.983 ms · 704B · 2a | 2.52 ms · 4680B · 39a | 11.45 ms · 10158182B · 109494a | — | 22.23 ms · 12535872B · 372170a |
| iterative-fib | 957.1 ns · 0B · 0a | 926.6 ns · 0B · 0a | 91.89 ns · 0B · 0a | 10.4× | 83.96 ns · 8B · 1a | 11.83 ns · 0B · 0a | 25.08 µs · 90592B · 61a | 1.164 µs · 160B · 0a | 4.191 µs · 368B · 20a | 5.789 µs · 2448B · 88a | — | 6.118 µs · 944B · 81a |
| mandelbrot | 223.2 µs · 0B · 0a | 183 µs · 0B · 0a | 11.24 µs · 0B · 0a | 19.9× | — | 6.342 µs · 0B · 0a | 908.3 µs · 292345B · 25008a | 491.5 µs · 169408B · 661a | 8.262 ms · 5558645B · 104191a | 1.449 ms · 324978B · 23643a | — | 1.516 ms · 365395B · 22513a |
| map-churn | 2.548 ms · 786608B · 49a | 2.551 ms · 786608B · 49a | 710.7 µs · 786608B · 49a | 3.58× | — | 682.9 µs · 19024B · 5a | — | 11.53 ms · 7213777B · 6563a | 15.16 ms · 2369297B · 176707a | — | — | 48.57 ms · 23233880B · 677427a |
| map-items | 2.479 ms · 163232B · 4228a | 2.47 ms · 163232B · 4228a | 792 µs · 168064B · 4484a | 3.13× | — | 365.5 µs · 57584B · 929a | 6.295 ms · 4080457B · 69972a | — | 100.8 ms · 82246936B · 954372a | 6.741 ms · 3412759B · 134876a | — | 6.788 ms · 1722574B · 138246a |
| map-iter | 1.852 ms · 58320B · 101a | 1.845 ms · 58320B · 101a | 283.3 µs · 58320B · 101a | 6.54× | — | 541.1 µs · 19024B · 5a | — | 12.59 ms · 6177866B · 26325a | 22.49 ms · 13957122B · 201529a | — | — | 5.744 ms · 942204B · 92444a |
| map-ops | 63.17 µs · 12976B · 4a | 63.23 µs · 12976B · 4a | 12.24 µs · 12976B · 4a | 5.16× | — | 11.21 µs · 4904B · 3a | — | 285.7 µs · 114328B · 198a | 375.6 µs · 66728B · 4078a | — | — | 1.072 ms · 478475B · 14853a |
| map-string | 6.606 ms · 174184B · 9244a | 6.615 ms · 174184B · 9244a | 1.942 ms · 399768B · 9993a | 3.4× | — | 1.041 ms · 52632B · 2112a | 7.45 ms · 1463603B · 126292a | 9.301 ms · 967103B · 9917a | 15.53 ms · 590597B · 59508a | 8.637 ms · 1037326B · 80210a | — | 8.957 ms · 1225911B · 91800a |
| mat-mul | 317.5 µs · 6216B · 6a | 315.1 µs · 6216B · 6a | 9.075 µs · 6216B · 6a | 35× | — | 5.693 µs · 6144B · 3a | 1.227 ms · 431714B · 34871a | 668.7 µs · 143168B · 478a | 1.24 ms · 61304B · 537a | 1.435 ms · 90712B · 9350a | — | 903.9 µs · 36613B · 6036a |
| n-body | 503.3 µs · 504B · 14a | 416.4 µs · 504B · 14a | 18.66 µs · 504B · 14a | 27× | — | 7.366 µs · 0B · 0a | 1.376 ms · 386898B · 35892a | 1.22 ms · 258913B · 2002a | 3.192 ms · 658436B · 81545a | 2.371 ms · 382715B · 34975a | — | 1.695 ms · 421219B · 19659a |
| n-queens | 286.6 µs · 120B · 6a | 330.3 µs · 120B · 6a | 32.15 µs · 120B · 6a | 8.91× | — | 5.971 µs · 0B · 0a | 898.6 µs · 234865B · 17784a | 567.1 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.431 ms · 410346B · 5147a | — | 1.979 ms · 766000B · 33371a |
| naive-checksum | 195 µs · 0B · 0a | 110.4 µs · 0B · 0a | 8.728 µs · 0B · 0a | 22.3× | — | 2.759 µs · 0B · 0a | 575.8 µs · 235753B · 18206a | 483.8 µs · 174768B · 682a | 837.8 µs · 155640B · 19402a | 733.2 µs · 163817B · 20409a | — | 304.2 µs · 8976B · 2071a |
| parallel-fanout | 2.407 ms · 30336B · 461a | 2.439 ms · 30280B · 461a | 374.8 µs · 30280B · 461a | 6.42× | — | 264.6 µs · 432B · 10a | 38.14 ms · 10262768B · 1271576a | 30.09 ms · 12562176B · 49071a | 51.89 ms · 10460917B · 1307575a | 43.58 ms · 10461947B · 1307592a | — | 9.499 ms · 1055905B · 262404a |
| permutation-flips | 106.2 µs · 7680B · 128a | 106.4 µs · 7680B · 128a | 15.39 µs · 7680B · 128a | 6.9× | — | 1.876 ns · 0B · 0a | 537.3 µs · 292857B · 9856a | 235.4 µs · 78808B · 451a | 539.2 µs · 122504B · 765a | 488.9 µs · 111976B · 2368a | — | 1.01 µs · 528B · 13a |
| recursive-fib-20 | 630.4 µs · 0B · 0a | 625 µs · 0B · 0a | 47.2 µs · 0B · 0a | 13.4× | 42.75 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.788 ms · 319345B · 28655a | 2.123 ms · 704B · 2a | 2.975 ms · 4680B · 39a | 11.53 ms · 9807910B · 109494a | — | 10.88 ms · 8302668B · 192848a |
| recursive-fib-35 | 838.5 ms · 0B · 0a | 846.6 ms · 0B · 0a | 63.84 ms · 0B · 0a | 13.1× | 58.23 ms · 8B · 1a | 29.06 ms · 0B · 0a | 2.352 s · 312797216B · 39088167a | 2.896 s · 971008B · 3793a | 4.015 s · 375360B · 46373a | 15.79 s · 13378013520B · 149349926a | — | — |
| sieve | 15.45 µs · 1048B · 2a | 15.53 µs · 1048B · 2a | 980 ns · 1048B · 2a | 15.8× | 1.038 µs · 8B · 1a | 353.4 ns · 0B · 0a | 141.2 µs · 122504B · 1611a | 51.58 µs · 18416B · 44a | 84.58 µs · 1872B · 25a | 77.91 µs · 5704B · 30a | — | 80.49 µs · 4368B · 795a |
| sort-stress | 394.2 µs · 5136B · 512a | 376.3 µs · 5136B · 512a | 12.66 µs · 5136B · 512a | 31.1× | — | 5.901 µs · 1024B · 2a | 1.223 ms · 270945B · 19965a | 838.3 µs · 36568B · 365a | 1.776 ms · 49104B · 3621a | 1.804 ms · 23448B · 2034a | — | 909.2 µs · 17427B · 1706a |
| spectral-norm | 435.3 µs · 648B · 6a | 453.8 µs · 648B · 6a | 8.786 µs · 648B · 6a | 49.5× | — | 7.064 µs · 576B · 3a | 1.829 ms · 571371B · 54822a | 1.085 ms · 234784B · 925a | 2.384 ms · 275337B · 33729a | 4.679 ms · 2457135B · 52718a | — | 4.146 ms · 2447968B · 74232a |
| string-build | 597.7 µs · 85408B · 4107a | 582.2 µs · 85408B · 4107a | 509.9 µs · 85408B · 4107a | 1.17× | — | 406.6 µs · 855888B · 5001a | 2.35 ms · 2211272B · 36101a | 2.334 ms · 1078109B · 13859a | 3.159 ms · 1147385B · 26883a | 2.489 ms · 1326242B · 24469a | — | 3.016 ms · 2360471B · 40920a |
| string-compare | 1.001 ms · 21136B · 1284a | 997 µs · 21136B · 1284a | 193.3 µs · 21136B · 1284a | 5.18× | — | 56.87 µs · 9632B · 1585a | 1.611 ms · 296281B · 20528a | 1.103 ms · 59712B · 3431a | 2.296 ms · 50744B · 3848a | 1.792 ms · 209521B · 5520a | — | 2.26 ms · 495925B · 31526a |
| struct-tree-walk | 259.9 µs · 768B · 8a | 261.4 µs · 768B · 8a | 105 µs · 768B · 8a | 2.48× | — | 1.874 ns · 0B · 0a | 644.1 µs · 458379B · 5114a | 1.349 ms · 818513B · 11253a | 1.078 ms · 558961B · 6149a | 3.338 ms · 2570661B · 34797a | — | 1.178 µs · 600B · 17a |
| tail-ping-pong | 21.76 µs · 0B · 0a | 21.87 µs · 0B · 0a | 465.7 ns · 0B · 0a | 46.7× | — | 891.2 ns · 0B · 0a | 107.7 µs · 106112B · 2001a | 36.99 µs · 21856B · 85a | 107.7 µs · 13984B · 1726a | 112.9 µs · 14280B · 1731a | — | 544.7 µs · 348830B · 9016a |
| tail-sum | 21.84 µs · 0B · 0a | 21.8 µs · 0B · 0a | 667.9 ns · 0B · 0a | 32.7× | — | 301.5 ns · 0B · 0a | 108.6 µs · 106112B · 2001a | 36.64 µs · 21856B · 85a | 107 µs · 13984B · 1726a | 113.7 µs · 14280B · 1731a | — | 81.89 µs · 4608B · 1017a |
| typed-array-sum | 5.869 µs · 0B · 0a | 5.894 µs · 0B · 0a | 296.8 ns · 0B · 0a | 19.8× | 264.1 ns · 8B · 1a | 1.878 ns · 0B · 0a | 44.68 µs · 94208B · 513a | 8.529 µs · 3999B · 15a | 26.64 µs · 2080B · 238a | 16.77 µs · 2496B · 246a | — | — |
| xorshift-i64 | 102.3 µs · 18424B · 2046a | 102 µs · 18424B · 2046a | 1.424 µs · 18424B · 2046a | 71.8× | — | 360.1 ns · 0B · 0a | 102.5 µs · 107608B · 2188a | — | 948.8 µs · 467522B · 13755a | 387 µs · 199937B · 7772a | — | 99.61 µs · 13545B · 1317a |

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
