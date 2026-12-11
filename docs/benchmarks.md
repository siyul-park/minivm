# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.637 µs · 0B · 0a | 8.655 µs · 0B · 0a | 5.327 µs · 0B · 0a | 1.62× | — | 2.279 µs · 1024B · 128a | 38.94 µs · 96288B · 388a | 20.31 µs · 14376B · 256a | 83.95 µs · 78016B · 770a | 15.04 µs · 5712B · 266a | — | 31.03 µs · 2308B · 276a |
| any-add-fused | 5.939 ms · 0B · 0a | 5.925 ms · 0B · 0a | 145.3 µs · 0B · 0a | 40.9× | — | 42.86 µs · 0B · 0a | — | — | — | — | — | 14.8 ms · 1600964B · 200021a |
| any-add-split | 8.336 ms · 0B · 0a | 5.916 ms · 0B · 0a | 146 µs · 0B · 0a | 57.1× | — | 42.87 µs · 0B · 0a | — | — | — | — | — | 14.76 ms · 1600954B · 200021a |
| async-gather | 231.1 µs · 107608B · 1132a | 223.7 µs · 107608B · 1132a | 226.7 µs · 189336B · 2105a | 1.02× | — | 191 µs · 3382B · 66a | — | 1.997 ms · 7219453B · 3249a | 1.459 ms · 777239B · 9707a | 441.3 µs · 186105B · 4529a | — | 373.2 µs · 60319B · 2660a |
| binary-trees | 1.766 ms · 768B · 8a | 1.765 ms · 768B · 8a | 616 µs · 768B · 8a | 2.87× | — | 308.3 µs · 201936B · 8414a | 3.95 ms · 1468185B · 62877a | 10.66 ms · 6995685B · 92703a | 9.277 ms · 5198706B · 69052a | 28.11 ms · 19457588B · 280714a | — | 29.16 ms · 15128172B · 446106a |
| branch-tree | 1.006 µs · 0B · 0a | 24.25 ns · 0B · 0a | 109.8 ns · 0B · 0a | 9.16× | 630.7 ns · 16B · 1a | 160.8 ns · 0B · 0a | 48.19 µs · 95384B · 660a | 15.33 µs · 2464B · 9a | 26.56 µs · 1992B · 196a | 24.4 µs · 2168B · 203a | — | 20.74 µs · 1640B · 219a |
| channel-pingpong | 544.8 µs · 133832B · 5156a | 544 µs · 133832B · 5156a | 568.8 µs · 133832B · 5156a | 0.958× | — | 189.4 µs · 260B · 3a | — | — | — | — | — | 396.8 µs · 34964B · 3117a |
| checked-sum | 5.357 ms · 0B · 0a | 4.962 ms · 0B · 0a | 239.4 µs · 0B · 0a | 22.4× | — | 88.09 µs · 0B · 0a | 15.87 ms · 4090060B · 499991a | — | 31.24 ms · 4780617B · 597520a | 17.99 ms · 3982816B · 497781a | — | 16.37 ms · 1600918B · 200021a |
| closure-counter | 5.238 µs · 64B · 2a | 5.245 µs · 64B · 2a | 935.3 ns · 64B · 2a | 5.6× | — | 40.19 ns · 0B · 0a | 41.88 µs · 92272B · 261a | 13.43 µs · 151B · 3a | 19.4 µs · 1264B · 13a | 84.1 µs · 58312B · 659a | — | 89.74 µs · 35629B · 922a |
| coroutine-gen | 56.16 µs · 240B · 3a | 56.31 µs · 240B · 3a | 9.604 µs · 240B · 3a | 5.85× | — | 43.02 µs · 208B · 7a | — | 329 µs · 149935B · 649a | 618.1 µs · 330649B · 6719a | 206.4 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150.4 µs · 672B · 6a | 152.7 µs · 688B · 6a | 48.66 µs · 672B · 6a | 3.09× | — | 90.42 µs · 400B · 13a | — | 759.9 µs · 299928B · 1300a | 3.147 ms · 1822980B · 27767a | 1.263 ms · 772900B · 14463a | — | — |
| fannkuch | 677.5 µs · 34608B · 1442a | 643.2 µs · 34608B · 1442a | 184 µs · 34608B · 1442a | 3.68× | — | 36.51 µs · 17280B · 720a | 2.08 ms · 456580B · 25621a | 1.573 ms · 443137B · 1460a | 20.18 ms · 14005353B · 164946a | 3.49 ms · 1367677B · 16944a | — | 4.762 ms · 2501440B · 88439a |
| fnv1a64 | 114.3 µs · 16400B · 2049a | 113.8 µs · 16400B · 2049a | 1.145 µs · 16400B · 2049a | 99.8× | — | 904 ns · 0B · 0a | 166.9 µs · 120808B · 3838a | — | 1.548 ms · 608276B · 18475a | 408.4 µs · 162921B · 7429a | — | 157.5 µs · 17282B · 2074a |
| host-call | 78.09 µs · 0B · 0a | 78.22 µs · 0B · 0a | 78.21 µs · 0B · 0a | 0.999× | — | 3.317 µs · 0B · 0a | 184.6 µs · 139264B · 3073a | 129.8 µs · 22536B · 1079a | 796.4 µs · 158048B · 14585a | 106.8 µs · 14920B · 1799a | — | 568 µs · 340637B · 9231a |
| i64-wide-fib | 26.64 ms · 2913440B · 364178a | 20.13 ms · 1942304B · 242785a | 680.5 µs · 16B · 1a | 39.2× | — | 239.2 µs · 0B · 0a | 23.65 µs · 90520B · 52a | — | 164.6 ms · 64193312B · 1942305a | 361 ms · 253472864B · 4248841a | — | 131.5 ms · 98686560B · 2138708a |
| indirect-recursive-fib | 1.012 ms · 0B · 0a | 1.015 ms · 0B · 0a | 60.6 µs · 0B · 0a | 16.7× | 99.08 µs · 8B · 1a | 35.31 µs · 0B · 0a | 2.083 ms · 319346B · 28655a | 2.04 ms · 704B · 2a | 2.542 ms · 4680B · 39a | 11.88 ms · 10158189B · 109494a | — | 24.06 ms · 13061304B · 394061a |
| iterative-fib | 939.8 ns · 0B · 0a | 924.4 ns · 0B · 0a | 104.1 ns · 0B · 0a | 9.03× | 85.69 ns · 8B · 1a | 11.91 ns · 0B · 0a | 25.06 µs · 90592B · 61a | 1.221 µs · 160B · 0a | 4.249 µs · 368B · 20a | 6.364 µs · 2448B · 88a | — | 6.211 µs · 944B · 81a |
| mandelbrot | 235.7 µs · 0B · 0a | 196.9 µs · 0B · 0a | 11.3 µs · 0B · 0a | 20.9× | — | 6.332 µs · 0B · 0a | 982.3 µs · 292345B · 25008a | 498.1 µs · 169408B · 661a | 8.752 ms · 5558652B · 104191a | 1.533 ms · 324978B · 23643a | — | 1.544 ms · 365402B · 22513a |
| map-churn | 2.6 ms · 786608B · 49a | 2.623 ms · 786608B · 49a | 708.5 µs · 786608B · 49a | 3.67× | — | 694.4 µs · 19024B · 5a | — | 11.65 ms · 7213780B · 6563a | 15.71 ms · 2369296B · 176707a | — | — | 52.23 ms · 24395112B · 725811a |
| map-items | 2.483 ms · 163232B · 4228a | 2.485 ms · 163232B · 4228a | 846.2 µs · 169984B · 4580a | 2.93× | — | 359.4 µs · 57584B · 929a | 6.694 ms · 4080458B · 69972a | — | 105.4 ms · 82247000B · 954372a | 7.607 ms · 3412809B · 134876a | — | 7.363 ms · 1747172B · 139270a |
| map-iter | 1.831 ms · 58320B · 101a | 1.831 ms · 58320B · 101a | 285.5 µs · 58320B · 101a | 6.41× | — | 541.3 µs · 19024B · 5a | — | 12.74 ms · 6177861B · 26325a | 23.47 ms · 13957109B · 201529a | — | — | 5.964 ms · 972942B · 93724a |
| map-ops | 64.51 µs · 12976B · 4a | 64.47 µs · 12976B · 4a | 12.4 µs · 12976B · 4a | 5.2× | — | 11.43 µs · 4904B · 3a | — | 283.9 µs · 114328B · 198a | 385 µs · 66728B · 4078a | — | — | 1.112 ms · 501522B · 15813a |
| map-string | 6.673 ms · 174184B · 9244a | 6.706 ms · 174184B · 9244a | 1.986 ms · 493240B · 10596a | 3.36× | — | 1.122 ms · 52632B · 2112a | 8.257 ms · 1463603B · 126292a | 9.566 ms · 967126B · 9917a | 16.42 ms · 590605B · 59508a | 8.882 ms · 1037313B · 80210a | — | 9.449 ms · 1281201B · 94103a |
| mat-mul | 331.1 µs · 6216B · 6a | 326.4 µs · 6216B · 6a | 9.04 µs · 6216B · 6a | 36.6× | — | 5.738 µs · 6144B · 3a | 1.388 ms · 431714B · 34871a | 683.3 µs · 143168B · 478a | 1.227 ms · 61304B · 537a | 1.478 ms · 90712B · 9350a | — | 932.8 µs · 36612B · 6036a |
| n-body | 515.7 µs · 504B · 14a | 430.2 µs · 504B · 14a | 18.69 µs · 504B · 14a | 27.6× | — | 7.371 µs · 0B · 0a | 1.529 ms · 386899B · 35892a | 1.235 ms · 258913B · 2002a | 3.337 ms · 658435B · 81545a | 2.454 ms · 382714B · 34975a | — | 1.776 ms · 445465B · 20669a |
| n-queens | 287.5 µs · 120B · 6a | 333.6 µs · 120B · 6a | 31.27 µs · 120B · 6a | 9.19× | — | 6.024 µs · 0B · 0a | 964.8 µs · 234865B · 17784a | 575.2 µs · 14423B · 63a | 1.103 ms · 7424B · 35a | 1.462 ms · 410346B · 5147a | — | 2.046 ms · 765998B · 33371a |
| naive-checksum | 195.3 µs · 0B · 0a | 111.8 µs · 0B · 0a | 8.726 µs · 0B · 0a | 22.4× | — | 2.763 µs · 0B · 0a | 624 µs · 235753B · 18206a | 490.8 µs · 174768B · 682a | 891.5 µs · 155641B · 19402a | 805.7 µs · 163817B · 20409a | — | 314 µs · 8977B · 2071a |
| parallel-fanout | 2.436 ms · 29608B · 476a | 2.423 ms · 29608B · 476a | 375.5 µs · 29608B · 476a | 6.49× | — | 258.8 µs · 432B · 10a | 41.39 ms · 10262778B · 1271576a | 30.44 ms · 12562176B · 49071a | 54.9 ms · 10460917B · 1307575a | 47.75 ms · 10461931B · 1307592a | — | 10.35 ms · 1056067B · 262412a |
| permutation-flips | 106.9 µs · 7680B · 128a | 107.4 µs · 7680B · 128a | 16 µs · 7680B · 128a | 6.68× | — | 1.878 ns · 0B · 0a | 577.3 µs · 292857B · 9856a | 239.3 µs · 78808B · 451a | 538.5 µs · 122504B · 765a | 505 µs · 111976B · 2368a | — | 1.031 µs · 528B · 13a |
| recursive-fib-20 | 617.4 µs · 0B · 0a | 621.8 µs · 0B · 0a | 47.19 µs · 0B · 0a | 13.1× | 42.81 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.948 ms · 319345B · 28655a | 2.214 ms · 704B · 2a | 2.972 ms · 4680B · 39a | 12.13 ms · 9807907B · 109494a | — | 10.57 ms · 8302658B · 192847a |
| recursive-fib-35 | 837.3 ms · 0B · 0a | 848.2 ms · 0B · 0a | 63.96 ms · 0B · 0a | 13.1× | 58.32 ms · 8B · 1a | 29.05 ms · 0B · 0a | 2.61 s · 312797536B · 39088167a | 2.972 s · 971008B · 3793a | 4.044 s · 375360B · 46373a | 16.34 s · 13378018208B · 149349975a | — | — |
| sieve | 15.71 µs · 1048B · 2a | 15.77 µs · 1048B · 2a | 990.1 ns · 1048B · 2a | 15.9× | 1.024 µs · 8B · 1a | 351.4 ns · 0B · 0a | 146 µs · 122504B · 1611a | 51.68 µs · 18416B · 44a | 84.31 µs · 1872B · 25a | 78.17 µs · 5704B · 30a | — | 82.51 µs · 4368B · 795a |
| sort-stress | 397.8 µs · 5136B · 512a | 384.2 µs · 5136B · 512a | 12.83 µs · 5136B · 512a | 31× | — | 5.896 µs · 1024B · 2a | 1.311 ms · 270945B · 19965a | 866.1 µs · 36568B · 365a | 1.834 ms · 49104B · 3621a | 1.79 ms · 23448B · 2034a | — | 931.8 µs · 17473B · 1708a |
| spectral-norm | 431.4 µs · 648B · 6a | 357 µs · 648B · 6a | 8.313 µs · 648B · 6a | 51.9× | — | 7.098 µs · 576B · 3a | 2.115 ms · 571371B · 54822a | 1.095 ms · 234785B · 925a | 2.493 ms · 275337B · 33729a | 4.88 ms · 2457137B · 52718a | — | 4.367 ms · 2448016B · 74233a |
| string-build | 631.7 µs · 85408B · 4107a | 618.5 µs · 85408B · 4107a | 524.3 µs · 85408B · 4107a | 1.2× | — | 410.8 µs · 855888B · 5001a | 2.512 ms · 2211271B · 36101a | 2.339 ms · 1078111B · 13859a | 3.253 ms · 1147385B · 26883a | 2.632 ms · 1326243B · 24469a | — | 3.238 ms · 2372783B · 41432a |
| string-compare | 1.031 ms · 21136B · 1284a | 1.027 ms · 21136B · 1284a | 206.5 µs · 21136B · 1284a | 4.99× | — | 64.25 µs · 9632B · 1585a | 1.692 ms · 296283B · 20528a | 1.143 ms · 59711B · 3431a | 2.338 ms · 50744B · 3848a | 1.832 ms · 209521B · 5520a | — | 2.385 ms · 503610B · 31846a |
| struct-tree-walk | 263.7 µs · 768B · 8a | 264.3 µs · 768B · 8a | 111.4 µs · 768B · 8a | 2.37× | — | 1.879 ns · 0B · 0a | 671.3 µs · 458378B · 5114a | 1.385 ms · 818512B · 11253a | 1.093 ms · 558962B · 6149a | 3.542 ms · 2570660B · 34797a | — | 1.2 µs · 600B · 17a |
| tail-ping-pong | 22.06 µs · 0B · 0a | 22.25 µs · 0B · 0a | 469.5 ns · 0B · 0a | 47× | — | 892.9 ns · 0B · 0a | 112.8 µs · 106112B · 2001a | 36.89 µs · 21856B · 85a | 110.1 µs · 13984B · 1726a | 120.1 µs · 14280B · 1731a | — | 564 µs · 348833B · 9016a |
| tail-sum | 22.18 µs · 0B · 0a | 22.2 µs · 0B · 0a | 666.2 ns · 0B · 0a | 33.3× | — | 301.5 ns · 0B · 0a | 113.5 µs · 106112B · 2001a | 36.67 µs · 21855B · 85a | 110.4 µs · 13984B · 1726a | 119.9 µs · 14280B · 1731a | — | 85.6 µs · 4608B · 1017a |
| typed-array-sum | 5.879 µs · 0B · 0a | 5.96 µs · 0B · 0a | 290.9 ns · 0B · 0a | 20.2× | 262 ns · 8B · 1a | 1.902 ns · 0B · 0a | 48.43 µs · 94208B · 513a | 8.599 µs · 4000B · 15a | 27.57 µs · 2080B · 238a | 17.4 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.3 µs · 18424B · 2046a | 105.5 µs · 18424B · 2046a | 1.44 µs · 18424B · 2046a | 73.1× | — | 361.8 ns · 0B · 0a | 106.3 µs · 107608B · 2188a | — | 1.014 ms · 447265B · 12736a | 436.8 µs · 199938B · 7772a | — | 103.3 µs · 13546B · 1317a |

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
