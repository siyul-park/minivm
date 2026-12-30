# Benchmarks

Compares deterministic workloads across minivm's stack interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Register | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 5.792 µs · 0B · 0a | 5.583 µs · 0B · 0a | 3.941 µs · 0B · 0a | 1.47× | — | 1.439 µs · 1024B · 128a | 24.22 µs · 96288B · 388a | 13.22 µs · 14376B · 256a | 54.6 µs · 78016B · 770a | 9.632 µs · 5712B · 266a | — | 22.11 µs · 2308B · 276a |
| any-add-dup | 4.257 ms · 0B · 0a | 4.263 ms · 0B · 0a | 62.81 µs · 0B · 0a | 67.8× | — | 31.52 µs · 0B · 0a | — | — | — | — | — | 9.472 ms · 1600893B · 200020a |
| any-add-split | 3.42 ms · 0B · 0a | 4.259 ms · 0B · 0a | 62.85 µs · 0B · 0a | 54.4× | — | 31.59 µs · 0B · 0a | — | — | — | — | — | 9.515 ms · 1600908B · 200021a |
| async-gather | 167.9 µs · 97384B · 429a | 167.6 µs · 97384B · 429a | 166.3 µs · 97384B · 429a | 1.01× | — | 193.9 µs · 3377B · 66a | — | 1.427 ms · 7219450B · 3249a | 1.068 ms · 777239B · 9707a | 316 µs · 186105B · 4529a | — | 343.1 µs · 58784B · 2596a |
| binary-trees | 906.1 µs · 768B · 8a | 903.5 µs · 768B · 8a | 386.2 µs · 768B · 8a | 2.35× | — | 193.9 µs · 201936B · 8414a | 2.721 ms · 1468184B · 62877a | 7.976 ms · 6995671B · 92703a | 6.936 ms · 5198703B · 69052a | 19.71 ms · 19457585B · 280714a | — | 20.39 ms · 14926216B · 437692a |
| branch-tree | 455.8 ns · 0B · 0a | 38.74 ns · 0B · 0a | 82.9 ns · 0B · 0a | 5.5× | 640 ns · 16B · 1a | 113.1 ns · 0B · 0a | 31.2 µs · 95384B · 660a | 10.97 µs · 2464B · 9a | 19.71 µs · 1992B · 196a | 16.77 µs · 2168B · 203a | — | 14.31 µs · 1640B · 219a |
| channel-pingpong | 403.5 µs · 60584B · 2081a | 407.7 µs · 60584B · 2081a | 424.4 µs · 60584B · 2081a | 0.951× | — | 175.5 µs · 263B · 3a | — | — | — | — | — | 295.2 µs · 34961B · 3117a |
| checked-sum | 1.828 ms · 0B · 0a | 1.747 ms · 0B · 0a | 257.9 µs · 0B · 0a | 7.09× | — | 60.46 µs · 0B · 0a | 11.21 ms · 4090052B · 499991a | — | 23.18 ms · 4780615B · 597520a | 12.33 ms · 3982817B · 497781a | — | 10.72 ms · 1600927B · 200021a |
| closure-counter | 3.5 µs · 64B · 2a | 3.473 µs · 64B · 2a | 713.1 ns · 64B · 2a | 4.91× | — | 42.61 ns · 0B · 0a | 27.9 µs · 92272B · 261a | 11.51 µs · 151B · 3a | 14.54 µs · 1264B · 13a | 56.46 µs · 58312B · 659a | — | 65.04 µs · 35628B · 922a |
| coroutine-gen | 36.44 µs · 240B · 3a | 36.55 µs · 240B · 3a | 6.439 µs · 960B · 6a | 5.66× | — | 42.75 µs · 208B · 7a | — | 229.3 µs · 149936B · 649a | 459.7 µs · 330649B · 6719a | 153.3 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 101.5 µs · 640B · 6a | 101.8 µs · 656B · 6a | 33.45 µs · 88280B · 434a | 3.03× | — | 89.29 µs · 400B · 13a | — | 525 µs · 299928B · 1300a | 2.218 ms · 1822978B · 27767a | 831.1 µs · 772900B · 14463a | — | — |
| fannkuch | 266.4 µs · 34608B · 1442a | 277.4 µs · 34608B · 1442a | 110.7 µs · 34608B · 1442a | 2.41× | — | 25.22 µs · 17280B · 720a | 1.503 ms · 456578B · 25621a | 1.19 ms · 443136B · 1460a | 14.58 ms · 14005346B · 164946a | 2.45 ms · 1367679B · 16944a | — | 3.286 ms · 2501399B · 88439a |
| fasta | 266.3 µs · 65384B · 1851a | 278.4 µs · 65384B · 1851a | 43.67 µs · 181440B · 1505a | 6.1× | — | 15.2 µs · 21056B · 9a | 1.234 ms · 613971B · 37066a | 849.1 µs · 291033B · 2499a | 2.61 ms · 1350641B · 42245a | 1.365 ms · 393210B · 21840a | — | 764.1 µs · 154577B · 12783a |
| fnv1a64 | 12.99 µs · 16B · 1a | 12.42 µs · 16B · 1a | 1.091 µs · 3536B · 44a | 11.9× | — | 954.2 ns · 0B · 0a | 118.3 µs · 120808B · 3838a | — | 1.095 ms · 649043B · 20522a | 248.2 µs · 162921B · 7429a | — | 101.6 µs · 17282B · 2074a |
| host-call | 58.03 µs · 0B · 0a | 57.78 µs · 0B · 0a | 58.09 µs · 0B · 0a | 0.999× | — | 3.517 µs · 0B · 0a | 116.2 µs · 139264B · 3073a | 90.73 µs · 22536B · 1079a | 533.2 µs · 158048B · 14585a | 75.19 µs · 14920B · 1799a | — | 406.9 µs · 340632B · 9231a |
| i64-wide-fib | 4.248 ms · 16B · 1a | 3.725 ms · 16B · 1a | 484.4 µs · 16B · 1a | 8.77× | — | 250.5 µs · 0B · 0a | 16.77 µs · 90520B · 52a | — | 108.7 ms · 64192752B · 1942302a | 248.4 ms · 253472648B · 4248839a | — | 93.5 ms · 98686560B · 2138708a |
| indirect-recursive-fib | 456 µs · 0B · 0a | 455.2 µs · 0B · 0a | 40.35 µs · 0B · 0a | 11.3× | 80.18 µs · 8B · 1a | 29.07 µs · 0B · 0a | 1.388 ms · 319345B · 28655a | 1.585 ms · 704B · 2a | 1.835 ms · 4680B · 39a | 8.41 ms · 10158186B · 109494a | — | 16.53 ms · 12535895B · 372170a |
| iterative-fib | 366.2 ns · 0B · 0a | 414.2 ns · 0B · 0a | 70.97 ns · 0B · 0a | 5.16× | 76.78 ns · 8B · 1a | 11.9 ns · 0B · 0a | 18.42 µs · 90592B · 61a | 886.1 ns · 160B · 0a | 3.535 µs · 368B · 20a | 4.298 µs · 2448B · 88a | — | 4.218 µs · 944B · 81a |
| json-parse | 68.03 µs · 1816B · 2a | 69.3 µs · 1816B · 2a | 11.33 µs · 67944B · 583a | 6.01× | — | 3.298 µs · 4032B · 6a | — | — | 942.6 µs · 352314B · 12116a | 1.542 ms · 984474B · 24857a | — | 2.446 ms · 1874752B · 41102a |
| mandelbrot | 85.53 µs · 0B · 0a | 78.77 µs · 0B · 0a | 10 µs · 37112B · 290a | 8.55× | — | 6.33 µs · 0B · 0a | 696 µs · 292345B · 25008a | 365.5 µs · 169408B · 661a | 5.878 ms · 5558643B · 104191a | 1.067 ms · 324979B · 23643a | — | 951.2 µs · 365389B · 22513a |
| map-churn | 1.619 ms · 786608B · 49a | 1.614 ms · 786608B · 49a | 560.4 µs · 786608B · 49a | 2.89× | — | 539.3 µs · 19024B · 5a | — | 8.884 ms · 7213796B · 6563a | 11.05 ms · 2369290B · 176707a | — | — | 36.03 ms · 23233872B · 677427a |
| map-items | 1.804 ms · 163232B · 4228a | 1.778 ms · 163232B · 4228a | 563.1 µs · 168064B · 4484a | 3.2× | — | 288 µs · 57584B · 929a | 4.676 ms · 4080453B · 69972a | — | 70.35 ms · 82246897B · 954372a | 5.573 ms · 3412747B · 134876a | — | 4.55 ms · 1722540B · 138245a |
| map-iter | 1.419 ms · 58320B · 101a | 1.414 ms · 58320B · 101a | 207.5 µs · 58320B · 101a | 6.84× | — | 400.2 µs · 19024B · 5a | — | 9.313 ms · 6177882B · 26325a | 15.84 ms · 13957114B · 201529a | — | — | 4.142 ms · 942185B · 92444a |
| map-ops | 36.79 µs · 12976B · 4a | 36.94 µs · 12976B · 4a | 10.14 µs · 50376B · 255a | 3.63× | — | 8.339 µs · 4904B · 3a | — | 205.1 µs · 114327B · 198a | 269.6 µs · 66728B · 4078a | — | — | 763.6 µs · 478469B · 14853a |
| map-string | 3.317 ms · 174184B · 9244a | 3.292 ms · 174184B · 9244a | 1.288 ms · 178760B · 9460a | 2.58× | — | 775.9 µs · 52632B · 2112a | 5.912 ms · 1463604B · 126292a | 7.267 ms · 967048B · 9916a | 11.73 ms · 590591B · 59508a | 5.966 ms · 1037293B · 80210a | — | 6.145 ms · 1225876B · 91799a |
| mat-mul | 107.7 µs · 6216B · 6a | 107.2 µs · 6216B · 6a | 5.891 µs · 25744B · 135a | 18.3× | — | 4.103 µs · 6144B · 3a | 942.2 µs · 431714B · 34871a | 487.9 µs · 143168B · 478a | 874 µs · 61304B · 537a | 1.003 ms · 90712B · 9350a | — | 610.4 µs · 36614B · 6036a |
| md5 | 24.7 µs · 1088B · 4a | 24.99 µs · 1088B · 4a | 3.882 µs · 15752B · 86a | 6.36× | — | 3.274 µs · 1024B · 1a | — | — | 3.941 ms · 3422518B · 61835a | 906.9 µs · 254793B · 18020a | — | 931.9 µs · 330899B · 19890a |
| n-body | 191.9 µs · 504B · 14a | 193.3 µs · 504B · 14a | 10.96 µs · 55560B · 172a | 17.5× | — | 5.803 µs · 0B · 0a | 1.042 ms · 386898B · 35892a | 849.2 µs · 258912B · 2002a | 2.226 ms · 658437B · 81545a | 1.686 ms · 382714B · 34975a | — | 1.126 ms · 421215B · 19659a |
| n-queens | 127.2 µs · 120B · 6a | 144.1 µs · 120B · 6a | 23.27 µs · 20056B · 214a | 5.47× | — | 4.448 µs · 0B · 0a | 696.1 µs · 234865B · 17784a | 428.6 µs · 14423B · 63a | 855.8 µs · 7424B · 35a | 1.048 ms · 410346B · 5147a | — | 1.352 ms · 765992B · 33371a |
| naive-checksum | 75.34 µs · 0B · 0a | 54.61 µs · 0B · 0a | 8.962 µs · 7400B · 48a | 8.41× | — | 2.575 µs · 0B · 0a | 428.7 µs · 235753B · 18206a | 382.6 µs · 174768B · 682a | 614.6 µs · 155641B · 19402a | 542.3 µs · 163817B · 20409a | — | 223.2 µs · 8977B · 2071a |
| parallel-fanout | 1.006 ms · 30896B · 485a | 944.4 µs · 30840B · 483a | 361.2 µs · 30840B · 483a | 2.78× | — | 271 µs · 432B · 10a | 28.31 ms · 10262765B · 1271576a | 24.78 ms · 12562176B · 49071a | 38.64 ms · 10460902B · 1307575a | 32.05 ms · 10461921B · 1307592a | — | 7.059 ms · 1055885B · 262404a |
| permutation-flips | 36.2 µs · 7680B · 128a | 36.49 µs · 7680B · 128a | 11.45 µs · 29392B · 358a | 3.16× | — | 2.064 ns · 0B · 0a | 383.3 µs · 292857B · 9856a | 174.7 µs · 78808B · 451a | 394.2 µs · 122504B · 765a | 359.5 µs · 111976B · 2368a | — | 751.3 ns · 528B · 13a |
| ray-trace | 384.9 µs · 80B · 2a | 391 µs · 80B · 2a | 121 µs · 327616B · 1736a | 3.18× | — | 11.29 µs · 8064B · 336a | 1.636 ms · 943589B · 28894a | 2.598 ms · 1854832B · 27608a | 3.873 ms · 2289308B · 66018a | 7.508 ms · 6549049B · 135324a | — | 10.24 ms · 9288633B · 206766a |
| recursive-fib-20 | 334.5 µs · 0B · 0a | 334.7 µs · 0B · 0a | 31.81 µs · 0B · 0a | 10.5× | 43.15 µs · 8B · 1a | 22.77 µs · 0B · 0a | 1.325 ms · 319345B · 28655a | 1.604 ms · 704B · 2a | 2.074 ms · 4680B · 39a | 8.184 ms · 9807914B · 109494a | — | 7.845 ms · 8302634B · 192847a |
| recursive-fib-35 | 457.1 ms · 0B · 0a | 456.7 ms · 0B · 0a | 45.22 ms · 0B · 0a | 10.1× | 58.8 ms · 8B · 1a | 31.12 ms · 0B · 0a | 1.764 s · 312796976B · 39088167a | 2.153 s · 971008B · 3793a | 2.737 s · 375360B · 46373a | 11.13 s · 13378015568B · 149349934a | — | — |
| richards | 326.4 µs · 2384B · 48a | 364.5 µs · 2384B · 48a | 63.56 µs · 340992B · 1761a | 5.14× | — | 8.275 µs · 1248B · 22a | — | — | — | — | — | — |
| sieve | 7.807 µs · 1048B · 2a | 7.892 µs · 1048B · 2a | 715.8 ns · 1048B · 2a | 10.9× | 702.8 ns · 8B · 1a | 284.7 ns · 0B · 0a | 96.83 µs · 122504B · 1611a | 39.13 µs · 18416B · 44a | 63.94 µs · 1872B · 25a | 56.37 µs · 5704B · 30a | — | 55.03 µs · 4368B · 795a |
| sort-stress | 140.4 µs · 1072B · 4a | 139.9 µs · 1072B · 4a | 8.54 µs · 14728B · 128a | 16.4× | — | 4.204 µs · 1024B · 2a | 935.4 µs · 270945B · 19965a | 647.6 µs · 36568B · 365a | 1.283 ms · 49104B · 3621a | 1.284 ms · 23448B · 2034a | — | 664.6 µs · 17426B · 1706a |
| spectral-norm | 195 µs · 648B · 6a | 195 µs · 648B · 6a | 8.192 µs · 11536B · 82a | 23.8× | — | 3.836 µs · 576B · 3a | 1.364 ms · 571371B · 54822a | 822.7 µs · 234784B · 925a | 1.816 ms · 275337B · 33729a | 3.335 ms · 2457135B · 52718a | — | 2.858 ms · 2447962B · 74232a |
| string-build | 264 µs · 85408B · 4107a | 263.3 µs · 85408B · 4107a | 261.9 µs · 86616B · 4161a | 1.01× | — | 275.1 µs · 855889B · 5001a | 1.58 ms · 2211269B · 36101a | 1.638 ms · 1078109B · 13859a | 2.202 ms · 1147383B · 26883a | 1.641 ms · 1326241B · 24469a | — | 2.013 ms · 2360457B · 40920a |
| string-compare | 410.9 µs · 21136B · 1284a | 408 µs · 21136B · 1284a | 134.3 µs · 24160B · 1464a | 3.06× | — | 49.7 µs · 9632B · 1585a | 1.222 ms · 296281B · 20528a | 834.7 µs · 59712B · 3431a | 1.744 ms · 50744B · 3848a | 1.304 ms · 209521B · 5520a | — | 1.547 ms · 495921B · 31526a |
| struct-tree-walk | 140.4 µs · 768B · 8a | 139.3 µs · 768B · 8a | 71.8 µs · 2840B · 17a | 1.96× | — | 2.048 ns · 0B · 0a | 497.8 µs · 458378B · 5114a | 1.008 ms · 818512B · 11253a | 828.9 µs · 558960B · 6149a | 2.45 ms · 2570666B · 34797a | — | 864.3 ns · 600B · 17a |
| tail-ping-pong | 13.15 µs · 0B · 0a | 13.14 µs · 0B · 0a | 400.7 ns · 0B · 0a | 32.8× | — | 789.5 ns · 0B · 0a | 76.79 µs · 106112B · 2001a | 27.03 µs · 21856B · 85a | 83.86 µs · 13984B · 1726a | 87.52 µs · 14280B · 1731a | — | 384.3 µs · 348829B · 9016a |
| tail-sum | 13.16 µs · 0B · 0a | 13.18 µs · 0B · 0a | 550.8 ns · 2944B · 24a | 23.9× | — | 323.6 ns · 0B · 0a | 76.89 µs · 106112B · 2001a | 26.61 µs · 21856B · 85a | 85.21 µs · 13984B · 1726a | 87.57 µs · 14280B · 1731a | — | 56.94 µs · 4608B · 1017a |
| typed-array-sum | 2.848 µs · 0B · 0a | 2.857 µs · 0B · 0a | 166.8 ns · 0B · 0a | 17.1× | 185.3 ns · 8B · 1a | 2.043 ns · 0B · 0a | 31.41 µs · 94208B · 513a | 6.152 µs · 4000B · 15a | 20.48 µs · 2080B · 238a | 12.62 µs · 2496B · 246a | — | — |
| xorshift-i64 | 7.349 µs · 2104B · 5a | 7.387 µs · 2104B · 5a | 1.146 µs · 2104B · 5a | 6.41× | — | 361 ns · 0B · 0a | 72.29 µs · 107608B · 2188a | — | 683.5 µs · 467522B · 13755a | 264.4 µs · 199937B · 7772a | — | 65.18 µs · 13545B · 1317a |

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
