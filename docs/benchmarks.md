# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.325 µs · 0B · 0a | 6.307 µs · 0B · 0a | 3.9 µs · 0B · 0a | 1.62× | — | 1.362 µs · 1024B · 128a | 24.42 µs · 96288B · 388a | 13.39 µs · 14376B · 256a | 53.21 µs · 78016B · 770a | 9.225 µs · 5712B · 266a | — | 22.76 µs · 2308B · 276a |
| any-add-fused | 4.612 ms · 0B · 0a | 4.602 ms · 0B · 0a | 116.5 µs · 0B · 0a | 39.6× | — | 32.66 µs · 0B · 0a | — | — | — | — | — | 9.719 ms · 1600886B · 200020a |
| any-add-split | 6.392 ms · 0B · 0a | 4.619 ms · 0B · 0a | 114.9 µs · 0B · 0a | 55.6× | — | 31.4 µs · 0B · 0a | — | — | — | — | — | 9.681 ms · 1600891B · 200020a |
| async-gather | 164.4 µs · 97400B · 429a | 163.4 µs · 97400B · 429a | 163.2 µs · 176008B · 1252a | 1.01× | — | 176.1 µs · 3381B · 66a | — | 1.321 ms · 7219453B · 3249a | 1.048 ms · 777237B · 9707a | 303.3 µs · 186105B · 4529a | — | 323.8 µs · 58783B · 2596a |
| binary-trees | 1.152 ms · 768B · 8a | 1.153 ms · 768B · 8a | 410.4 µs · 768B · 8a | 2.81× | — | 190.9 µs · 201936B · 8414a | 2.696 ms · 1468183B · 62877a | 7.769 ms · 6995672B · 92703a | 6.857 ms · 5198697B · 69052a | 20.06 ms · 19457585B · 280714a | — | 20.66 ms · 14926201B · 437692a |
| branch-tree | 835.3 ns · 0B · 0a | 15.07 ns · 0B · 0a | 70.99 ns · 0B · 0a | 11.8× | 640.8 ns · 16B · 1a | 113 ns · 0B · 0a | 31.02 µs · 95384B · 660a | 10.99 µs · 2464B · 9a | 19.66 µs · 1992B · 196a | 16.54 µs · 2168B · 203a | — | 14.56 µs · 1640B · 219a |
| channel-pingpong | 355.8 µs · 60600B · 2081a | 352.9 µs · 60600B · 2081a | 419.3 µs · 60600B · 2081a | 0.848× | — | 177.3 µs · 261B · 3a | — | — | — | — | — | 295.4 µs · 34961B · 3117a |
| checked-sum | 3.926 ms · 0B · 0a | 3.65 ms · 0B · 0a | 255.5 µs · 0B · 0a | 15.4× | — | 71.8 µs · 0B · 0a | 11.05 ms · 4090056B · 499991a | — | 22.57 ms · 4780618B · 597520a | 12.22 ms · 3982818B · 497781a | — | 10.92 ms · 1600919B · 200021a |
| closure-counter | 4.314 µs · 64B · 2a | 4.295 µs · 64B · 2a | 659.4 ns · 64B · 2a | 6.54× | — | 52.78 ns · 0B · 0a | 28.47 µs · 92272B · 261a | 11.55 µs · 152B · 3a | 14.95 µs · 1264B · 13a | 54.79 µs · 58312B · 659a | — | 66.13 µs · 35628B · 922a |
| coroutine-gen | 43.46 µs · 240B · 3a | 40.83 µs · 240B · 3a | 6.649 µs · 240B · 3a | 6.54× | — | 43.72 µs · 208B · 7a | — | 230.5 µs · 149936B · 649a | 437.1 µs · 330649B · 6719a | 137.5 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 105.7 µs · 672B · 6a | 105.7 µs · 688B · 6a | 36.12 µs · 672B · 6a | 2.93× | — | 89.47 µs · 400B · 13a | — | 523.3 µs · 299928B · 1300a | 2.2 ms · 1822977B · 27767a | 822.2 µs · 772900B · 14463a | — | — |
| fannkuch | 525.3 µs · 34608B · 1442a | 496.4 µs · 34608B · 1442a | 115.6 µs · 34608B · 1442a | 4.54× | — | 24.69 µs · 17280B · 720a | 1.482 ms · 456578B · 25621a | 1.185 ms · 443136B · 1460a | 14.13 ms · 14005349B · 164946a | 2.447 ms · 1367677B · 16944a | — | 3.297 ms · 2501407B · 88439a |
| fnv1a64 | 86.96 µs · 16400B · 2049a | 81.71 µs · 16400B · 2049a | 1.136 µs · 16400B · 2049a | 76.6× | — | 954.5 ns · 0B · 0a | 116 µs · 120808B · 3838a | — | 1.056 ms · 649043B · 20522a | 245.8 µs · 162921B · 7429a | — | 104 µs · 17282B · 2074a |
| host-call | 60.62 µs · 0B · 0a | 60.43 µs · 0B · 0a | 60.66 µs · 0B · 0a | 0.999× | — | 3.517 µs · 0B · 0a | 117.1 µs · 139264B · 3073a | 89.19 µs · 22536B · 1079a | 550 µs · 158048B · 14585a | 74.91 µs · 14920B · 1799a | — | 411.6 µs · 340631B · 9231a |
| i64-wide-fib | 17.27 ms · 2913440B · 364178a | 13.17 ms · 1942304B · 242785a | 450.3 µs · 16B · 1a | 38.4× | — | 248 µs · 0B · 0a | 17.49 µs · 90520B · 52a | — | 105.6 ms · 64192778B · 1942302a | 244.1 ms · 253472776B · 4248839a | — | 92.62 ms · 98686544B · 2138708a |
| indirect-recursive-fib | 736.9 µs · 0B · 0a | 732.4 µs · 0B · 0a | 44.19 µs · 0B · 0a | 16.7× | 80.5 µs · 8B · 1a | 29.1 µs · 0B · 0a | 1.37 ms · 319345B · 28655a | 1.587 ms · 704B · 2a | 1.823 ms · 4680B · 39a | 8.122 ms · 10158184B · 109494a | — | 16.72 ms · 12535892B · 372170a |
| iterative-fib | 701.3 ns · 0B · 0a | 695.4 ns · 0B · 0a | 65.76 ns · 0B · 0a | 10.7× | 75.91 ns · 8B · 1a | 12.22 ns · 0B · 0a | 17.68 µs · 90592B · 61a | 860.1 ns · 159B · 0a | 3.468 µs · 368B · 20a | 4.191 µs · 2448B · 88a | — | 4.287 µs · 944B · 81a |
| mandelbrot | 175.6 µs · 0B · 0a | 144.2 µs · 0B · 0a | 10.51 µs · 0B · 0a | 16.7× | — | 6.344 µs · 0B · 0a | 669.8 µs · 292345B · 25008a | 363.2 µs · 169408B · 661a | 5.809 ms · 5558651B · 104191a | 1.052 ms · 324978B · 23643a | — | 960.3 µs · 365391B · 22513a |
| map-churn | 1.957 ms · 786608B · 49a | 1.959 ms · 786608B · 49a | 572.1 µs · 786608B · 49a | 3.42× | — | 545.9 µs · 19024B · 5a | — | 8.886 ms · 7213773B · 6563a | 11.44 ms · 2369293B · 176707a | — | — | 36.29 ms · 23233867B · 677427a |
| map-items | 1.79 ms · 163232B · 4228a | 1.8 ms · 163232B · 4228a | 557.4 µs · 169984B · 4580a | 3.21× | — | 294.9 µs · 57584B · 929a | 4.619 ms · 4080453B · 69972a | — | 69.4 ms · 82246958B · 954372a | 5.715 ms · 3412820B · 134877a | — | 4.612 ms · 1722574B · 138246a |
| map-iter | 1.35 ms · 58320B · 101a | 1.347 ms · 58320B · 101a | 211.7 µs · 58320B · 101a | 6.38× | — | 406.7 µs · 19024B · 5a | — | 9.204 ms · 6177887B · 26325a | 15.36 ms · 13957106B · 201529a | — | — | 4.201 ms · 942198B · 92444a |
| map-ops | 49.94 µs · 12976B · 4a | 49.96 µs · 12976B · 4a | 10.51 µs · 12976B · 4a | 4.75× | — | 8.494 µs · 4904B · 3a | — | 213.8 µs · 114328B · 198a | 274.3 µs · 66728B · 4078a | — | — | 782.4 µs · 478472B · 14853a |
| map-string | 4.899 ms · 174184B · 9244a | 4.902 ms · 174184B · 9244a | 1.378 ms · 591000B · 12178a | 3.55× | — | 775.7 µs · 52632B · 2112a | 6.005 ms · 1463604B · 126292a | 7.299 ms · 967072B · 9916a | 11.69 ms · 590589B · 59508a | 6.058 ms · 1037310B · 80210a | — | 6.256 ms · 1225880B · 91799a |
| mat-mul | 237.1 µs · 6216B · 6a | 237.1 µs · 6216B · 6a | 7.321 µs · 6216B · 6a | 32.4× | — | 4.885 µs · 6144B · 3a | 932.7 µs · 431714B · 34871a | 491.1 µs · 143168B · 478a | 893.3 µs · 61304B · 537a | 1.008 ms · 90712B · 9350a | — | 608.7 µs · 36612B · 6036a |
| n-body | 386.4 µs · 504B · 14a | 318.2 µs · 504B · 14a | 13.34 µs · 504B · 14a | 29× | — | 5.802 µs · 0B · 0a | 1.016 ms · 386898B · 35892a | 840.3 µs · 258913B · 2002a | 2.213 ms · 658436B · 81545a | 1.657 ms · 382714B · 34975a | — | 1.148 ms · 421213B · 19659a |
| n-queens | 223 µs · 120B · 6a | 254.6 µs · 120B · 6a | 22.55 µs · 120B · 6a | 9.89× | — | 4.442 µs · 0B · 0a | 700.2 µs · 234865B · 17784a | 425.9 µs · 14424B · 63a | 847.2 µs · 7424B · 35a | 1.051 ms · 410346B · 5147a | — | 1.377 ms · 765995B · 33371a |
| naive-checksum | 159.8 µs · 0B · 0a | 94.43 µs · 0B · 0a | 10.12 µs · 0B · 0a | 15.8× | — | 2.576 µs · 0B · 0a | 424.6 µs · 235753B · 18206a | 383.7 µs · 174768B · 682a | 607.9 µs · 155641B · 19402a | 531.2 µs · 163816B · 20409a | — | 228.1 µs · 8977B · 2071a |
| parallel-fanout | 2.027 ms · 30280B · 461a | 2.005 ms · 30280B · 461a | 354.8 µs · 30280B · 461a | 5.71× | — | 268.1 µs · 432B · 10a | 28.34 ms · 10262770B · 1271576a | 24.55 ms · 12562176B · 49071a | 39.12 ms · 10460900B · 1307575a | 31.76 ms · 10461929B · 1307592a | — | 7.186 ms · 1055876B · 262404a |
| permutation-flips | 83.81 µs · 7680B · 128a | 83.09 µs · 7680B · 128a | 12.75 µs · 7680B · 128a | 6.57× | — | 2.08 ns · 0B · 0a | 377.7 µs · 292857B · 9856a | 174.3 µs · 78807B · 451a | 391.5 µs · 122504B · 765a | 359.5 µs · 111976B · 2368a | — | 741.5 ns · 528B · 13a |
| recursive-fib-20 | 430.1 µs · 0B · 0a | 444 µs · 0B · 0a | 30.66 µs · 0B · 0a | 14× | 43.16 µs · 8B · 1a | 22.76 µs · 0B · 0a | 1.314 ms · 319345B · 28655a | 1.585 ms · 704B · 2a | 1.981 ms · 4680B · 39a | 8.154 ms · 9807911B · 109494a | — | 7.814 ms · 8302645B · 192847a |
| recursive-fib-35 | 574.3 ms · 0B · 0a | 594.7 ms · 0B · 0a | 43.38 ms · 0B · 0a | 13.2× | 58.81 ms · 8B · 1a | 30.91 ms · 0B · 0a | 1.74 s · 312797136B · 39088167a | 2.163 s · 971008B · 3793a | 2.698 s · 375360B · 46373a | 11.15 s · 13378016288B · 149349930a | — | — |
| sieve | 12.24 µs · 1048B · 2a | 12.22 µs · 1048B · 2a | 680.9 ns · 1048B · 2a | 18× | 709.6 ns · 8B · 1a | 285.4 ns · 0B · 0a | 97.14 µs · 122504B · 1611a | 40.34 µs · 18416B · 44a | 65.61 µs · 1872B · 25a | 56.93 µs · 5704B · 30a | — | 56.13 µs · 4368B · 795a |
| sort-stress | 317 µs · 5136B · 512a | 299.4 µs · 5136B · 512a | 9.305 µs · 5136B · 512a | 34.1× | — | 4.212 µs · 1024B · 2a | 944.9 µs · 270945B · 19965a | 666.2 µs · 36567B · 365a | 1.286 ms · 49104B · 3621a | 1.29 ms · 23448B · 2034a | — | 655.1 µs · 17425B · 1706a |
| spectral-norm | 324.1 µs · 648B · 6a | 275.9 µs · 648B · 6a | 8.643 µs · 648B · 6a | 37.5× | — | 3.841 µs · 576B · 3a | 1.37 ms · 571372B · 54822a | 814 µs · 234784B · 925a | 1.774 ms · 275337B · 33729a | 3.298 ms · 2457135B · 52718a | — | 2.922 ms · 2447966B · 74232a |
| string-build | 462.1 µs · 85408B · 4107a | 434.4 µs · 85408B · 4107a | 336 µs · 85408B · 4107a | 1.38× | — | 296.4 µs · 855891B · 5001a | 1.65 ms · 2211274B · 36101a | 1.612 ms · 1078109B · 13859a | 2.263 ms · 1147382B · 26883a | 1.638 ms · 1326241B · 24469a | — | 2.065 ms · 2360461B · 40920a |
| string-compare | 765.8 µs · 21136B · 1284a | 763.8 µs · 21136B · 1284a | 139.4 µs · 21136B · 1284a | 5.49× | — | 49.18 µs · 9632B · 1585a | 1.216 ms · 296281B · 20528a | 850.4 µs · 59712B · 3431a | 1.792 ms · 50744B · 3848a | 1.309 ms · 209521B · 5520a | — | 1.548 ms · 495920B · 31526a |
| struct-tree-walk | 168.8 µs · 768B · 8a | 171.4 µs · 768B · 8a | 74.41 µs · 768B · 8a | 2.27× | — | 2.046 ns · 0B · 0a | 502.3 µs · 458379B · 5114a | 1.028 ms · 818512B · 11253a | 840.5 µs · 558961B · 6149a | 2.462 ms · 2570665B · 34797a | — | 861.7 ns · 600B · 17a |
| tail-ping-pong | 16.42 µs · 0B · 0a | 16.76 µs · 0B · 0a | 410 ns · 0B · 0a | 40.1× | — | 788.3 ns · 0B · 0a | 77.41 µs · 106112B · 2001a | 27.24 µs · 21856B · 85a | 83.16 µs · 13984B · 1726a | 86.75 µs · 14280B · 1731a | — | 387.8 µs · 348828B · 9016a |
| tail-sum | 16.44 µs · 0B · 0a | 16.48 µs · 0B · 0a | 576.1 ns · 0B · 0a | 28.5× | — | 323.8 ns · 0B · 0a | 77.5 µs · 106112B · 2001a | 27.23 µs · 21856B · 85a | 83.25 µs · 13984B · 1726a | 86.58 µs · 14280B · 1731a | — | 58.41 µs · 4608B · 1017a |
| typed-array-sum | 4.425 µs · 0B · 0a | 4.459 µs · 0B · 0a | 236.1 ns · 0B · 0a | 18.7× | 186 ns · 8B · 1a | 2.069 ns · 0B · 0a | 31.01 µs · 94208B · 513a | 6.213 µs · 4000B · 15a | 20.04 µs · 2080B · 238a | 12.56 µs · 2496B · 246a | — | — |
| xorshift-i64 | 74.04 µs · 18424B · 2046a | 71.28 µs · 18424B · 2046a | 1.162 µs · 18424B · 2046a | 63.7× | — | 350.3 ns · 0B · 0a | 72.89 µs · 107608B · 2188a | — | 678.1 µs · 467522B · 13755a | 255.6 µs · 199937B · 7772a | — | 66.62 µs · 13545B · 1317a |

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
