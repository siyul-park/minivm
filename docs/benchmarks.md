# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.686 µs · 0B · 0a | 8.421 µs · 0B · 0a | 5.374 µs · 0B · 0a | 1.62× | — | 2.281 µs · 1024B · 128a | 39.79 µs · 96289B · 388a | 20.57 µs · 14376B · 256a | 78.69 µs · 78016B · 770a | 14.36 µs · 5712B · 266a | — | 30.9 µs · 2308B · 276a |
| any-add-fused | 5.902 ms · 0B · 0a | 5.93 ms · 0B · 0a | 145.5 µs · 0B · 0a | 40.6× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.73 ms · 1600972B · 200021a |
| any-add-split | 8.284 ms · 0B · 0a | 5.929 ms · 0B · 0a | 146.6 µs · 0B · 0a | 56.5× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600949B · 200021a |
| async-gather | 206 µs · 97400B · 429a | 207.7 µs · 97400B · 429a | 213.1 µs · 166392B · 1130a | 0.967× | — | 186.4 µs · 3378B · 66a | — | 1.875 ms · 7219454B · 3249a | 1.374 ms · 777240B · 9707a | 435.1 µs · 186106B · 4529a | — | 369.7 µs · 60320B · 2660a |
| binary-trees | 1.763 ms · 768B · 8a | 1.765 ms · 768B · 8a | 610.2 µs · 768B · 8a | 2.89× | — | 298.8 µs · 201936B · 8414a | 3.97 ms · 1468185B · 62877a | 10.47 ms · 6995677B · 92703a | 9.18 ms · 5198700B · 69052a | 27.23 ms · 19457617B · 280714a | — | 30.31 ms · 15128190B · 446106a |
| branch-tree | 1.055 µs · 0B · 0a | 20.63 ns · 0B · 0a | 101.8 ns · 0B · 0a | 10.4× | 626.5 ns · 16B · 1a | 160.5 ns · 0B · 0a | 44.7 µs · 95384B · 660a | 15.18 µs · 2464B · 9a | 26.93 µs · 1992B · 196a | 24.48 µs · 2168B · 203a | — | 20.51 µs · 1640B · 219a |
| channel-pingpong | 461.9 µs · 60600B · 2081a | 465.7 µs · 60600B · 2081a | 561.7 µs · 60600B · 2081a | 0.822× | — | 190.8 µs · 261B · 3a | — | — | — | — | — | 400.6 µs · 34961B · 3117a |
| checked-sum | 5.325 ms · 0B · 0a | 4.928 ms · 0B · 0a | 238.7 µs · 0B · 0a | 22.3× | — | 87.96 µs · 0B · 0a | 16.09 ms · 4090055B · 499991a | — | 33.11 ms · 4780617B · 597520a | 18.92 ms · 3982820B · 497781a | — | 16.27 ms · 1600969B · 200022a |
| closure-counter | 5.284 µs · 64B · 2a | 5.269 µs · 64B · 2a | 933 ns · 64B · 2a | 5.66× | — | 40.13 ns · 0B · 0a | 39.03 µs · 92272B · 261a | 13.03 µs · 151B · 3a | 19.34 µs · 1264B · 13a | 82.56 µs · 58312B · 659a | — | 93.9 µs · 35628B · 922a |
| coroutine-gen | 58.02 µs · 240B · 3a | 58.09 µs · 240B · 3a | 9.678 µs · 240B · 3a | 5.99× | — | 42.93 µs · 208B · 7a | — | 325.1 µs · 149936B · 649a | 618.5 µs · 330649B · 6719a | 206.8 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.9 µs · 672B · 6a | 156.2 µs · 688B · 6a | 48.76 µs · 672B · 6a | 3.16× | — | 89.4 µs · 400B · 13a | — | 746 µs · 299928B · 1300a | 3.041 ms · 1822976B · 27767a | 1.21 ms · 772900B · 14463a | — | — |
| fannkuch | 676.4 µs · 34608B · 1442a | 667.6 µs · 34608B · 1442a | 185.3 µs · 34608B · 1442a | 3.65× | — | 35.97 µs · 17280B · 720a | 2.069 ms · 456578B · 25621a | 1.54 ms · 443136B · 1460a | 20.28 ms · 14005349B · 164946a | 3.442 ms · 1367677B · 16944a | — | 4.888 ms · 2501440B · 88439a |
| fnv1a64 | 117.8 µs · 16400B · 2049a | 117.4 µs · 16400B · 2049a | 1.144 µs · 16400B · 2049a | 103× | — | 910.8 ns · 0B · 0a | 164.2 µs · 120808B · 3838a | — | 1.519 ms · 608282B · 18475a | 407.3 µs · 162921B · 7429a | — | 154.3 µs · 17282B · 2074a |
| host-call | 79.55 µs · 0B · 0a | 80 µs · 0B · 0a | 80.59 µs · 0B · 0a | 0.987× | — | 3.312 µs · 0B · 0a | 184.4 µs · 139264B · 3073a | 132.4 µs · 22536B · 1079a | 802.2 µs · 158048B · 14585a | 107.3 µs · 14920B · 1799a | — | 590.9 µs · 340637B · 9231a |
| i64-wide-fib | 27.06 ms · 2913456B · 364178a | 20.11 ms · 1942304B · 242785a | 679.3 µs · 16B · 1a | 39.8× | — | 239.4 µs · 0B · 0a | 23.5 µs · 90520B · 52a | — | 163.8 ms · 64193352B · 1942305a | 354.8 ms · 253473104B · 4248842a | — | 132.8 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 1.008 ms · 0B · 0a | 1.008 ms · 0B · 0a | 60.48 µs · 0B · 0a | 16.7× | 99.95 µs · 8B · 1a | 34.77 µs · 0B · 0a | 2.102 ms · 319345B · 28655a | 1.957 ms · 703B · 2a | 2.54 ms · 4680B · 39a | 11.67 ms · 10158190B · 109494a | — | 25.5 ms · 13061307B · 394061a |
| iterative-fib | 931.9 ns · 0B · 0a | 929.1 ns · 0B · 0a | 97.2 ns · 0B · 0a | 9.59× | 86.1 ns · 8B · 1a | 11.9 ns · 0B · 0a | 23.31 µs · 90592B · 61a | 1.211 µs · 160B · 0a | 4.28 µs · 368B · 20a | 6.306 µs · 2448B · 88a | — | 6.164 µs · 944B · 81a |
| mandelbrot | 235.2 µs · 0B · 0a | 196.2 µs · 0B · 0a | 11.27 µs · 0B · 0a | 20.9× | — | 6.322 µs · 0B · 0a | 980.1 µs · 292345B · 25008a | 486 µs · 169408B · 661a | 8.287 ms · 5558655B · 104191a | 1.528 ms · 324978B · 23643a | — | 1.543 ms · 365397B · 22513a |
| map-churn | 2.484 ms · 786608B · 49a | 2.489 ms · 786608B · 49a | 647.5 µs · 786608B · 49a | 3.84× | — | 687.7 µs · 19024B · 5a | — | 11.55 ms · 7213795B · 6563a | 16.21 ms · 2369300B · 176707a | — | — | 55.69 ms · 24395128B · 725811a |
| map-items | 2.477 ms · 163232B · 4228a | 2.513 ms · 163232B · 4228a | 851.9 µs · 169984B · 4580a | 2.91× | — | 348 µs · 57584B · 929a | 6.585 ms · 4080463B · 69972a | — | 102.8 ms · 82246952B · 954372a | 7.423 ms · 3412908B · 134877a | — | 7.387 ms · 1747213B · 139270a |
| map-iter | 1.867 ms · 58320B · 101a | 1.861 ms · 58320B · 101a | 277.6 µs · 58320B · 101a | 6.73× | — | 535.6 µs · 19024B · 5a | — | 12.33 ms · 6177880B · 26325a | 23.47 ms · 13957112B · 201529a | — | — | 6.017 ms · 972953B · 93724a |
| map-ops | 63.99 µs · 12976B · 4a | 63.61 µs · 12976B · 4a | 11.73 µs · 12976B · 4a | 5.45× | — | 11.16 µs · 4904B · 3a | — | 281 µs · 114328B · 198a | 392.1 µs · 66728B · 4078a | — | — | 1.18 ms · 501517B · 15813a |
| map-string | 6.634 ms · 174184B · 9244a | 6.628 ms · 174184B · 9244a | 1.999 ms · 855168B · 15194a | 3.32× | — | 1.119 ms · 52632B · 2112a | 8.308 ms · 1463603B · 126292a | 9.457 ms · 967161B · 9917a | 16.29 ms · 590606B · 59508a | 8.847 ms · 1037352B · 80210a | — | 9.355 ms · 1281247B · 94104a |
| mat-mul | 326.3 µs · 6216B · 6a | 325.8 µs · 6216B · 6a | 8.75 µs · 6216B · 6a | 37.3× | — | 5.596 µs · 6144B · 3a | 1.386 ms · 431715B · 34871a | 676.9 µs · 143168B · 478a | 1.213 ms · 61304B · 537a | 1.469 ms · 90712B · 9350a | — | 919.2 µs · 36613B · 6036a |
| n-body | 512.6 µs · 504B · 14a | 428.3 µs · 504B · 14a | 18.5 µs · 504B · 14a | 27.7× | — | 7.357 µs · 0B · 0a | 1.539 ms · 386898B · 35892a | 1.27 ms · 258913B · 2002a | 3.398 ms · 658435B · 81545a | 2.508 ms · 382714B · 34975a | — | 1.756 ms · 445473B · 20669a |
| n-queens | 287.6 µs · 120B · 6a | 332.6 µs · 120B · 6a | 31.2 µs · 120B · 6a | 9.22× | — | 6.024 µs · 0B · 0a | 969.1 µs · 234865B · 17784a | 570.1 µs · 14423B · 63a | 1.098 ms · 7424B · 35a | 1.48 ms · 410345B · 5147a | — | 2.053 ms · 766002B · 33371a |
| naive-checksum | 195.1 µs · 0B · 0a | 112.2 µs · 0B · 0a | 8.704 µs · 0B · 0a | 22.4× | — | 2.759 µs · 0B · 0a | 629.9 µs · 235753B · 18206a | 481.8 µs · 174767B · 682a | 897.6 µs · 155641B · 19402a | 812.3 µs · 163817B · 20409a | — | 310.8 µs · 8977B · 2071a |
| parallel-fanout | 2.54 ms · 30280B · 461a | 2.448 ms · 30280B · 461a | 375.9 µs · 30280B · 461a | 6.76× | — | 263.5 µs · 432B · 10a | 39.61 ms · 10262770B · 1271576a | 29.7 ms · 12562176B · 49071a | 56.59 ms · 10460901B · 1307575a | 48.79 ms · 10461931B · 1307592a | — | 9.984 ms · 1056096B · 262412a |
| permutation-flips | 107.4 µs · 7680B · 128a | 107.7 µs · 7680B · 128a | 15.79 µs · 7680B · 128a | 6.8× | — | 1.88 ns · 0B · 0a | 569.2 µs · 292857B · 9856a | 235.4 µs · 78807B · 451a | 527.4 µs · 122504B · 765a | 502.8 µs · 111976B · 2368a | — | 1.052 µs · 528B · 13a |
| recursive-fib-20 | 616.3 µs · 0B · 0a | 620.7 µs · 0B · 0a | 47.2 µs · 0B · 0a | 13.1× | 42.78 µs · 8B · 1a | 21.48 µs · 0B · 0a | 1.981 ms · 319346B · 28655a | 2.17 ms · 704B · 2a | 3.008 ms · 4680B · 39a | 11.8 ms · 9807907B · 109494a | — | 11.03 ms · 8302698B · 192848a |
| recursive-fib-35 | 834.2 ms · 0B · 0a | 902 ms · 0B · 0a | 63.98 ms · 0B · 0a | 13× | 58.26 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.649 s · 312797440B · 39088167a | 3.008 s · 971008B · 3793a | 4.048 s · 375360B · 46373a | 15.88 s · 13378017536B · 149349974a | — | — |
| sieve | 16.02 µs · 1048B · 2a | 15.76 µs · 1048B · 2a | 919.8 ns · 1048B · 2a | 17.4× | 1.014 µs · 8B · 1a | 350.8 ns · 0B · 0a | 139.9 µs · 122504B · 1611a | 50.32 µs · 18415B · 44a | 84.31 µs · 1872B · 25a | 77.42 µs · 5704B · 30a | — | 81.69 µs · 4368B · 795a |
| sort-stress | 395 µs · 5136B · 512a | 377.9 µs · 5136B · 512a | 12.74 µs · 5136B · 512a | 31× | — | 5.808 µs · 1024B · 2a | 1.312 ms · 270945B · 19965a | 846.6 µs · 36567B · 365a | 1.789 ms · 49104B · 3621a | 1.772 ms · 23448B · 2034a | — | 923.1 µs · 17473B · 1708a |
| spectral-norm | 437.9 µs · 648B · 6a | 354.7 µs · 648B · 6a | 8.252 µs · 648B · 6a | 53.1× | — | 7.056 µs · 576B · 3a | 2.115 ms · 571371B · 54822a | 1.082 ms · 234784B · 925a | 2.509 ms · 275337B · 33729a | 4.749 ms · 2457135B · 52718a | — | 4.297 ms · 2448012B · 74233a |
| string-build | 634.5 µs · 85408B · 4107a | 624.3 µs · 85408B · 4107a | 522.2 µs · 85408B · 4107a | 1.22× | — | 349.2 µs · 855888B · 5001a | 2.45 ms · 2211271B · 36101a | 2.303 ms · 1078111B · 13859a | 3.199 ms · 1147383B · 26883a | 2.554 ms · 1326242B · 24469a | — | 3.122 ms · 2372785B · 41432a |
| string-compare | 1.028 ms · 21136B · 1284a | 1.027 ms · 21136B · 1284a | 203.8 µs · 21136B · 1284a | 5.04× | — | 64.73 µs · 9632B · 1585a | 1.684 ms · 296281B · 20528a | 1.128 ms · 59712B · 3431a | 2.324 ms · 50744B · 3848a | 1.84 ms · 209521B · 5520a | — | 2.379 ms · 503608B · 31846a |
| struct-tree-walk | 265.5 µs · 768B · 8a | 266 µs · 768B · 8a | 111.1 µs · 768B · 8a | 2.39× | — | 1.899 ns · 0B · 0a | 653.6 µs · 458378B · 5114a | 1.385 ms · 818512B · 11253a | 1.102 ms · 558961B · 6149a | 3.445 ms · 2570660B · 34797a | — | 1.248 µs · 600B · 17a |
| tail-ping-pong | 22.08 µs · 0B · 0a | 22.08 µs · 0B · 0a | 475.4 ns · 0B · 0a | 46.4× | — | 891.1 ns · 0B · 0a | 108.1 µs · 106112B · 2001a | 35.85 µs · 21856B · 85a | 113.1 µs · 13984B · 1726a | 119.4 µs · 14280B · 1731a | — | 557.5 µs · 348832B · 9016a |
| tail-sum | 21.98 µs · 0B · 0a | 22 µs · 0B · 0a | 665.9 ns · 0B · 0a | 33× | — | 301 ns · 0B · 0a | 109.2 µs · 106112B · 2001a | 36.44 µs · 21855B · 85a | 113.9 µs · 13984B · 1726a | 120.4 µs · 14280B · 1731a | — | 84.54 µs · 4608B · 1017a |
| typed-array-sum | 5.968 µs · 0B · 0a | 5.941 µs · 0B · 0a | 277.1 ns · 0B · 0a | 21.5× | 262.3 ns · 8B · 1a | 1.876 ns · 0B · 0a | 44.65 µs · 94208B · 513a | 8.767 µs · 4000B · 15a | 27.43 µs · 2080B · 238a | 17.54 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108.6 µs · 18424B · 2046a | 108.7 µs · 18424B · 2046a | 1.341 µs · 18424B · 2046a | 81× | — | 361.2 ns · 0B · 0a | 104 µs · 107608B · 2188a | — | 1.044 ms · 447268B · 12736a | 436.7 µs · 199938B · 7772a | — | 102.3 µs · 13545B · 1317a |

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
