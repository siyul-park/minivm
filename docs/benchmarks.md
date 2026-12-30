# Benchmarks

Compares deterministic workloads across minivm's stack interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Register | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 7.762 µs · 0B · 0a | 7.727 µs · 0B · 0a | 5.325 µs · 0B · 0a | 1.46× | — | 1.662 µs · 1024B · 128a | 41.32 µs · 96288B · 388a | 20.13 µs · 14376B · 256a | 73.78 µs · 78016B · 770a | 12.1 µs · 5712B · 266a | — | 30.09 µs · 2308B · 276a |
| any-add-dup | 5.228 ms · 0B · 0a | 5.19 ms · 0B · 0a | 62.98 µs · 0B · 0a | 83× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 13.87 ms · 1600963B · 200021a |
| any-add-split | 4.104 ms · 0B · 0a | 5.197 ms · 0B · 0a | 62.98 µs · 0B · 0a | 65.2× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 13.89 ms · 1600962B · 200021a |
| async-gather | 225.8 µs · 97384B · 429a | 225.5 µs · 97384B · 429a | 226.3 µs · 97384B · 429a | 0.998× | — | 172.5 µs · 3376B · 66a | — | 2.033 ms · 7219449B · 3249a | 1.332 ms · 777236B · 9707a | 404.3 µs · 186105B · 4529a | — | 374.8 µs · 58784B · 2596a |
| binary-trees | 1.289 ms · 768B · 8a | 1.296 ms · 768B · 8a | 538.6 µs · 768B · 8a | 2.39× | — | 233.8 µs · 201939B · 8414a | 3.536 ms · 1468184B · 62877a | 9.976 ms · 6995669B · 92703a | 8.603 ms · 5198700B · 69052a | 25.18 ms · 19457591B · 280714a | — | 26.53 ms · 14926200B · 437692a |
| branch-tree | 555 ns · 0B · 0a | 67.62 ns · 0B · 0a | 119.5 ns · 0B · 0a | 4.64× | 625 ns · 16B · 1a | 164.8 ns · 0B · 0a | 42.93 µs · 95384B · 660a | 15.12 µs · 2464B · 9a | 26.1 µs · 1992B · 196a | 23.4 µs · 2168B · 203a | — | 20 µs · 1640B · 219a |
| channel-pingpong | 533.2 µs · 60584B · 2081a | 536.2 µs · 60584B · 2081a | 574.6 µs · 60584B · 2081a | 0.928× | — | 185.5 µs · 260B · 3a | — | — | — | — | — | 379.9 µs · 34965B · 3117a |
| checked-sum | 1.961 ms · 0B · 0a | 1.973 ms · 0B · 0a | 239.9 µs · 0B · 0a | 8.18× | — | 87.95 µs · 0B · 0a | 13.68 ms · 4090058B · 499991a | — | 29.37 ms · 4780614B · 597520a | 16.63 ms · 3982823B · 497781a | — | 15.42 ms · 1600994B · 200022a |
| closure-counter | 4.188 µs · 64B · 2a | 4.188 µs · 64B · 2a | 860.1 ns · 64B · 2a | 4.87× | — | 40.43 ns · 0B · 0a | 38.27 µs · 92272B · 261a | 12.87 µs · 152B · 3a | 19.2 µs · 1264B · 13a | 79.29 µs · 58312B · 659a | — | 84.86 µs · 35628B · 922a |
| coroutine-gen | 46.85 µs · 240B · 3a | 46.91 µs · 240B · 3a | 9.405 µs · 10264B · 125a | 4.98× | — | 41.44 µs · 208B · 7a | — | 322.4 µs · 149936B · 649a | 592.7 µs · 330649B · 6719a | 199.1 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 146.8 µs · 640B · 6a | 147.3 µs · 656B · 6a | 43.33 µs · 94704B · 163a | 3.39× | — | 86.8 µs · 400B · 13a | — | 737.2 µs · 299928B · 1300a | 2.924 ms · 1822978B · 27767a | 1.142 ms · 772900B · 14463a | — | — |
| fannkuch | 327.2 µs · 34608B · 1442a | 342.4 µs · 34608B · 1442a | 167.5 µs · 34608B · 1442a | 1.95× | — | 33.07 µs · 17280B · 720a | 1.877 ms · 456578B · 25621a | 1.555 ms · 443136B · 1460a | 19.05 ms · 14005350B · 164946a | 3.289 ms · 1367678B · 16944a | — | 4.564 ms · 2501413B · 88439a |
| fasta | 328.4 µs · 65384B · 1851a | 342.6 µs · 65384B · 1851a | 61.21 µs · 123264B · 1299a | 5.36× | — | 18.73 µs · 21056B · 9a | 1.583 ms · 613971B · 37066a | 1.117 ms · 291032B · 2499a | 3.572 ms · 1350641B · 42245a | 1.908 ms · 393211B · 21840a | — | 1.098 ms · 154577B · 12783a |
| fnv1a64 | 13.79 µs · 16B · 1a | 13.79 µs · 16B · 1a | 1.107 µs · 3384B · 51a | 12.5× | — | 902.5 ns · 0B · 0a | 154.1 µs · 120808B · 3838a | — | 1.342 ms · 649044B · 20522a | 357.5 µs · 162921B · 7429a | — | 147.5 µs · 17282B · 2074a |
| host-call | 85.8 µs · 0B · 0a | 85.7 µs · 0B · 0a | 85.86 µs · 0B · 0a | 0.999× | — | 3.311 µs · 0B · 0a | 168.5 µs · 139264B · 3073a | 130.8 µs · 22536B · 1079a | 744 µs · 158048B · 14585a | 102.3 µs · 14920B · 1799a | — | 547.4 µs · 340634B · 9231a |
| i64-wide-fib | 5.383 ms · 16B · 1a | 4.806 ms · 16B · 1a | 664.8 µs · 16B · 1a | 8.1× | — | 239.4 µs · 0B · 0a | 22.25 µs · 90520B · 52a | — | 146.8 ms · 64192810B · 1942303a | 344.6 ms · 253472832B · 4248842a | — | 124.8 ms · 98686672B · 2138709a |
| indirect-recursive-fib | 646.3 µs · 0B · 0a | 641.1 µs · 0B · 0a | 58.49 µs · 0B · 0a | 11.1× | 100.5 µs · 8B · 1a | 34.81 µs · 0B · 0a | 1.856 ms · 319345B · 28655a | 1.958 ms · 703B · 2a | 2.545 ms · 4680B · 39a | 11.09 ms · 10158183B · 109494a | — | 22.28 ms · 12535902B · 372170a |
| iterative-fib | 422.9 ns · 0B · 0a | 474 ns · 0B · 0a | 109.1 ns · 0B · 0a | 3.88× | 83.77 ns · 8B · 1a | 11.83 ns · 0B · 0a | 24.1 µs · 90592B · 61a | 1.18 µs · 160B · 0a | 4.175 µs · 368B · 20a | 5.583 µs · 2448B · 88a | — | 6.076 µs · 944B · 81a |
| json-parse | 87.46 µs · 1816B · 2a | 88.55 µs · 1816B · 2a | 16.36 µs · 93928B · 651a | 5.35× | — | 4.056 µs · 4032B · 6a | — | — | 1.296 ms · 352314B · 12116a | 2.127 ms · 984467B · 24857a | — | 3.122 ms · 1874733B · 41102a |
| mandelbrot | 92.21 µs · 0B · 0a | 86.47 µs · 0B · 0a | 10.62 µs · 44968B · 301a | 8.68× | — | 6.325 µs · 0B · 0a | 871.4 µs · 292345B · 25008a | 487.4 µs · 169408B · 661a | 7.902 ms · 5558644B · 104191a | 1.445 ms · 324979B · 23643a | — | 1.475 ms · 365398B · 22513a |
| map-churn | 2.108 ms · 786608B · 49a | 2.092 ms · 786608B · 49a | 690.1 µs · 786608B · 49a | 3.05× | — | 681.8 µs · 19024B · 5a | — | 11.68 ms · 7213786B · 6563a | 14.76 ms · 2369302B · 176707a | — | — | 45.88 ms · 23233896B · 677427a |
| map-items | 2.446 ms · 163232B · 4228a | 2.435 ms · 163232B · 4228a | 809.3 µs · 168064B · 4484a | 3.02× | — | 358.6 µs · 57584B · 929a | 6.021 ms · 4080456B · 69972a | — | 96.33 ms · 82246864B · 954372a | 6.527 ms · 3412842B · 134877a | — | 6.677 ms · 1722587B · 138246a |
| map-iter | 2.02 ms · 58320B · 101a | 2.015 ms · 58320B · 101a | 277.9 µs · 58320B · 101a | 7.27× | — | 540.9 µs · 19024B · 5a | — | 12.48 ms · 6177873B · 26325a | 21.98 ms · 13957117B · 201529a | — | — | 5.711 ms · 942195B · 92444a |
| map-ops | 43.09 µs · 12976B · 4a | 43.17 µs · 12976B · 4a | 11.64 µs · 34976B · 157a | 3.7× | — | 11.1 µs · 4904B · 3a | — | 282.7 µs · 114328B · 198a | 365.9 µs · 66728B · 4078a | — | — | 1.022 ms · 478474B · 14853a |
| map-string | 4.416 ms · 174184B · 9244a | 4.424 ms · 174184B · 9244a | 1.864 ms · 178760B · 9460a | 2.37× | — | 1.034 ms · 52632B · 2112a | 7.418 ms · 1463606B · 126292a | 9.276 ms · 967074B · 9916a | 15.37 ms · 590605B · 59508a | 8.44 ms · 1037293B · 80210a | — | 8.789 ms · 1225889B · 91799a |
| mat-mul | 133.8 µs · 6216B · 6a | 134 µs · 6216B · 6a | 7.825 µs · 24080B · 145a | 17.1× | — | 5.615 µs · 6144B · 3a | 1.202 ms · 431714B · 34871a | 672 µs · 143168B · 478a | 1.218 ms · 61304B · 537a | 1.441 ms · 90712B · 9350a | — | 886.1 µs · 36613B · 6036a |
| md5 | 27.57 µs · 1088B · 4a | 27.55 µs · 1088B · 4a | 4.333 µs · 10544B · 74a | 6.36× | — | 3.394 µs · 1024B · 1a | — | — | 5.185 ms · 3422509B · 61835a | 1.303 ms · 254794B · 18020a | — | 1.4 ms · 330906B · 19890a |
| n-body | 231.5 µs · 504B · 14a | 233.4 µs · 504B · 14a | 13.64 µs · 56672B · 250a | 17× | — | 7.366 µs · 0B · 0a | 1.348 ms · 386898B · 35892a | 1.215 ms · 258913B · 2002a | 3.105 ms · 658435B · 81545a | 2.318 ms · 382714B · 34975a | — | 1.669 ms · 421220B · 19659a |
| n-queens | 145.4 µs · 120B · 6a | 163.7 µs · 120B · 6a | 31.99 µs · 25176B · 203a | 4.55× | — | 5.948 µs · 0B · 0a | 863.3 µs · 234865B · 17784a | 566.2 µs · 14423B · 63a | 1.096 ms · 7424B · 35a | 1.405 ms · 410346B · 5147a | — | 1.954 ms · 765988B · 33371a |
| naive-checksum | 88.44 µs · 0B · 0a | 63.09 µs · 0B · 0a | 8.218 µs · 9440B · 38a | 10.8× | — | 2.758 µs · 0B · 0a | 542.7 µs · 235753B · 18206a | 476.2 µs · 174768B · 682a | 814.5 µs · 155640B · 19402a | 716.7 µs · 163816B · 20409a | — | 300.9 µs · 8977B · 2071a |
| parallel-fanout | 1.266 ms · 30840B · 485a | 1.121 ms · 30840B · 485a | 369.7 µs · 30784B · 483a | 3.42× | — | 258.9 µs · 432B · 10a | 36.42 ms · 10262762B · 1271576a | 29.94 ms · 12562176B · 49071a | 51.07 ms · 10460898B · 1307575a | 43.57 ms · 10461940B · 1307592a | — | 9.761 ms · 1055893B · 262404a |
| permutation-flips | 44.25 µs · 7680B · 128a | 44.35 µs · 7680B · 128a | 13.18 µs · 34240B · 372a | 3.36× | — | 1.876 ns · 0B · 0a | 519.3 µs · 292857B · 9856a | 232.7 µs · 78807B · 451a | 531.2 µs · 122504B · 765a | 476.4 µs · 111976B · 2368a | — | 974.1 ns · 528B · 13a |
| ray-trace | 539.3 µs · 80B · 2a | 543.7 µs · 80B · 2a | 171.3 µs · 420976B · 2423a | 3.15× | — | 14.72 µs · 8064B · 336a | 2.266 ms · 943589B · 28894a | 3.632 ms · 1854833B · 27608a | 5.429 ms · 2289306B · 66018a | 10.48 ms · 6549056B · 135324a | — | 13.91 ms · 9288648B · 206766a |
| recursive-fib-20 | 434.3 µs · 0B · 0a | 436.3 µs · 0B · 0a | 44.83 µs · 0B · 0a | 9.69× | 42.73 µs · 8B · 1a | 21.51 µs · 0B · 0a | 1.745 ms · 319345B · 28655a | 2.193 ms · 703B · 2a | 2.952 ms · 4680B · 39a | 11.06 ms · 9807910B · 109494a | — | 10.57 ms · 8302633B · 192847a |
| recursive-fib-35 | 592.3 ms · 0B · 0a | 591.4 ms · 0B · 0a | 60.85 ms · 0B · 0a | 9.73× | 58.23 ms · 8B · 1a | 29.07 ms · 0B · 0a | 2.382 s · 312797168B · 39088167a | 3.107 s · 971008B · 3793a | 4.015 s · 375360B · 46373a | 14.76 s · 13378013904B · 149349916a | — | — |
| richards | 448.8 µs · 2384B · 48a | 466.3 µs · 2384B · 48a | 103.7 µs · 132160B · 978a | 4.33× | — | 9.567 µs · 1248B · 22a | — | — | — | — | — | — |
| sieve | 9.672 µs · 1048B · 2a | 9.666 µs · 1048B · 2a | 1.014 µs · 1048B · 2a | 9.54× | 1.032 µs · 8B · 1a | 353.1 ns · 0B · 0a | 132.8 µs · 122504B · 1611a | 50.27 µs · 18415B · 44a | 83.98 µs · 1872B · 25a | 76.81 µs · 5704B · 30a | — | 79.8 µs · 4368B · 795a |
| sort-stress | 164.7 µs · 1072B · 4a | 164.6 µs · 1072B · 4a | 11.26 µs · 17880B · 126a | 14.6× | — | 5.312 µs · 1024B · 2a | 1.182 ms · 270945B · 19965a | 832.9 µs · 36568B · 365a | 1.769 ms · 49104B · 3621a | 1.796 ms · 23448B · 2034a | — | 897.2 µs · 17427B · 1706a |
| spectral-norm | 229.5 µs · 648B · 6a | 233.4 µs · 648B · 6a | 7.878 µs · 7000B · 62a | 29.1× | — | 7.036 µs · 576B · 3a | 1.755 ms · 571370B · 54822a | 1.061 ms · 234784B · 925a | 2.346 ms · 275337B · 33729a | 4.474 ms · 2457132B · 52718a | — | 3.993 ms · 2447964B · 74232a |
| string-build | 351.5 µs · 85408B · 4107a | 350.8 µs · 85408B · 4107a | 375.1 µs · 86616B · 4161a | 0.937× | — | 337.5 µs · 855888B · 5001a | 2.229 ms · 2211268B · 36101a | 2.236 ms · 1078109B · 13859a | 3.012 ms · 1147383B · 26883a | 2.35 ms · 1326240B · 24469a | — | 2.882 ms · 2360470B · 40920a |
| string-compare | 515.8 µs · 21136B · 1284a | 514.7 µs · 21136B · 1284a | 188 µs · 24160B · 1464a | 2.74× | — | 56.79 µs · 9632B · 1585a | 1.585 ms · 296281B · 20528a | 1.094 ms · 59712B · 3431a | 2.289 ms · 50744B · 3848a | 1.78 ms · 209521B · 5520a | — | 2.202 ms · 495927B · 31526a |
| struct-tree-walk | 200.9 µs · 768B · 8a | 200.6 µs · 768B · 8a | 101 µs · 2832B · 11a | 1.99× | — | 1.874 ns · 0B · 0a | 616.1 µs · 458378B · 5114a | 1.288 ms · 818512B · 11253a | 1.053 ms · 558961B · 6149a | 3.172 ms · 2570669B · 34797a | — | 1.131 µs · 600B · 17a |
| tail-ping-pong | 16.26 µs · 0B · 0a | 16.17 µs · 0B · 0a | 448 ns · 0B · 0a | 36.3× | — | 890.6 ns · 0B · 0a | 103.2 µs · 106112B · 2001a | 35.58 µs · 21856B · 85a | 106.1 µs · 13984B · 1726a | 110.7 µs · 14280B · 1731a | — | 531.6 µs · 348831B · 9016a |
| tail-sum | 16.21 µs · 0B · 0a | 16.38 µs · 0B · 0a | 593.9 ns · 2240B · 26a | 27.3× | — | 301.5 ns · 0B · 0a | 104.7 µs · 106112B · 2001a | 37.17 µs · 21855B · 85a | 106.4 µs · 13984B · 1726a | 110.7 µs · 14280B · 1731a | — | 81.54 µs · 4608B · 1017a |
| typed-array-sum | 3.415 µs · 0B · 0a | 3.418 µs · 0B · 0a | 252.1 ns · 0B · 0a | 13.5× | 263.2 ns · 8B · 1a | 1.875 ns · 0B · 0a | 41.56 µs · 94208B · 513a | 8.293 µs · 4000B · 15a | 26.34 µs · 2080B · 238a | 16.5 µs · 2496B · 246a | — | — |
| xorshift-i64 | 8.747 µs · 2104B · 5a | 8.694 µs · 2104B · 5a | 1.404 µs · 2104B · 5a | 6.23× | — | 360.5 ns · 0B · 0a | 96.07 µs · 107608B · 2188a | — | 879.4 µs · 467523B · 13755a | 366.5 µs · 199937B · 7772a | — | 99.08 µs · 13545B · 1317a |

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
