# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.625 µs · 0B · 0a | 8.586 µs · 0B · 0a | 5.123 µs · 0B · 0a | 1.68× | — | 1.669 µs · 1024B · 128a | 33.46 µs · 96289B · 388a | 16.46 µs · 14376B · 256a | 67.93 µs · 78016B · 770a | 12 µs · 5712B · 266a | — | 30.84 µs · 2308B · 276a |
| any-add-fused | 6.058 ms · 0B · 0a | 6.052 ms · 0B · 0a | 144.3 µs · 0B · 0a | 42× | — | 43.1 µs · 0B · 0a | — | — | — | — | — | 14.22 ms · 1600930B · 200021a |
| any-add-split | 8.618 ms · 0B · 0a | 6.069 ms · 0B · 0a | 144.8 µs · 0B · 0a | 59.5× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.21 ms · 1600942B · 200021a |
| async-gather | 210.7 µs · 97400B · 429a | 207.4 µs · 97400B · 429a | 216.2 µs · 152104B · 1292a | 0.974× | — | 176 µs · 3381B · 66a | — | 1.802 ms · 7219454B · 3249a | 1.343 ms · 777238B · 9707a | 413.2 µs · 186106B · 4529a | — | 371 µs · 58783B · 2596a |
| binary-trees | 1.707 ms · 768B · 8a | 1.714 ms · 768B · 8a | 577.7 µs · 768B · 8a | 2.95× | — | 235.7 µs · 201936B · 8414a | 3.53 ms · 1468187B · 62877a | 9.905 ms · 6995674B · 92703a | 8.619 ms · 5198698B · 69052a | 24.68 ms · 19457575B · 280714a | — | 28.58 ms · 14926200B · 437692a |
| branch-tree | 1.169 µs · 0B · 0a | 22.04 ns · 0B · 0a | 95.28 ns · 0B · 0a | 12.3× | 622.4 ns · 16B · 1a | 164.7 ns · 0B · 0a | 42.22 µs · 95384B · 660a | 15.11 µs · 2464B · 9a | 26.39 µs · 1992B · 196a | 23.7 µs · 2168B · 203a | — | 20.39 µs · 1640B · 219a |
| channel-pingpong | 481.4 µs · 60600B · 2081a | 484 µs · 60600B · 2081a | 667.1 µs · 60600B · 2081a | 0.722× | — | 185.3 µs · 261B · 3a | — | — | — | — | — | 386.8 µs · 34961B · 3117a |
| checked-sum | 5.202 ms · 0B · 0a | 4.829 ms · 0B · 0a | 238.7 µs · 0B · 0a | 21.8× | — | 87.94 µs · 0B · 0a | 14.85 ms · 4090058B · 499991a | — | 31.07 ms · 4780620B · 597520a | 17.28 ms · 3982816B · 497781a | — | 15.58 ms · 1600977B · 200022a |
| closure-counter | 5.353 µs · 64B · 2a | 5.295 µs · 64B · 2a | 904.2 ns · 64B · 2a | 5.92× | — | 40.37 ns · 0B · 0a | 37.21 µs · 92272B · 261a | 12.96 µs · 151B · 3a | 19.21 µs · 1264B · 13a | 76.45 µs · 58312B · 659a | — | 89.5 µs · 35628B · 922a |
| coroutine-gen | 57.48 µs · 240B · 3a | 57.45 µs · 240B · 3a | 9.817 µs · 240B · 3a | 5.86× | — | 42.95 µs · 208B · 7a | — | 322.6 µs · 149936B · 649a | 598.7 µs · 330649B · 6719a | 198.7 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 152.2 µs · 672B · 6a | 154.8 µs · 688B · 6a | 49.6 µs · 672B · 6a | 3.07× | — | 87.67 µs · 400B · 13a | — | 739.5 µs · 299927B · 1300a | 2.884 ms · 1822977B · 27767a | 1.139 ms · 772901B · 14463a | — | — |
| fannkuch | 667.1 µs · 34608B · 1442a | 628.9 µs · 34608B · 1442a | 174.5 µs · 34608B · 1442a | 3.82× | — | 32.5 µs · 17280B · 720a | 1.94 ms · 456579B · 25621a | 1.54 ms · 443135B · 1460a | 18.53 ms · 14005332B · 164946a | 3.348 ms · 1367678B · 16944a | — | 4.697 ms · 2501409B · 88439a |
| fnv1a64 | 113.5 µs · 16400B · 2049a | 112.5 µs · 16400B · 2049a | 1.139 µs · 16400B · 2049a | 99.6× | — | 902.2 ns · 0B · 0a | 154.4 µs · 120808B · 3838a | — | 1.497 ms · 649043B · 20522a | 370.3 µs · 162921B · 7429a | — | 150 µs · 17282B · 2074a |
| host-call | 78.59 µs · 0B · 0a | 78.69 µs · 0B · 0a | 78.97 µs · 0B · 0a | 0.995× | — | 3.312 µs · 0B · 0a | 168.4 µs · 139264B · 3073a | 129.7 µs · 22536B · 1079a | 760.6 µs · 158048B · 14585a | 104.7 µs · 14920B · 1799a | — | 584.9 µs · 340634B · 9231a |
| i64-wide-fib | 26.61 ms · 2913456B · 364178a | 20.02 ms · 1942304B · 242785a | 679.4 µs · 16B · 1a | 39.2× | — | 239.1 µs · 0B · 0a | 21.8 µs · 90520B · 52a | — | 145.9 ms · 64192768B · 1942302a | 332.9 ms · 253472800B · 4248840a | — | 133.8 ms · 98686565B · 2138708a |
| indirect-recursive-fib | 1.014 ms · 0B · 0a | 1.014 ms · 0B · 0a | 60.48 µs · 0B · 0a | 16.8× | 99.08 µs · 8B · 1a | 35.11 µs · 0B · 0a | 1.896 ms · 319346B · 28655a | 1.984 ms · 704B · 2a | 2.521 ms · 4680B · 39a | 11.04 ms · 10158184B · 109494a | — | 23.58 ms · 12535922B · 372170a |
| iterative-fib | 954.1 ns · 0B · 0a | 925.8 ns · 0B · 0a | 94.89 ns · 0B · 0a | 10.1× | 85.12 ns · 8B · 1a | 11.82 ns · 0B · 0a | 23.11 µs · 90592B · 61a | 1.157 µs · 160B · 0a | 4.243 µs · 368B · 20a | 5.669 µs · 2448B · 88a | — | 6.12 µs · 944B · 81a |
| mandelbrot | 223.3 µs · 0B · 0a | 183.5 µs · 0B · 0a | 11.24 µs · 0B · 0a | 19.9× | — | 6.319 µs · 0B · 0a | 885.7 µs · 292345B · 25008a | 477.1 µs · 169407B · 661a | 7.779 ms · 5558653B · 104191a | 1.459 ms · 324978B · 23643a | — | 1.523 ms · 365395B · 22513a |
| map-churn | 2.449 ms · 786608B · 49a | 2.434 ms · 786608B · 49a | 644.1 µs · 786608B · 49a | 3.8× | — | 678 µs · 19024B · 5a | — | 11.56 ms · 7213779B · 6563a | 15.17 ms · 2369293B · 176707a | — | — | 50.7 ms · 23233864B · 677427a |
| map-items | 2.468 ms · 163232B · 4228a | 2.477 ms · 163232B · 4228a | 786.7 µs · 168064B · 4484a | 3.14× | — | 349.9 µs · 57584B · 929a | 5.888 ms · 4080456B · 69972a | — | 93.95 ms · 82246912B · 954372a | 6.493 ms · 3412777B · 134876a | — | 6.825 ms · 1722581B · 138246a |
| map-iter | 1.835 ms · 58320B · 101a | 1.829 ms · 58320B · 101a | 275.8 µs · 58320B · 101a | 6.65× | — | 536 µs · 19024B · 5a | — | 12.2 ms · 6177873B · 26325a | 21.48 ms · 13957119B · 201529a | — | — | 5.791 ms · 942203B · 92444a |
| map-ops | 62.53 µs · 12976B · 4a | 62.71 µs · 12976B · 4a | 11.43 µs · 12976B · 4a | 5.47× | — | 10.69 µs · 4904B · 3a | — | 274.7 µs · 114328B · 198a | 377.8 µs · 66728B · 4078a | — | — | 1.067 ms · 478475B · 14853a |
| map-string | 6.604 ms · 174184B · 9244a | 6.605 ms · 174184B · 9244a | 1.967 ms · 790456B · 14881a | 3.36× | — | 1.035 ms · 52632B · 2112a | 7.673 ms · 1463603B · 126292a | 9.203 ms · 967133B · 9917a | 15.63 ms · 590602B · 59508a | 8.565 ms · 1037318B · 80210a | — | 8.907 ms · 1225908B · 91799a |
| mat-mul | 316.5 µs · 6216B · 6a | 315.5 µs · 6216B · 6a | 8.417 µs · 6216B · 6a | 37.6× | — | 5.213 µs · 6144B · 3a | 1.221 ms · 431714B · 34871a | 659.5 µs · 143168B · 478a | 1.223 ms · 61304B · 537a | 1.44 ms · 90712B · 9350a | — | 904.3 µs · 36612B · 6036a |
| n-body | 502.6 µs · 504B · 14a | 413.3 µs · 504B · 14a | 18.43 µs · 504B · 14a | 27.3× | — | 7.367 µs · 0B · 0a | 1.397 ms · 386898B · 35892a | 1.2 ms · 258913B · 2002a | 3.26 ms · 658437B · 81545a | 2.403 ms · 382714B · 34975a | — | 1.702 ms · 421215B · 19659a |
| n-queens | 286.2 µs · 120B · 6a | 329.4 µs · 120B · 6a | 32.13 µs · 120B · 6a | 8.91× | — | 5.97 µs · 0B · 0a | 901.7 µs · 234865B · 17784a | 564.4 µs · 14424B · 63a | 1.097 ms · 7424B · 35a | 1.437 ms · 410346B · 5147a | — | 1.984 ms · 765997B · 33371a |
| naive-checksum | 195.5 µs · 0B · 0a | 109.9 µs · 0B · 0a | 8.691 µs · 0B · 0a | 22.5× | — | 2.757 µs · 0B · 0a | 572.3 µs · 235753B · 18206a | 479.5 µs · 174768B · 682a | 862.3 µs · 155641B · 19402a | 754.7 µs · 163817B · 20409a | — | 304.4 µs · 8977B · 2071a |
| parallel-fanout | 2.358 ms · 30336B · 461a | 2.349 ms · 30280B · 461a | 368.4 µs · 30224B · 459a | 6.4× | — | 257.2 µs · 432B · 10a | 38.4 ms · 10262776B · 1271576a | 29.24 ms · 12562176B · 49071a | 52.98 ms · 10460901B · 1307575a | 45.01 ms · 10461942B · 1307592a | — | 9.742 ms · 1055892B · 262404a |
| permutation-flips | 106.1 µs · 7680B · 128a | 106.6 µs · 7680B · 128a | 15.12 µs · 7680B · 128a | 7.02× | — | 1.876 ns · 0B · 0a | 512 µs · 292857B · 9856a | 228.5 µs · 78808B · 451a | 532.4 µs · 122504B · 765a | 485.1 µs · 111976B · 2368a | — | 1.04 µs · 528B · 13a |
| recursive-fib-20 | 614.4 µs · 0B · 0a | 623.9 µs · 0B · 0a | 47.2 µs · 0B · 0a | 13× | 42.71 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.787 ms · 319345B · 28655a | 2.122 ms · 704B · 2a | 2.946 ms · 4680B · 39a | 10.79 ms · 9807910B · 109494a | — | 11.37 ms · 8302678B · 192848a |
| recursive-fib-35 | 836.9 ms · 0B · 0a | 849.4 ms · 0B · 0a | 63.97 ms · 0B · 0a | 13.1× | 58.19 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.417 s · 312797328B · 39088167a | 2.922 s · 971008B · 3793a | 4.014 s · 375360B · 46373a | 14.87 s · 13378011184B · 149349888a | — | — |
| sieve | 15.47 µs · 1048B · 2a | 15.42 µs · 1048B · 2a | 909.6 ns · 1048B · 2a | 17× | 1.015 µs · 8B · 1a | 352.8 ns · 0B · 0a | 129.9 µs · 122504B · 1611a | 50.34 µs · 18416B · 44a | 84.17 µs · 1872B · 25a | 77.02 µs · 5704B · 30a | — | 80.36 µs · 4368B · 795a |
| sort-stress | 392.8 µs · 5136B · 512a | 374.9 µs · 5136B · 512a | 12.59 µs · 5136B · 512a | 31.2× | — | 5.82 µs · 1024B · 2a | 1.238 ms · 270945B · 19965a | 836.2 µs · 36568B · 365a | 1.774 ms · 49104B · 3621a | 1.805 ms · 23448B · 2034a | — | 908.8 µs · 17426B · 1706a |
| spectral-norm | 435.3 µs · 648B · 6a | 452.8 µs · 648B · 6a | 8.702 µs · 648B · 6a | 50× | — | 7.042 µs · 576B · 3a | 1.859 ms · 571371B · 54822a | 1.072 ms · 234784B · 925a | 2.441 ms · 275338B · 33729a | 4.551 ms · 2457136B · 52718a | — | 4.204 ms · 2447973B · 74232a |
| string-build | 602.6 µs · 85408B · 4107a | 594.1 µs · 85408B · 4107a | 515.3 µs · 85408B · 4107a | 1.17× | — | 331.4 µs · 855889B · 5001a | 2.187 ms · 2211271B · 36101a | 2.228 ms · 1078109B · 13859a | 3.06 ms · 1147382B · 26883a | 2.362 ms · 1326243B · 24469a | — | 2.905 ms · 2360482B · 40920a |
| string-compare | 997.5 µs · 21136B · 1284a | 993 µs · 21136B · 1284a | 193.4 µs · 21136B · 1284a | 5.16× | — | 57.74 µs · 9632B · 1585a | 1.619 ms · 296281B · 20528a | 1.099 ms · 59712B · 3431a | 2.302 ms · 50744B · 3848a | 1.798 ms · 209521B · 5520a | — | 2.278 ms · 495930B · 31526a |
| struct-tree-walk | 260.3 µs · 768B · 8a | 259.6 µs · 768B · 8a | 105.1 µs · 768B · 8a | 2.48× | — | 1.875 ns · 0B · 0a | 617.8 µs · 458378B · 5114a | 1.292 ms · 818512B · 11253a | 1.055 ms · 558962B · 6149a | 3.179 ms · 2570663B · 34797a | — | 1.234 µs · 600B · 17a |
| tail-ping-pong | 21.82 µs · 0B · 0a | 21.89 µs · 0B · 0a | 466.1 ns · 0B · 0a | 46.8× | — | 891.4 ns · 0B · 0a | 102.3 µs · 106112B · 2001a | 35.31 µs · 21856B · 85a | 109.9 µs · 13984B · 1726a | 115.1 µs · 14280B · 1731a | — | 559.4 µs · 348830B · 9016a |
| tail-sum | 21.88 µs · 0B · 0a | 21.75 µs · 0B · 0a | 672 ns · 0B · 0a | 32.6× | — | 301.6 ns · 0B · 0a | 101.4 µs · 106112B · 2001a | 35.23 µs · 21856B · 85a | 109.3 µs · 13984B · 1726a | 114.4 µs · 14280B · 1731a | — | 81.77 µs · 4608B · 1017a |
| typed-array-sum | 5.884 µs · 0B · 0a | 5.889 µs · 0B · 0a | 281.1 ns · 0B · 0a | 20.9× | 264.3 ns · 8B · 1a | 1.878 ns · 0B · 0a | 40.82 µs · 94208B · 513a | 8.236 µs · 4000B · 15a | 26.52 µs · 2080B · 238a | 16.87 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.1 µs · 18424B · 2046a | 104.7 µs · 18424B · 2046a | 1.272 µs · 18424B · 2046a | 81.8× | — | 361 ns · 0B · 0a | 96.33 µs · 107608B · 2188a | — | 940 µs · 467522B · 13755a | 385.6 µs · 199937B · 7772a | — | 99.81 µs · 13545B · 1317a |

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
