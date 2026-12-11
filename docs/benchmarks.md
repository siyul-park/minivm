# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.573 µs · 0B · 0a | 8.563 µs · 0B · 0a | 5.227 µs · 0B · 0a | 1.64× | — | 1.677 µs · 1024B · 128a | 35.27 µs · 96288B · 388a | 17.67 µs · 14376B · 256a | 73 µs · 78016B · 770a | 12.17 µs · 5712B · 266a | — | 30.15 µs · 2308B · 276a |
| any-add-fused | 5.907 ms · 0B · 0a | 5.925 ms · 0B · 0a | 145 µs · 0B · 0a | 40.7× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.36 ms · 1600939B · 200021a |
| any-add-split | 8.379 ms · 0B · 0a | 5.929 ms · 0B · 0a | 145 µs · 0B · 0a | 57.8× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.36 ms · 1600970B · 200021a |
| async-gather | 214.3 µs · 97400B · 429a | 212 µs · 97400B · 429a | 215.4 µs · 172200B · 1120a | 0.995× | — | 181.4 µs · 3379B · 66a | — | 1.952 ms · 7219452B · 3249a | 1.406 ms · 777237B · 9707a | 426.5 µs · 186106B · 4529a | — | 382 µs · 58783B · 2596a |
| binary-trees | 1.74 ms · 768B · 8a | 1.734 ms · 768B · 8a | 582.2 µs · 768B · 8a | 2.99× | — | 244.2 µs · 201936B · 8414a | 3.607 ms · 1468185B · 62877a | 10.1 ms · 6995677B · 92703a | 9.024 ms · 5198698B · 69052a | 26.31 ms · 19457591B · 280714a | — | 27 ms · 14926207B · 437692a |
| branch-tree | 970.8 ns · 0B · 0a | 21.9 ns · 0B · 0a | 98.47 ns · 0B · 0a | 9.86× | 625 ns · 16B · 1a | 164.7 ns · 0B · 0a | 44.8 µs · 95384B · 660a | 15.05 µs · 2463B · 9a | 25.94 µs · 1992B · 196a | 23.63 µs · 2168B · 203a | — | 20.34 µs · 1640B · 219a |
| channel-pingpong | 460 µs · 60600B · 2081a | 463.4 µs · 60600B · 2081a | 552.5 µs · 60600B · 2081a | 0.833× | — | 184.9 µs · 261B · 3a | — | — | — | — | — | 384 µs · 34961B · 3117a |
| checked-sum | 5.244 ms · 0B · 0a | 4.874 ms · 0B · 0a | 238.9 µs · 0B · 0a | 22× | — | 87.95 µs · 0B · 0a | 14.07 ms · 4090058B · 499991a | — | 29.75 ms · 4780621B · 597520a | 16.62 ms · 3982820B · 497781a | — | 15.78 ms · 1600958B · 200022a |
| closure-counter | 5.233 µs · 64B · 2a | 5.203 µs · 64B · 2a | 891.7 ns · 64B · 2a | 5.87× | — | 40.48 ns · 0B · 0a | 38.69 µs · 92272B · 261a | 12.7 µs · 151B · 3a | 19.27 µs · 1264B · 13a | 79.79 µs · 58312B · 659a | — | 85.03 µs · 35628B · 922a |
| coroutine-gen | 57.14 µs · 240B · 3a | 57.11 µs · 240B · 3a | 9.613 µs · 240B · 3a | 5.94× | — | 42.27 µs · 208B · 7a | — | 342.5 µs · 149936B · 649a | 623.4 µs · 330650B · 6719a | 204.5 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 152.8 µs · 672B · 6a | 153.4 µs · 688B · 6a | 48.49 µs · 672B · 6a | 3.15× | — | 88.55 µs · 400B · 13a | — | 734.4 µs · 299927B · 1300a | 3.02 ms · 1822978B · 27767a | 1.187 ms · 772901B · 14463a | — | — |
| fannkuch | 655.3 µs · 34608B · 1442a | 617.4 µs · 34608B · 1442a | 167.9 µs · 34608B · 1442a | 3.9× | — | 33.51 µs · 17280B · 720a | 1.925 ms · 456578B · 25621a | 1.557 ms · 443135B · 1460a | 19.81 ms · 14005343B · 164946a | 3.435 ms · 1367680B · 16944a | — | 4.638 ms · 2501419B · 88439a |
| fnv1a64 | 109.6 µs · 16400B · 2049a | 109.6 µs · 16400B · 2049a | 1.104 µs · 16400B · 2049a | 99.3× | — | 902.3 ns · 0B · 0a | 157.3 µs · 120808B · 3838a | — | 1.425 ms · 649043B · 20522a | 368.6 µs · 162921B · 7429a | — | 152.7 µs · 17282B · 2074a |
| host-call | 78.83 µs · 0B · 0a | 79.06 µs · 0B · 0a | 78.75 µs · 0B · 0a | 1× | — | 3.311 µs · 0B · 0a | 173.3 µs · 139264B · 3073a | 128.1 µs · 22536B · 1079a | 733.9 µs · 158048B · 14585a | 103.4 µs · 14920B · 1799a | — | 551.5 µs · 340636B · 9231a |
| i64-wide-fib | 25.61 ms · 2913456B · 364178a | 19.8 ms · 1942304B · 242785a | 679.2 µs · 16B · 1a | 37.7× | — | 239.2 µs · 0B · 0a | 22.98 µs · 90520B · 52a | — | 150.6 ms · 64192904B · 1942303a | 351.9 ms · 253473280B · 4248843a | — | 128.9 ms · 98686560B · 2138708a |
| indirect-recursive-fib | 1.043 ms · 0B · 0a | 1.001 ms · 0B · 0a | 60.51 µs · 0B · 0a | 17.2× | 100 µs · 8B · 1a | 34.87 µs · 0B · 0a | 1.879 ms · 319345B · 28655a | 1.938 ms · 704B · 2a | 2.541 ms · 4680B · 39a | 11.75 ms · 10158182B · 109494a | — | 22.48 ms · 12535908B · 372170a |
| iterative-fib | 920.1 ns · 0B · 0a | 910.3 ns · 0B · 0a | 101.6 ns · 0B · 0a | 9.06× | 83.79 ns · 8B · 1a | 11.82 ns · 0B · 0a | 25.7 µs · 90592B · 61a | 1.16 µs · 160B · 0a | 4.198 µs · 368B · 20a | 5.722 µs · 2448B · 88a | — | 6.134 µs · 944B · 81a |
| mandelbrot | 218.6 µs · 0B · 0a | 181.5 µs · 0B · 0a | 11.26 µs · 0B · 0a | 19.4× | — | 6.323 µs · 0B · 0a | 862 µs · 292345B · 25008a | 485.1 µs · 169408B · 661a | 8.211 ms · 5558646B · 104191a | 1.446 ms · 324978B · 23643a | — | 1.497 ms · 365396B · 22513a |
| map-churn | 2.463 ms · 786608B · 49a | 2.456 ms · 786608B · 49a | 660.9 µs · 786608B · 49a | 3.73× | — | 678.9 µs · 19024B · 5a | — | 12.2 ms · 7213790B · 6563a | 14.96 ms · 2369293B · 176707a | — | — | 45.9 ms · 23233884B · 677427a |
| map-items | 2.423 ms · 163232B · 4228a | 2.425 ms · 163232B · 4228a | 771.4 µs · 169984B · 4580a | 3.14× | — | 352.4 µs · 57584B · 929a | 6.128 ms · 4080457B · 69972a | — | 98.08 ms · 82246940B · 954372a | 6.762 ms · 3412740B · 134876a | — | 6.667 ms · 1722593B · 138246a |
| map-iter | 1.867 ms · 58320B · 101a | 1.86 ms · 58320B · 101a | 276.1 µs · 58320B · 101a | 6.76× | — | 537.8 µs · 19024B · 5a | — | 12.5 ms · 6177865B · 26325a | 22.45 ms · 13957112B · 201529a | — | — | 5.735 ms · 942212B · 92444a |
| map-ops | 62.58 µs · 12976B · 4a | 62.55 µs · 12976B · 4a | 11.74 µs · 12976B · 4a | 5.33× | — | 10.83 µs · 4904B · 3a | — | 278.9 µs · 114327B · 198a | 375.3 µs · 66728B · 4078a | — | — | 1.03 ms · 478473B · 14853a |
| map-string | 6.589 ms · 174184B · 9244a | 6.603 ms · 174184B · 9244a | 1.928 ms · 673992B · 12525a | 3.42× | — | 1.039 ms · 52632B · 2112a | 7.428 ms · 1463603B · 126292a | 9.243 ms · 967099B · 9917a | 15.78 ms · 590606B · 59508a | 8.51 ms · 1037343B · 80210a | — | 8.905 ms · 1225912B · 91800a |
| mat-mul | 316.4 µs · 6216B · 6a | 316 µs · 6216B · 6a | 8.785 µs · 6216B · 6a | 36× | — | 5.417 µs · 6144B · 3a | 1.219 ms · 431715B · 34871a | 665.5 µs · 143168B · 478a | 1.208 ms · 61304B · 537a | 1.44 ms · 90713B · 9350a | — | 908.5 µs · 36615B · 6036a |
| n-body | 495.8 µs · 504B · 14a | 406 µs · 504B · 14a | 18.36 µs · 504B · 14a | 27× | — | 7.366 µs · 0B · 0a | 1.349 ms · 386898B · 35892a | 1.196 ms · 258913B · 2002a | 3.127 ms · 658436B · 81545a | 2.331 ms · 382715B · 34975a | — | 1.689 ms · 421223B · 19659a |
| n-queens | 287.5 µs · 120B · 6a | 330.4 µs · 120B · 6a | 31.09 µs · 120B · 6a | 9.25× | — | 5.955 µs · 0B · 0a | 881 µs · 234865B · 17784a | 566 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.443 ms · 410345B · 5147a | — | 1.964 ms · 765992B · 33371a |
| naive-checksum | 192.3 µs · 0B · 0a | 109.3 µs · 0B · 0a | 8.721 µs · 0B · 0a | 22× | — | 2.759 µs · 0B · 0a | 579.1 µs · 235753B · 18206a | 478.7 µs · 174767B · 682a | 850.6 µs · 155641B · 19402a | 746.7 µs · 163817B · 20409a | — | 306.8 µs · 8977B · 2071a |
| parallel-fanout | 2.424 ms · 30280B · 461a | 2.403 ms · 30328B · 461a | 370.4 µs · 30280B · 461a | 6.54× | — | 257.6 µs · 432B · 10a | 35.25 ms · 10262771B · 1271576a | 29.59 ms · 12562176B · 49071a | 51.4 ms · 10460912B · 1307575a | 43.08 ms · 10461933B · 1307592a | — | 9.938 ms · 1055914B · 262404a |
| permutation-flips | 105.5 µs · 7680B · 128a | 105.4 µs · 7680B · 128a | 14.9 µs · 7680B · 128a | 7.08× | — | 1.898 ns · 0B · 0a | 524.3 µs · 292857B · 9856a | 229.6 µs · 78808B · 451a | 533.6 µs · 122504B · 765a | 478.7 µs · 111976B · 2368a | — | 989.1 ns · 528B · 13a |
| recursive-fib-20 | 606.9 µs · 0B · 0a | 614.1 µs · 0B · 0a | 47.11 µs · 0B · 0a | 12.9× | 42.71 µs · 8B · 1a | 21.58 µs · 0B · 0a | 1.752 ms · 319345B · 28655a | 2.11 ms · 704B · 2a | 2.945 ms · 4680B · 39a | 11.77 ms · 9807909B · 109494a | — | 10.76 ms · 8302677B · 192848a |
| recursive-fib-35 | 822.5 ms · 0B · 0a | 835.9 ms · 0B · 0a | 63.94 ms · 0B · 0a | 12.9× | 58.18 ms · 8B · 1a | 29.17 ms · 0B · 0a | 2.341 s · 312797216B · 39088167a | 2.884 s · 971008B · 3793a | 4.001 s · 375360B · 46373a | 15.66 s · 13378016976B · 149349955a | — | — |
| sieve | 15.7 µs · 1048B · 2a | 15.56 µs · 1048B · 2a | 922.3 ns · 1048B · 2a | 17× | 1.03 µs · 8B · 1a | 353.1 ns · 0B · 0a | 135.9 µs · 122504B · 1611a | 50.66 µs · 18416B · 44a | 83.97 µs · 1872B · 25a | 77.51 µs · 5704B · 30a | — | 80.51 µs · 4368B · 795a |
| sort-stress | 392.3 µs · 5136B · 512a | 375.7 µs · 5136B · 512a | 12.65 µs · 5136B · 512a | 31× | — | 5.814 µs · 1024B · 2a | 1.242 ms · 270945B · 19965a | 834.7 µs · 36568B · 365a | 1.789 ms · 49104B · 3621a | 1.8 ms · 23448B · 2034a | — | 909.7 µs · 17425B · 1706a |
| spectral-norm | 431.3 µs · 648B · 6a | 344.5 µs · 648B · 6a | 8.205 µs · 648B · 6a | 52.6× | — | 7.054 µs · 576B · 3a | 1.912 ms · 571371B · 54822a | 1.072 ms · 234784B · 925a | 2.509 ms · 275337B · 33729a | 4.649 ms · 2457133B · 52718a | — | 4.308 ms · 2447971B · 74232a |
| string-build | 608.7 µs · 85408B · 4107a | 597.6 µs · 85408B · 4107a | 493.1 µs · 85408B · 4107a | 1.23× | — | 355.1 µs · 855889B · 5001a | 2.242 ms · 2211273B · 36101a | 2.255 ms · 1078109B · 13859a | 3.162 ms · 1147383B · 26883a | 2.425 ms · 1326240B · 24469a | — | 3.007 ms · 2360477B · 40920a |
| string-compare | 1.017 ms · 21136B · 1284a | 1.016 ms · 21136B · 1284a | 194 µs · 21136B · 1284a | 5.24× | — | 58.94 µs · 9632B · 1585a | 1.626 ms · 296281B · 20528a | 1.099 ms · 59712B · 3431a | 2.303 ms · 50744B · 3848a | 1.792 ms · 209521B · 5520a | — | 2.306 ms · 495927B · 31526a |
| struct-tree-walk | 261.7 µs · 768B · 8a | 262.7 µs · 768B · 8a | 105.9 µs · 768B · 8a | 2.47× | — | 1.877 ns · 0B · 0a | 625.2 µs · 458378B · 5114a | 1.321 ms · 818512B · 11253a | 1.084 ms · 558961B · 6149a | 3.354 ms · 2570660B · 34797a | — | 1.258 µs · 600B · 17a |
| tail-ping-pong | 21.87 µs · 0B · 0a | 21.92 µs · 0B · 0a | 465.8 ns · 0B · 0a | 47× | — | 891.2 ns · 0B · 0a | 105.1 µs · 106112B · 2001a | 35.94 µs · 21855B · 85a | 109 µs · 13984B · 1726a | 112.2 µs · 14280B · 1731a | — | 587.3 µs · 348830B · 9016a |
| tail-sum | 21.88 µs · 0B · 0a | 22.47 µs · 0B · 0a | 671 ns · 0B · 0a | 32.6× | — | 300.9 ns · 0B · 0a | 104.8 µs · 106112B · 2001a | 36.4 µs · 21856B · 85a | 110.9 µs · 13984B · 1726a | 113.7 µs · 14280B · 1731a | — | 82.49 µs · 4608B · 1017a |
| typed-array-sum | 5.85 µs · 0B · 0a | 5.898 µs · 0B · 0a | 275.3 ns · 0B · 0a | 21.2× | 261.4 ns · 8B · 1a | 1.89 ns · 0B · 0a | 42.34 µs · 94208B · 513a | 8.413 µs · 4000B · 15a | 26.73 µs · 2080B · 238a | 17.06 µs · 2496B · 246a | — | — |
| xorshift-i64 | 102.7 µs · 18424B · 2046a | 103.4 µs · 18424B · 2046a | 1.261 µs · 18424B · 2046a | 81.4× | — | 360.2 ns · 0B · 0a | 98.77 µs · 107608B · 2188a | — | 988.3 µs · 467522B · 13755a | 397.6 µs · 199938B · 7772a | — | 101.2 µs · 13545B · 1317a |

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
