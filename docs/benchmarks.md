# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.588 µs · 0B · 0a | 8.642 µs · 0B · 0a | 5.291 µs · 0B · 0a | 1.62× | — | 1.623 µs · 1024B · 128a | 34.91 µs · 96288B · 388a | 16.85 µs · 14376B · 256a | 70.03 µs · 78016B · 770a | 11.96 µs · 5712B · 266a | — | 30.33 µs · 2308B · 276a |
| any-add-fused | 5.936 ms · 0B · 0a | 5.928 ms · 0B · 0a | 144.5 µs · 0B · 0a | 41.1× | — | 42.88 µs · 0B · 0a | — | — | — | — | — | 14.3 ms · 1600934B · 200021a |
| any-add-split | 8.359 ms · 0B · 0a | 5.928 ms · 0B · 0a | 145.7 µs · 0B · 0a | 57.4× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.32 ms · 1600942B · 200021a |
| async-gather | 214 µs · 97400B · 429a | 217.8 µs · 97400B · 429a | 216.6 µs · 172128B · 1531a | 0.988× | — | 169.8 µs · 3377B · 66a | — | 1.983 ms · 7219451B · 3249a | 1.36 ms · 777236B · 9707a | 410.5 µs · 186106B · 4529a | — | 377.5 µs · 58783B · 2596a |
| binary-trees | 1.723 ms · 768B · 8a | 1.719 ms · 768B · 8a | 584.2 µs · 768B · 8a | 2.95× | — | 240.8 µs · 201936B · 8414a | 3.599 ms · 1468184B · 62877a | 10.02 ms · 6995676B · 92703a | 8.853 ms · 5198700B · 69052a | 25.48 ms · 19457585B · 280714a | — | 27.04 ms · 14926206B · 437692a |
| branch-tree | 1.001 µs · 0B · 0a | 18.37 ns · 0B · 0a | 97.6 ns · 0B · 0a | 10.3× | 622.1 ns · 16B · 1a | 165.1 ns · 0B · 0a | 42.71 µs · 95385B · 660a | 15.15 µs · 2464B · 9a | 25.78 µs · 1992B · 196a | 23.54 µs · 2168B · 203a | — | 20.33 µs · 1640B · 219a |
| channel-pingpong | 466.4 µs · 60600B · 2081a | 466.8 µs · 60600B · 2081a | 557 µs · 60600B · 2081a | 0.837× | — | 182.3 µs · 262B · 3a | — | — | — | — | — | 379.8 µs · 34964B · 3117a |
| checked-sum | 5.231 ms · 0B · 0a | 4.868 ms · 0B · 0a | 238.6 µs · 0B · 0a | 21.9× | — | 87.95 µs · 0B · 0a | 14.64 ms · 4090059B · 499991a | — | 30.17 ms · 4780612B · 597520a | 17.15 ms · 3982820B · 497781a | — | 15.76 ms · 1600994B · 200022a |
| closure-counter | 5.246 µs · 64B · 2a | 5.231 µs · 64B · 2a | 890.5 ns · 64B · 2a | 5.89× | — | 40.45 ns · 0B · 0a | 38.65 µs · 92272B · 261a | 12.71 µs · 151B · 3a | 19.04 µs · 1264B · 13a | 79.5 µs · 58312B · 659a | — | 86 µs · 35628B · 922a |
| coroutine-gen | 55.82 µs · 240B · 3a | 56.01 µs · 240B · 3a | 9.605 µs · 240B · 3a | 5.81× | — | 43.3 µs · 208B · 7a | — | 328.6 µs · 149936B · 649a | 609.5 µs · 330649B · 6719a | 202 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.9 µs · 672B · 6a | 152 µs · 688B · 6a | 48.49 µs · 672B · 6a | 3.09× | — | 87.27 µs · 400B · 13a | — | 770.2 µs · 299927B · 1300a | 3.043 ms · 1822976B · 27767a | 1.167 ms · 772900B · 14463a | — | — |
| fannkuch | 658.2 µs · 34608B · 1442a | 622.6 µs · 34608B · 1442a | 168.9 µs · 34608B · 1442a | 3.9× | — | 33.76 µs · 17280B · 720a | 1.93 ms · 456578B · 25621a | 1.559 ms · 443136B · 1460a | 19.2 ms · 14005331B · 164946a | 3.407 ms · 1367677B · 16944a | — | 4.622 ms · 2501394B · 88439a |
| fnv1a64 | 110.7 µs · 16400B · 2049a | 110.7 µs · 16400B · 2049a | 1.114 µs · 16400B · 2049a | 99.4× | — | 902.5 ns · 0B · 0a | 158.7 µs · 120808B · 3838a | — | 1.435 ms · 649043B · 20522a | 371.6 µs · 162921B · 7429a | — | 152.2 µs · 17282B · 2074a |
| host-call | 77.85 µs · 0B · 0a | 77.93 µs · 0B · 0a | 78.03 µs · 0B · 0a | 0.998× | — | 3.312 µs · 0B · 0a | 170.9 µs · 139264B · 3073a | 129 µs · 22536B · 1079a | 761.4 µs · 158048B · 14585a | 106.1 µs · 14920B · 1799a | — | 556.5 µs · 340634B · 9231a |
| i64-wide-fib | 25.71 ms · 2913456B · 364178a | 19.57 ms · 1942304B · 242785a | 680.3 µs · 16B · 1a | 37.8× | — | 239.4 µs · 0B · 0a | 23.4 µs · 90520B · 52a | — | 150.1 ms · 64192920B · 1942303a | 340 ms · 253472672B · 4248840a | — | 127.8 ms · 98686544B · 2138708a |
| indirect-recursive-fib | 1.007 ms · 0B · 0a | 1.003 ms · 0B · 0a | 60.51 µs · 0B · 0a | 16.6× | 99.16 µs · 8B · 1a | 35.08 µs · 0B · 0a | 1.889 ms · 319346B · 28655a | 1.951 ms · 703B · 2a | 2.518 ms · 4680B · 39a | 11.38 ms · 10158188B · 109494a | — | 22.28 ms · 12535898B · 372170a |
| iterative-fib | 914.1 ns · 0B · 0a | 909.6 ns · 0B · 0a | 96.57 ns · 0B · 0a | 9.47× | 83.38 ns · 8B · 1a | 11.82 ns · 0B · 0a | 23.06 µs · 90592B · 61a | 1.173 µs · 160B · 0a | 4.196 µs · 368B · 20a | 5.748 µs · 2448B · 88a | — | 6.111 µs · 944B · 81a |
| mandelbrot | 220 µs · 0B · 0a | 181 µs · 0B · 0a | 11.24 µs · 0B · 0a | 19.6× | — | 6.32 µs · 0B · 0a | 879.3 µs · 292345B · 25008a | 482 µs · 169407B · 661a | 7.877 ms · 5558654B · 104191a | 1.456 ms · 324978B · 23643a | — | 1.5 ms · 365398B · 22513a |
| map-churn | 2.49 ms · 786608B · 49a | 2.479 ms · 786608B · 49a | 648.5 µs · 786608B · 49a | 3.84× | — | 678.3 µs · 19024B · 5a | — | 11.91 ms · 7213784B · 6563a | 14.91 ms · 2369301B · 176707a | — | — | 46.98 ms · 23233868B · 677427a |
| map-items | 2.445 ms · 163232B · 4228a | 2.444 ms · 163232B · 4228a | 781.8 µs · 169984B · 4580a | 3.13× | — | 351 µs · 57584B · 929a | 5.991 ms · 4080459B · 69972a | — | 96.35 ms · 82246884B · 954372a | 6.743 ms · 3412741B · 134876a | — | 6.617 ms · 1722586B · 138246a |
| map-iter | 1.888 ms · 58320B · 101a | 1.882 ms · 58320B · 101a | 276.4 µs · 58320B · 101a | 6.83× | — | 538 µs · 19024B · 5a | — | 12.22 ms · 6177861B · 26325a | 22.23 ms · 13957122B · 201529a | — | — | 5.718 ms · 942217B · 92444a |
| map-ops | 62.34 µs · 12976B · 4a | 62.19 µs · 12976B · 4a | 11.66 µs · 12976B · 4a | 5.34× | — | 10.82 µs · 4904B · 3a | — | 278.9 µs · 114327B · 198a | 366.8 µs · 66728B · 4078a | — | — | 1.03 ms · 478472B · 14853a |
| map-string | 6.563 ms · 174184B · 9244a | 6.576 ms · 174184B · 9244a | 1.92 ms · 399624B · 9945a | 3.42× | — | 1.035 ms · 52632B · 2112a | 7.381 ms · 1463604B · 126292a | 9.311 ms · 967100B · 9917a | 15.58 ms · 590597B · 59508a | 8.45 ms · 1037339B · 80210a | — | 8.874 ms · 1225925B · 91800a |
| mat-mul | 317.2 µs · 6216B · 6a | 317.2 µs · 6216B · 6a | 8.761 µs · 6216B · 6a | 36.2× | — | 5.36 µs · 6144B · 3a | 1.188 ms · 431714B · 34871a | 663.3 µs · 143168B · 478a | 1.206 ms · 61304B · 537a | 1.435 ms · 90713B · 9350a | — | 906.8 µs · 36612B · 6036a |
| n-body | 492.9 µs · 504B · 14a | 405.7 µs · 504B · 14a | 18.24 µs · 504B · 14a | 27× | — | 7.368 µs · 0B · 0a | 1.357 ms · 386898B · 35892a | 1.204 ms · 258913B · 2002a | 3.261 ms · 658435B · 81545a | 2.384 ms · 382715B · 34975a | — | 1.685 ms · 421216B · 19659a |
| n-queens | 287.1 µs · 120B · 6a | 329.6 µs · 120B · 6a | 31.18 µs · 120B · 6a | 9.21× | — | 5.954 µs · 0B · 0a | 894 µs · 234865B · 17784a | 566.9 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.431 ms · 410346B · 5147a | — | 1.97 ms · 766002B · 33371a |
| naive-checksum | 190.6 µs · 0B · 0a | 109.2 µs · 0B · 0a | 8.701 µs · 0B · 0a | 21.9× | — | 2.759 µs · 0B · 0a | 569.6 µs · 235753B · 18206a | 481.2 µs · 174768B · 682a | 823.8 µs · 155640B · 19402a | 733.5 µs · 163817B · 20409a | — | 305.6 µs · 8977B · 2071a |
| parallel-fanout | 2.425 ms · 30280B · 461a | 2.433 ms · 30280B · 461a | 379.1 µs · 30280B · 461a | 6.4× | — | 259.3 µs · 432B · 10a | 36.46 ms · 10262760B · 1271576a | 29.72 ms · 12562176B · 49071a | 50.19 ms · 10460901B · 1307575a | 43.45 ms · 10461922B · 1307592a | — | 10.02 ms · 1055914B · 262404a |
| permutation-flips | 105.7 µs · 7680B · 128a | 105.8 µs · 7680B · 128a | 15 µs · 7680B · 128a | 7.05× | — | 1.876 ns · 0B · 0a | 553.8 µs · 292857B · 9856a | 233.9 µs · 78808B · 451a | 539.2 µs · 122504B · 765a | 489.1 µs · 111976B · 2368a | — | 987.9 ns · 528B · 13a |
| recursive-fib-20 | 638.4 µs · 0B · 0a | 614 µs · 0B · 0a | 47.16 µs · 0B · 0a | 13.5× | 42.77 µs · 8B · 1a | 21.59 µs · 0B · 0a | 1.772 ms · 319345B · 28655a | 2.135 ms · 704B · 2a | 2.933 ms · 4680B · 39a | 11.57 ms · 9807909B · 109494a | — | 10.56 ms · 8302688B · 192848a |
| recursive-fib-35 | 826.6 ms · 0B · 0a | 836.5 ms · 0B · 0a | 63.94 ms · 0B · 0a | 12.9× | 58.23 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.321 s · 312797168B · 39088167a | 3.06 s · 971008B · 3793a | 3.991 s · 375360B · 46373a | 15.21 s · 13378016992B · 149349959a | — | — |
| sieve | 15.48 µs · 1048B · 2a | 15.54 µs · 1048B · 2a | 919 ns · 1048B · 2a | 16.8× | 1.018 µs · 8B · 1a | 353 ns · 0B · 0a | 132.5 µs · 122504B · 1611a | 50.63 µs · 18416B · 44a | 83.73 µs · 1872B · 25a | 77.44 µs · 5704B · 30a | — | 80.83 µs · 4368B · 795a |
| sort-stress | 393 µs · 5136B · 512a | 376.8 µs · 5136B · 512a | 12.6 µs · 5136B · 512a | 31.2× | — | 5.826 µs · 1024B · 2a | 1.188 ms · 270945B · 19965a | 834.7 µs · 36568B · 365a | 1.782 ms · 49104B · 3621a | 1.792 ms · 23448B · 2034a | — | 915.3 µs · 17425B · 1706a |
| spectral-norm | 415.7 µs · 648B · 6a | 342 µs · 648B · 6a | 8.189 µs · 648B · 6a | 50.8× | — | 7.045 µs · 576B · 3a | 1.79 ms · 571371B · 54822a | 1.066 ms · 234784B · 925a | 2.369 ms · 275337B · 33729a | 4.587 ms · 2457135B · 52718a | — | 3.959 ms · 2447954B · 74232a |
| string-build | 589.1 µs · 85408B · 4107a | 576.2 µs · 85408B · 4107a | 472.5 µs · 85408B · 4107a | 1.25× | — | 356.1 µs · 855888B · 5001a | 2.271 ms · 2211272B · 36101a | 2.242 ms · 1078109B · 13859a | 3.092 ms · 1147383B · 26883a | 2.395 ms · 1326243B · 24469a | — | 2.911 ms · 2360474B · 40920a |
| string-compare | 1.016 ms · 21136B · 1284a | 1.014 ms · 21136B · 1284a | 192.7 µs · 21136B · 1284a | 5.27× | — | 56.91 µs · 9632B · 1585a | 1.578 ms · 296281B · 20528a | 1.101 ms · 59712B · 3431a | 2.296 ms · 50744B · 3848a | 1.816 ms · 209521B · 5520a | — | 2.234 ms · 495927B · 31526a |
| struct-tree-walk | 260 µs · 768B · 8a | 261 µs · 768B · 8a | 105.9 µs · 768B · 8a | 2.45× | — | 1.889 ns · 0B · 0a | 618.7 µs · 458378B · 5114a | 1.301 ms · 818513B · 11253a | 1.062 ms · 558962B · 6149a | 3.211 ms · 2570664B · 34797a | — | 1.158 µs · 600B · 17a |
| tail-ping-pong | 21.82 µs · 0B · 0a | 21.87 µs · 0B · 0a | 461.4 ns · 0B · 0a | 47.3× | — | 890.9 ns · 0B · 0a | 102.8 µs · 106112B · 2001a | 35.78 µs · 21856B · 85a | 108.2 µs · 13984B · 1726a | 113.5 µs · 14280B · 1731a | — | 537.2 µs · 348831B · 9016a |
| tail-sum | 21.89 µs · 0B · 0a | 21.92 µs · 0B · 0a | 666.5 ns · 0B · 0a | 32.8× | — | 300.8 ns · 0B · 0a | 103.5 µs · 106112B · 2001a | 35.91 µs · 21855B · 85a | 108.8 µs · 13984B · 1726a | 113.1 µs · 14280B · 1731a | — | 82.9 µs · 4608B · 1017a |
| typed-array-sum | 5.835 µs · 0B · 0a | 5.842 µs · 0B · 0a | 275.5 ns · 0B · 0a | 21.2× | 257.1 ns · 8B · 1a | 1.875 ns · 0B · 0a | 42.27 µs · 94208B · 513a | 8.362 µs · 4000B · 15a | 26.52 µs · 2080B · 238a | 16.71 µs · 2496B · 246a | — | — |
| xorshift-i64 | 100.6 µs · 18424B · 2046a | 99.94 µs · 18424B · 2046a | 1.316 µs · 18424B · 2046a | 76.4× | — | 361.3 ns · 0B · 0a | 97.2 µs · 107608B · 2188a | — | 952.6 µs · 467522B · 13755a | 385.7 µs · 199938B · 7772a | — | 100.7 µs · 13545B · 1317a |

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
