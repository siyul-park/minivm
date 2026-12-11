# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.361 µs · 0B · 0a | 6.306 µs · 0B · 0a | 3.931 µs · 0B · 0a | 1.62× | — | 1.936 µs · 1024B · 128a | 27.79 µs · 96288B · 388a | 16.54 µs · 14376B · 256a | 61 µs · 78016B · 770a | 10.72 µs · 5712B · 266a | — | 23.67 µs · 2308B · 276a |
| any-add-fused | 4.647 ms · 0B · 0a | 4.627 ms · 0B · 0a | 117.4 µs · 0B · 0a | 39.6× | — | 31.41 µs · 0B · 0a | — | — | — | — | — | 10.5 ms · 1600904B · 200020a |
| any-add-split | 6.426 ms · 0B · 0a | 4.637 ms · 0B · 0a | 115.7 µs · 0B · 0a | 55.6× | — | 31.41 µs · 0B · 0a | — | — | — | — | — | 9.919 ms · 1600910B · 200021a |
| async-gather | 158.3 µs · 97400B · 429a | 156.9 µs · 97400B · 429a | 164 µs · 161624B · 1200a | 0.965× | — | 197.3 µs · 3382B · 66a | — | 1.291 ms · 7219450B · 3249a | 1.087 ms · 777239B · 9707a | 329.3 µs · 186106B · 4529a | — | 323.5 µs · 60320B · 2660a |
| binary-trees | 1.204 ms · 768B · 8a | 1.198 ms · 768B · 8a | 439.2 µs · 768B · 8a | 2.74× | — | 242.5 µs · 201936B · 8414a | 3.074 ms · 1468186B · 62877a | 8.389 ms · 6995680B · 92703a | 7.354 ms · 5198705B · 69052a | 21.56 ms · 19457604B · 280714a | — | 22.51 ms · 15128168B · 446106a |
| branch-tree | 827.2 ns · 0B · 0a | 14.69 ns · 0B · 0a | 74.67 ns · 0B · 0a | 11.1× | 642.3 ns · 16B · 1a | 109.7 ns · 0B · 0a | 33.58 µs · 95384B · 660a | 11.13 µs · 2463B · 9a | 19.63 µs · 1992B · 196a | 17.37 µs · 2168B · 203a | — | 14.52 µs · 1640B · 219a |
| channel-pingpong | 344.9 µs · 60600B · 2081a | 347.6 µs · 60600B · 2081a | 417.8 µs · 60600B · 2081a | 0.825× | — | 177.4 µs · 261B · 3a | — | — | — | — | — | 304.5 µs · 34960B · 3117a |
| checked-sum | 4.01 ms · 0B · 0a | 3.726 ms · 0B · 0a | 255.6 µs · 0B · 0a | 15.7× | — | 70.32 µs · 0B · 0a | 12.73 ms · 4090056B · 499991a | — | 23.66 ms · 4780621B · 597520a | 12.97 ms · 3982821B · 497781a | — | 10.97 ms · 1600964B · 200022a |
| closure-counter | 4.35 µs · 64B · 2a | 4.359 µs · 64B · 2a | 674.1 ns · 64B · 2a | 6.45× | — | 43.3 ns · 0B · 0a | 30.3 µs · 92272B · 261a | 10.96 µs · 151B · 3a | 13.98 µs · 1264B · 13a | 62.32 µs · 58312B · 659a | — | 70.43 µs · 35628B · 922a |
| coroutine-gen | 41.42 µs · 240B · 3a | 41.39 µs · 240B · 3a | 6.553 µs · 240B · 3a | 6.32× | — | 43.31 µs · 208B · 7a | — | 239.3 µs · 149935B · 649a | 457 µs · 330649B · 6719a | 149.7 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 106.8 µs · 672B · 6a | 107.8 µs · 688B · 6a | 36.14 µs · 672B · 6a | 2.96× | — | 89.78 µs · 400B · 13a | — | 542.2 µs · 299927B · 1300a | 2.294 ms · 1822978B · 27767a | 915.2 µs · 772901B · 14463a | — | — |
| fannkuch | 528.3 µs · 34608B · 1442a | 502.6 µs · 34608B · 1442a | 127.5 µs · 34608B · 1442a | 4.14× | — | 26.44 µs · 17280B · 720a | 1.562 ms · 456578B · 25621a | 1.205 ms · 443136B · 1460a | 15.4 ms · 14005346B · 164946a | 2.56 ms · 1367677B · 16944a | — | 3.447 ms · 2501437B · 88439a |
| fnv1a64 | 85.66 µs · 16400B · 2049a | 85.25 µs · 16400B · 2049a | 1.131 µs · 16400B · 2049a | 75.7× | — | 953.4 ns · 0B · 0a | 126.9 µs · 120808B · 3838a | — | 1.139 ms · 608273B · 18475a | 286.5 µs · 162921B · 7429a | — | 103.9 µs · 17282B · 2074a |
| host-call | 61.38 µs · 0B · 0a | 61.61 µs · 0B · 0a | 61.66 µs · 0B · 0a | 0.995× | — | 3.516 µs · 0B · 0a | 129.4 µs · 139264B · 3073a | 92.75 µs · 22536B · 1079a | 568.1 µs · 158048B · 14585a | 78 µs · 14920B · 1799a | — | 418.2 µs · 340635B · 9231a |
| i64-wide-fib | 18.04 ms · 2913456B · 364178a | 13.6 ms · 1942288B · 242785a | 449.9 µs · 16B · 1a | 40.1× | — | 247.7 µs · 0B · 0a | 17.92 µs · 90520B · 52a | — | 119.2 ms · 64193461B · 1942306a | 273.5 ms · 253473064B · 4248840a | — | 94.87 ms · 98686620B · 2138708a |
| indirect-recursive-fib | 732.6 µs · 0B · 0a | 732.2 µs · 0B · 0a | 43.64 µs · 0B · 0a | 16.8× | 80.31 µs · 8B · 1a | 29.11 µs · 0B · 0a | 1.471 ms · 319345B · 28655a | 1.621 ms · 704B · 2a | 1.805 ms · 4680B · 39a | 9.372 ms · 10158189B · 109494a | — | 18.51 ms · 13061325B · 394061a |
| iterative-fib | 713.3 ns · 0B · 0a | 709.6 ns · 0B · 0a | 65.13 ns · 0B · 0a | 11× | 77.57 ns · 8B · 1a | 12.22 ns · 0B · 0a | 20.26 µs · 90592B · 61a | 869.9 ns · 160B · 0a | 3.274 µs · 368B · 20a | 4.634 µs · 2448B · 88a | — | 4.293 µs · 944B · 81a |
| mandelbrot | 191.1 µs · 0B · 0a | 157.5 µs · 0B · 0a | 10.52 µs · 0B · 0a | 18.2× | — | 6.342 µs · 0B · 0a | 756.7 µs · 292346B · 25008a | 372 µs · 169408B · 661a | 6.42 ms · 5558650B · 104191a | 1.11 ms · 324978B · 23643a | — | 975.1 µs · 365394B · 22513a |
| map-churn | 1.978 ms · 786608B · 49a | 1.973 ms · 786608B · 49a | 576.1 µs · 786608B · 49a | 3.43× | — | 535.9 µs · 19024B · 5a | — | 8.9 ms · 7213813B · 6563a | 11.48 ms · 2369301B · 176707a | — | — | 40.03 ms · 24395116B · 725811a |
| map-items | 1.832 ms · 163232B · 4228a | 1.83 ms · 163232B · 4228a | 589.3 µs · 169984B · 4580a | 3.11× | — | 278.3 µs · 57584B · 929a | 5.138 ms · 4080455B · 69972a | — | 78.2 ms · 82246988B · 954373a | 6.136 ms · 3412817B · 134876a | — | 4.951 ms · 1747144B · 139269a |
| map-iter | 1.36 ms · 58320B · 101a | 1.36 ms · 58320B · 101a | 210.8 µs · 58320B · 101a | 6.45× | — | 391.6 µs · 19024B · 5a | — | 9.352 ms · 6177880B · 26325a | 17.37 ms · 13957111B · 201529a | — | — | 4.383 ms · 972916B · 93724a |
| map-ops | 51.12 µs · 12976B · 4a | 51.01 µs · 12976B · 4a | 10.5 µs · 12976B · 4a | 4.87× | — | 8.616 µs · 4904B · 3a | — | 211.1 µs · 114328B · 198a | 283 µs · 66728B · 4078a | — | — | 824.5 µs · 501515B · 15813a |
| map-string | 4.966 ms · 174184B · 9244a | 4.964 ms · 174184B · 9244a | 1.431 ms · 631976B · 12853a | 3.47× | — | 843.5 µs · 52632B · 2112a | 6.3 ms · 1463604B · 126292a | 7.495 ms · 967086B · 9916a | 11.99 ms · 590598B · 59508a | 6.255 ms · 1037322B · 80210a | — | 6.567 ms · 1281178B · 94103a |
| mat-mul | 246.8 µs · 6216B · 6a | 246.1 µs · 6216B · 6a | 7.353 µs · 6216B · 6a | 33.6× | — | 5.099 µs · 6144B · 3a | 1.047 ms · 431715B · 34871a | 500.2 µs · 143168B · 478a | 868 µs · 61304B · 537a | 1.044 ms · 90713B · 9350a | — | 612.1 µs · 36612B · 6036a |
| n-body | 400.8 µs · 504B · 14a | 333.6 µs · 504B · 14a | 14.11 µs · 504B · 14a | 28.4× | — | 5.806 µs · 0B · 0a | 1.119 ms · 386898B · 35892a | 856 µs · 258913B · 2002a | 2.343 ms · 658436B · 81545a | 1.728 ms · 382714B · 34975a | — | 1.205 ms · 445463B · 20669a |
| n-queens | 225.8 µs · 120B · 6a | 257.6 µs · 120B · 6a | 22.59 µs · 120B · 6a | 9.99× | — | 4.303 µs · 0B · 0a | 746.6 µs · 234865B · 17784a | 433.1 µs · 14424B · 63a | 826.5 µs · 7424B · 35a | 1.086 ms · 410346B · 5147a | — | 1.39 ms · 766001B · 33371a |
| naive-checksum | 163 µs · 0B · 0a | 95.5 µs · 0B · 0a | 10.12 µs · 0B · 0a | 16.1× | — | 2.575 µs · 0B · 0a | 475.8 µs · 235753B · 18206a | 391.9 µs · 174768B · 682a | 645.5 µs · 155640B · 19402a | 573.9 µs · 163817B · 20409a | — | 228.4 µs · 8977B · 2071a |
| parallel-fanout | 1.998 ms · 30280B · 461a | 2.001 ms · 30280B · 461a | 414.1 µs · 30280B · 461a | 4.83× | — | 270.6 µs · 432B · 10a | 32.27 ms · 10262776B · 1271576a | 25.14 ms · 12562176B · 49071a | 39.41 ms · 10460902B · 1307575a | 33.82 ms · 10461928B · 1307592a | — | 7.498 ms · 1056088B · 262412a |
| permutation-flips | 84.52 µs · 7680B · 128a | 87.42 µs · 7680B · 128a | 13.4 µs · 7680B · 128a | 6.31× | — | 2.07 ns · 0B · 0a | 430.1 µs · 292857B · 9856a | 179.9 µs · 78807B · 451a | 395.3 µs · 122504B · 765a | 375.6 µs · 111976B · 2368a | — | 771.2 ns · 528B · 13a |
| recursive-fib-20 | 433.5 µs · 0B · 0a | 437.8 µs · 0B · 0a | 30.42 µs · 0B · 0a | 14.2× | 43.15 µs · 8B · 1a | 22.34 µs · 0B · 0a | 1.424 ms · 319345B · 28655a | 1.606 ms · 704B · 2a | 1.956 ms · 4680B · 39a | 9.192 ms · 9807911B · 109494a | — | 7.798 ms · 8302667B · 192847a |
| recursive-fib-35 | 580.5 ms · 0B · 0a | 593.8 ms · 0B · 0a | 42.21 ms · 0B · 0a | 13.8× | 58.81 ms · 8B · 1a | 30.84 ms · 0B · 0a | 1.899 s · 312797424B · 39088169a | 2.174 s · 971008B · 3793a | 2.75 s · 375360B · 46373a | 12.34 s · 13378021376B · 149349973a | — | — |
| sieve | 12.28 µs · 1048B · 2a | 12.22 µs · 1048B · 2a | 726.2 ns · 1048B · 2a | 16.9× | 712.6 ns · 8B · 1a | 292.3 ns · 0B · 0a | 104.8 µs · 122504B · 1611a | 40.01 µs · 18416B · 44a | 63.73 µs · 1872B · 25a | 57.05 µs · 5704B · 30a | — | 55.74 µs · 4368B · 795a |
| sort-stress | 319.7 µs · 5136B · 512a | 301.5 µs · 5136B · 512a | 9.387 µs · 5136B · 512a | 34.1× | — | 4.24 µs · 1024B · 2a | 1.007 ms · 270945B · 19965a | 663.3 µs · 36568B · 365a | 1.313 ms · 49104B · 3621a | 1.304 ms · 23448B · 2034a | — | 673.1 µs · 17474B · 1708a |
| spectral-norm | 339.3 µs · 648B · 6a | 288.9 µs · 648B · 6a | 8.706 µs · 648B · 6a | 39× | — | 3.929 µs · 576B · 3a | 1.513 ms · 571371B · 54822a | 837.6 µs · 234784B · 925a | 1.831 ms · 275337B · 33729a | 3.544 ms · 2457134B · 52718a | — | 2.985 ms · 2448015B · 74233a |
| string-build | 465.9 µs · 85408B · 4107a | 458.8 µs · 85408B · 4107a | 364.4 µs · 85408B · 4107a | 1.28× | — | 311.2 µs · 855889B · 5001a | 1.811 ms · 2211273B · 36101a | 1.726 ms · 1078109B · 13859a | 2.387 ms · 1147383B · 26883a | 1.805 ms · 1326243B · 24469a | — | 2.182 ms · 2372769B · 41432a |
| string-compare | 779.5 µs · 21136B · 1284a | 778.8 µs · 21136B · 1284a | 144.4 µs · 21136B · 1284a | 5.4× | — | 53.46 µs · 9632B · 1585a | 1.285 ms · 296281B · 20528a | 850.9 µs · 59712B · 3431a | 1.706 ms · 50744B · 3848a | 1.341 ms · 209521B · 5520a | — | 1.587 ms · 503604B · 31846a |
| struct-tree-walk | 177.1 µs · 768B · 8a | 177.8 µs · 768B · 8a | 80.87 µs · 768B · 8a | 2.19× | — | 2.046 ns · 0B · 0a | 536.2 µs · 458378B · 5114a | 1.083 ms · 818511B · 11253a | 863.1 µs · 558961B · 6149a | 2.685 ms · 2570662B · 34797a | — | 882.6 ns · 600B · 17a |
| tail-ping-pong | 17.01 µs · 0B · 0a | 16.98 µs · 0B · 0a | 407.2 ns · 0B · 0a | 41.8× | — | 788.1 ns · 0B · 0a | 83.25 µs · 106112B · 2001a | 27.52 µs · 21856B · 85a | 86.02 µs · 13984B · 1726a | 89.97 µs · 14280B · 1731a | — | 397.4 µs · 348834B · 9016a |
| tail-sum | 17.91 µs · 0B · 0a | 16.86 µs · 0B · 0a | 576.5 ns · 0B · 0a | 31.1× | — | 323.9 ns · 0B · 0a | 83.37 µs · 106112B · 2001a | 27.21 µs · 21856B · 85a | 86.58 µs · 13984B · 1726a | 90.32 µs · 14280B · 1731a | — | 58.48 µs · 4608B · 1017a |
| typed-array-sum | 4.533 µs · 0B · 0a | 4.548 µs · 0B · 0a | 235 ns · 0B · 0a | 19.3× | 188 ns · 8B · 1a | 2.061 ns · 0B · 0a | 34.87 µs · 94208B · 513a | 6.259 µs · 3999B · 15a | 20.62 µs · 2080B · 238a | 13.2 µs · 2496B · 246a | — | — |
| xorshift-i64 | 74.6 µs · 18424B · 2046a | 75.15 µs · 18424B · 2046a | 1.153 µs · 18424B · 2046a | 64.7× | — | 354.2 ns · 0B · 0a | 79.1 µs · 107608B · 2188a | — | 761.5 µs · 447264B · 12736a | 308.5 µs · 199937B · 7772a | — | 68.42 µs · 13545B · 1317a |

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
