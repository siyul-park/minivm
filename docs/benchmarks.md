# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.591 µs · 0B · 0a | 8.683 µs · 0B · 0a | 5.362 µs · 0B · 0a | 1.6× | — | 1.58 µs · 1024B · 128a | 37.29 µs · 96288B · 388a | 17.46 µs · 14376B · 256a | 72.76 µs · 78016B · 770a | 12.28 µs · 5712B · 266a | — | 30.27 µs · 2308B · 276a |
| any-add-fused | 5.929 ms · 0B · 0a | 5.943 ms · 0B · 0a | 144.8 µs · 0B · 0a | 41× | — | 42.87 µs · 0B · 0a | — | — | — | — | — | 14.38 ms · 1600893B · 200020a |
| any-add-split | 8.386 ms · 0B · 0a | 5.932 ms · 0B · 0a | 145.1 µs · 0B · 0a | 57.8× | — | 42.86 µs · 0B · 0a | — | — | — | — | — | 14.63 ms · 1600884B · 200020a |
| async-gather | 246.4 µs · 97400B · 429a | 217.3 µs · 97400B · 429a | 216.7 µs · 175816B · 921a | 1.14× | — | 176.1 µs · 3375B · 66a | — | 2.062 ms · 7219451B · 3249a | 1.38 ms · 777238B · 9707a | 449.8 µs · 186106B · 4529a | — | 383.2 µs · 58783B · 2596a |
| binary-trees | 1.736 ms · 768B · 8a | 1.735 ms · 768B · 8a | 581.2 µs · 768B · 8a | 2.99× | — | 240 µs · 201936B · 8414a | 3.555 ms · 1468184B · 62877a | 10.02 ms · 6995688B · 92703a | 9.037 ms · 5198703B · 69052a | 26.19 ms · 19457595B · 280714a | — | 26.99 ms · 14926214B · 437692a |
| branch-tree | 1.015 µs · 0B · 0a | 19.77 ns · 0B · 0a | 108.9 ns · 0B · 0a | 9.32× | 624 ns · 16B · 1a | 165.1 ns · 0B · 0a | 43.95 µs · 95385B · 660a | 15.28 µs · 2464B · 9a | 26.47 µs · 1992B · 196a | 23.95 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| channel-pingpong | 487.2 µs · 60600B · 2081a | 470 µs · 60600B · 2081a | 580 µs · 60600B · 2081a | 0.84× | — | 188.6 µs · 263B · 3a | — | — | — | — | — | 392 µs · 34961B · 3117a |
| checked-sum | 5.237 ms · 0B · 0a | 4.882 ms · 0B · 0a | 238.6 µs · 0B · 0a | 21.9× | — | 87.97 µs · 0B · 0a | 14.16 ms · 4090054B · 499991a | — | 30.27 ms · 4780619B · 597520a | 17.04 ms · 3982820B · 497781a | — | 15.8 ms · 1600959B · 200022a |
| closure-counter | 5.247 µs · 64B · 2a | 5.216 µs · 64B · 2a | 892.9 ns · 64B · 2a | 5.88× | — | 40.46 ns · 0B · 0a | 43.9 µs · 92272B · 261a | 12.79 µs · 152B · 3a | 19.61 µs · 1264B · 13a | 82.75 µs · 58312B · 659a | — | 87.06 µs · 35628B · 922a |
| coroutine-gen | 56.98 µs · 240B · 3a | 57.18 µs · 240B · 3a | 9.67 µs · 240B · 3a | 5.89× | — | 43.23 µs · 208B · 7a | — | 335.5 µs · 149935B · 649a | 622.2 µs · 330649B · 6719a | 205.5 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 152 µs · 672B · 6a | 153.5 µs · 688B · 6a | 49.38 µs · 672B · 6a | 3.08× | — | 87.23 µs · 400B · 13a | — | 745.5 µs · 299928B · 1300a | 3.028 ms · 1822976B · 27767a | 1.23 ms · 772900B · 14463a | — | — |
| fannkuch | 658.3 µs · 34608B · 1442a | 620.6 µs · 34608B · 1442a | 173.3 µs · 34608B · 1442a | 3.8× | — | 34.31 µs · 17280B · 720a | 1.909 ms · 456578B · 25621a | 1.618 ms · 443136B · 1460a | 20.26 ms · 14005341B · 164946a | 3.42 ms · 1367677B · 16944a | — | 4.723 ms · 2501417B · 88439a |
| fnv1a64 | 111.7 µs · 16400B · 2049a | 111.4 µs · 16400B · 2049a | 1.148 µs · 16400B · 2049a | 97.3× | — | 910.2 ns · 0B · 0a | 159.7 µs · 120808B · 3838a | — | 1.441 ms · 649043B · 20522a | 379.7 µs · 162921B · 7429a | — | 152.9 µs · 17282B · 2074a |
| host-call | 78.97 µs · 0B · 0a | 78.82 µs · 0B · 0a | 78.89 µs · 0B · 0a | 1× | — | 3.313 µs · 0B · 0a | 174.6 µs · 139264B · 3073a | 132.3 µs · 22536B · 1079a | 753.6 µs · 158048B · 14585a | 104.7 µs · 14920B · 1799a | — | 568.7 µs · 340634B · 9231a |
| i64-wide-fib | 25.82 ms · 2913456B · 364178a | 19.94 ms · 1942304B · 242785a | 680.4 µs · 16B · 1a | 37.9× | — | 238.7 µs · 0B · 0a | 24.11 µs · 90520B · 52a | — | 155.8 ms · 64192792B · 1942302a | 341.3 ms · 253472640B · 4248839a | — | 125.6 ms · 98686544B · 2138708a |
| indirect-recursive-fib | 1.002 ms · 0B · 0a | 1.004 ms · 0B · 0a | 60.5 µs · 0B · 0a | 16.6× | 99 µs · 8B · 1a | 35.1 µs · 0B · 0a | 1.889 ms · 319345B · 28655a | 1.95 ms · 703B · 2a | 2.535 ms · 4680B · 39a | 12.2 ms · 10158185B · 109494a | — | 22.53 ms · 12535898B · 372170a |
| iterative-fib | 915.3 ns · 0B · 0a | 903.5 ns · 0B · 0a | 97.35 ns · 0B · 0a | 9.4× | 84.49 ns · 8B · 1a | 11.82 ns · 0B · 0a | 25.32 µs · 90592B · 61a | 1.183 µs · 160B · 0a | 4.252 µs · 368B · 20a | 5.743 µs · 2448B · 88a | — | 6.418 µs · 944B · 81a |
| mandelbrot | 218.9 µs · 0B · 0a | 181.2 µs · 0B · 0a | 11.25 µs · 0B · 0a | 19.4× | — | 6.325 µs · 0B · 0a | 850.6 µs · 292345B · 25008a | 493.9 µs · 169408B · 661a | 8.066 ms · 5558656B · 104191a | 1.447 ms · 324978B · 23643a | — | 1.507 ms · 365397B · 22513a |
| map-churn | 2.555 ms · 786608B · 49a | 2.557 ms · 786608B · 49a | 709.2 µs · 786608B · 49a | 3.6× | — | 680.2 µs · 19024B · 5a | — | 11.75 ms · 7213777B · 6563a | 15.2 ms · 2369293B · 176707a | — | — | 47.4 ms · 23233866B · 677427a |
| map-items | 2.468 ms · 163232B · 4228a | 2.444 ms · 163232B · 4228a | 790.2 µs · 169984B · 4580a | 3.12× | — | 359 µs · 57584B · 929a | 6.167 ms · 4080455B · 69972a | — | 101.2 ms · 82247090B · 954373a | 6.666 ms · 3412774B · 134876a | — | 6.708 ms · 1722583B · 138246a |
| map-iter | 1.895 ms · 58320B · 101a | 1.868 ms · 58320B · 101a | 281.8 µs · 58320B · 101a | 6.72× | — | 539.4 µs · 19024B · 5a | — | 12.49 ms · 6177863B · 26325a | 22.67 ms · 13957153B · 201529a | — | — | 5.767 ms · 942196B · 92444a |
| map-ops | 66.08 µs · 12976B · 4a | 63.73 µs · 12976B · 4a | 12.23 µs · 12976B · 4a | 5.4× | — | 11.16 µs · 4904B · 3a | — | 289.8 µs · 114328B · 198a | 374.6 µs · 66728B · 4078a | — | — | 1.04 ms · 478475B · 14853a |
| map-string | 6.609 ms · 174184B · 9244a | 6.592 ms · 174184B · 9244a | 1.949 ms · 231512B · 11218a | 3.39× | — | 1.059 ms · 52632B · 2112a | 7.507 ms · 1463603B · 126292a | 9.489 ms · 967095B · 9917a | 15.4 ms · 590605B · 59508a | 8.809 ms · 1037317B · 80210a | — | 9.007 ms · 1225915B · 91800a |
| mat-mul | 321.3 µs · 6216B · 6a | 317.1 µs · 6216B · 6a | 9.107 µs · 6216B · 6a | 35.3× | — | 5.818 µs · 6144B · 3a | 1.234 ms · 431715B · 34871a | 676.5 µs · 143169B · 478a | 1.216 ms · 61304B · 537a | 1.449 ms · 90712B · 9350a | — | 908.9 µs · 36615B · 6036a |
| n-body | 495.6 µs · 504B · 14a | 406.8 µs · 504B · 14a | 18.93 µs · 504B · 14a | 26.2× | — | 7.371 µs · 0B · 0a | 1.364 ms · 386898B · 35892a | 1.219 ms · 258914B · 2002a | 3.173 ms · 658436B · 81545a | 2.352 ms · 382714B · 34975a | — | 1.676 ms · 421217B · 19659a |
| n-queens | 287.4 µs · 120B · 6a | 330.7 µs · 120B · 6a | 31.12 µs · 120B · 6a | 9.23× | — | 5.956 µs · 0B · 0a | 889.5 µs · 234865B · 17784a | 566.3 µs · 14424B · 63a | 1.101 ms · 7424B · 35a | 1.439 ms · 410346B · 5147a | — | 2.014 ms · 765998B · 33371a |
| naive-checksum | 190.7 µs · 0B · 0a | 109.2 µs · 0B · 0a | 8.71 µs · 0B · 0a | 21.9× | — | 2.788 µs · 0B · 0a | 560.2 µs · 235753B · 18206a | 486.2 µs · 174767B · 682a | 840.1 µs · 155640B · 19402a | 746 µs · 163817B · 20409a | — | 307.4 µs · 8977B · 2071a |
| parallel-fanout | 2.465 ms · 30280B · 461a | 2.502 ms · 30280B · 461a | 367.8 µs · 30280B · 461a | 6.7× | — | 262.8 µs · 432B · 10a | 36.57 ms · 10262762B · 1271576a | 30.74 ms · 12562176B · 49071a | 51.8 ms · 10460914B · 1307575a | 43.28 ms · 10461945B · 1307592a | — | 9.9 ms · 1055878B · 262404a |
| permutation-flips | 106.2 µs · 7680B · 128a | 107 µs · 7680B · 128a | 14.9 µs · 7680B · 128a | 7.13× | — | 1.901 ns · 0B · 0a | 525.4 µs · 292857B · 9856a | 237.3 µs · 78808B · 451a | 546.1 µs · 122504B · 765a | 488 µs · 111976B · 2368a | — | 1.017 µs · 528B · 13a |
| recursive-fib-20 | 605.6 µs · 0B · 0a | 619.4 µs · 0B · 0a | 47.23 µs · 0B · 0a | 12.8× | 42.73 µs · 8B · 1a | 21.56 µs · 0B · 0a | 1.78 ms · 319345B · 28655a | 2.114 ms · 704B · 2a | 2.949 ms · 4680B · 39a | 11.87 ms · 9807912B · 109494a | — | 10.98 ms · 8302685B · 192848a |
| recursive-fib-35 | 822.3 ms · 0B · 0a | 834.9 ms · 0B · 0a | 63.86 ms · 0B · 0a | 12.9× | 58.25 ms · 8B · 1a | 29.15 ms · 0B · 0a | 2.34 s · 312797136B · 39088167a | 2.886 s · 971008B · 3793a | 3.998 s · 375360B · 46373a | 15.81 s · 13378022848B · 149349992a | — | — |
| sieve | 15.7 µs · 1048B · 2a | 15.49 µs · 1048B · 2a | 959.6 ns · 1048B · 2a | 16.4× | 1.018 µs · 8B · 1a | 352.9 ns · 0B · 0a | 138.9 µs · 122504B · 1611a | 52.03 µs · 18416B · 44a | 84.53 µs · 1872B · 25a | 78.33 µs · 5704B · 30a | — | 81.2 µs · 4368B · 795a |
| sort-stress | 392.7 µs · 5136B · 512a | 376.8 µs · 5136B · 512a | 12.67 µs · 5136B · 512a | 31× | — | 5.92 µs · 1024B · 2a | 1.199 ms · 270945B · 19965a | 836.6 µs · 36568B · 365a | 1.778 ms · 49104B · 3621a | 1.799 ms · 23448B · 2034a | — | 910.4 µs · 17425B · 1706a |
| spectral-norm | 430.5 µs · 648B · 6a | 342.1 µs · 648B · 6a | 8.278 µs · 648B · 6a | 52× | — | 7.071 µs · 576B · 3a | 1.82 ms · 571371B · 54822a | 1.081 ms · 234784B · 925a | 2.388 ms · 275338B · 33729a | 4.587 ms · 2457139B · 52718a | — | 4.101 ms · 2447952B · 74232a |
| string-build | 597.4 µs · 85408B · 4107a | 582.6 µs · 85408B · 4107a | 476 µs · 85408B · 4107a | 1.25× | — | 367.9 µs · 855888B · 5001a | 2.305 ms · 2211271B · 36101a | 2.337 ms · 1078110B · 13859a | 3.266 ms · 1147382B · 26883a | 2.66 ms · 1326244B · 24469a | — | 3.01 ms · 2360476B · 40920a |
| string-compare | 1.017 ms · 21136B · 1284a | 1.015 ms · 21136B · 1284a | 196 µs · 21136B · 1284a | 5.19× | — | 57.4 µs · 9632B · 1585a | 1.585 ms · 296281B · 20528a | 1.097 ms · 59712B · 3431a | 2.305 ms · 50744B · 3848a | 1.779 ms · 209521B · 5520a | — | 2.255 ms · 495929B · 31526a |
| struct-tree-walk | 261 µs · 768B · 8a | 262.5 µs · 768B · 8a | 106.3 µs · 768B · 8a | 2.46× | — | 1.877 ns · 0B · 0a | 633.7 µs · 458379B · 5114a | 1.324 ms · 818512B · 11253a | 1.076 ms · 558961B · 6149a | 3.307 ms · 2570669B · 34797a | — | 1.183 µs · 600B · 17a |
| tail-ping-pong | 21.77 µs · 0B · 0a | 21.88 µs · 0B · 0a | 468.8 ns · 0B · 0a | 46.4× | — | 891 ns · 0B · 0a | 106.8 µs · 106112B · 2001a | 36.41 µs · 21856B · 85a | 107.8 µs · 13984B · 1726a | 111.6 µs · 14280B · 1731a | — | 542.2 µs · 348829B · 9016a |
| tail-sum | 21.76 µs · 0B · 0a | 21.73 µs · 0B · 0a | 680.5 ns · 0B · 0a | 32× | — | 300.8 ns · 0B · 0a | 106.2 µs · 106112B · 2001a | 36.75 µs · 21856B · 85a | 109.4 µs · 13984B · 1726a | 114.2 µs · 14280B · 1731a | — | 82.96 µs · 4608B · 1017a |
| typed-array-sum | 5.915 µs · 0B · 0a | 5.881 µs · 0B · 0a | 295 ns · 0B · 0a | 20.1× | 263.4 ns · 8B · 1a | 1.893 ns · 0B · 0a | 46.41 µs · 94208B · 513a | 8.777 µs · 4000B · 15a | 26.85 µs · 2080B · 238a | 17.22 µs · 2496B · 246a | — | — |
| xorshift-i64 | 102.8 µs · 18424B · 2046a | 102.4 µs · 18424B · 2046a | 1.48 µs · 18424B · 2046a | 69.5× | — | 361.6 ns · 0B · 0a | 103.1 µs · 107608B · 2188a | — | 934 µs · 467522B · 13755a | 393.7 µs · 199938B · 7772a | — | 101.5 µs · 13545B · 1317a |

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
