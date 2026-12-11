# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.473 µs · 0B · 0a | 8.51 µs · 0B · 0a | 5.257 µs · 0B · 0a | 1.61× | — | 2.192 µs · 1024B · 128a | 39.13 µs · 96289B · 388a | 17.97 µs · 14376B · 256a | 70.22 µs · 78016B · 770a | 14.17 µs · 5712B · 266a | — | 30.45 µs · 2308B · 276a |
| any-add-fused | 5.932 ms · 0B · 0a | 5.927 ms · 0B · 0a | 144.6 µs · 0B · 0a | 41× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.48 ms · 1600961B · 200021a |
| any-add-split | 8.29 ms · 0B · 0a | 5.947 ms · 0B · 0a | 145.2 µs · 0B · 0a | 57.1× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600993B · 200021a |
| async-gather | 202.5 µs · 97400B · 429a | 203 µs · 97400B · 429a | 211.4 µs · 161296B · 902a | 0.958× | — | 165.1 µs · 3372B · 66a | — | 1.789 ms · 7219451B · 3249a | 1.363 ms · 777237B · 9707a | 430.4 µs · 186106B · 4529a | — | 332.5 µs · 60319B · 2660a |
| binary-trees | 1.765 ms · 768B · 8a | 1.761 ms · 768B · 8a | 608.1 µs · 768B · 8a | 2.9× | — | 296.6 µs · 201936B · 8414a | 3.921 ms · 1468183B · 62877a | 10.52 ms · 6995665B · 92703a | 9.137 ms · 5198697B · 69052a | 27.56 ms · 19457596B · 280714a | — | 29.98 ms · 15128181B · 446106a |
| branch-tree | 1.034 µs · 0B · 0a | 22.47 ns · 0B · 0a | 102.2 ns · 0B · 0a | 10.1× | 627.3 ns · 16B · 1a | 160.3 ns · 0B · 0a | 44.29 µs · 95384B · 660a | 15.26 µs · 2464B · 9a | 26.37 µs · 1992B · 196a | 24.12 µs · 2168B · 203a | — | 20.59 µs · 1640B · 219a |
| channel-pingpong | 464.3 µs · 60600B · 2081a | 471.3 µs · 60600B · 2081a | 556.5 µs · 60600B · 2081a | 0.834× | — | 187.1 µs · 263B · 3a | — | — | — | — | — | 400.3 µs · 34960B · 3117a |
| checked-sum | 5.329 ms · 0B · 0a | 4.938 ms · 0B · 0a | 238.9 µs · 0B · 0a | 22.3× | — | 87.92 µs · 0B · 0a | 15.91 ms · 4090059B · 499991a | — | 32.33 ms · 4780616B · 597520a | 18.32 ms · 3982816B · 497781a | — | 16.17 ms · 1601023B · 200022a |
| closure-counter | 5.281 µs · 64B · 2a | 5.295 µs · 64B · 2a | 911.9 ns · 64B · 2a | 5.79× | — | 40.15 ns · 0B · 0a | 41.36 µs · 92272B · 261a | 13.02 µs · 151B · 3a | 19.1 µs · 1264B · 13a | 80.97 µs · 58312B · 659a | — | 90.1 µs · 35628B · 922a |
| coroutine-gen | 58.05 µs · 240B · 3a | 58.28 µs · 240B · 3a | 9.598 µs · 240B · 3a | 6.05× | — | 42.4 µs · 208B · 7a | — | 334.4 µs · 149936B · 649a | 624.6 µs · 330649B · 6719a | 206.1 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.3 µs · 672B · 6a | 157 µs · 688B · 6a | 48.49 µs · 672B · 6a | 3.16× | — | 88.25 µs · 400B · 13a | — | 765.2 µs · 299928B · 1300a | 3.1 ms · 1822977B · 27767a | 1.2 ms · 772901B · 14463a | — | — |
| fannkuch | 671.8 µs · 34608B · 1442a | 640.4 µs · 34608B · 1442a | 182.5 µs · 34608B · 1442a | 3.68× | — | 35.96 µs · 17280B · 720a | 2.014 ms · 456578B · 25621a | 1.539 ms · 443135B · 1460a | 20 ms · 14005349B · 164946a | 3.428 ms · 1367677B · 16944a | — | 4.701 ms · 2501433B · 88439a |
| fnv1a64 | 115.1 µs · 16400B · 2049a | 114.7 µs · 16400B · 2049a | 1.13 µs · 16400B · 2049a | 102× | — | 902.4 ns · 0B · 0a | 167 µs · 120808B · 3838a | — | 1.496 ms · 608275B · 18475a | 399.8 µs · 162921B · 7429a | — | 154.6 µs · 17281B · 2074a |
| host-call | 81.61 µs · 0B · 0a | 81.55 µs · 0B · 0a | 81.82 µs · 0B · 0a | 0.998× | — | 3.312 µs · 0B · 0a | 184.2 µs · 139264B · 3073a | 136.3 µs · 22536B · 1079a | 785.7 µs · 158048B · 14585a | 106.7 µs · 14920B · 1799a | — | 549.9 µs · 340639B · 9231a |
| i64-wide-fib | 26.77 ms · 2913456B · 364178a | 20.33 ms · 1942304B · 242785a | 679.1 µs · 16B · 1a | 39.4× | — | 238.7 µs · 0B · 0a | 22.89 µs · 90520B · 52a | — | 158.1 ms · 64193440B · 1942306a | 360.1 ms · 253472896B · 4248840a | — | 126.6 ms · 98686613B · 2138708a |
| indirect-recursive-fib | 1.008 ms · 0B · 0a | 1.008 ms · 0B · 0a | 60.44 µs · 0B · 0a | 16.7× | 99.16 µs · 8B · 1a | 35.17 µs · 0B · 0a | 2.078 ms · 319346B · 28655a | 1.954 ms · 703B · 2a | 2.465 ms · 4680B · 39a | 11.67 ms · 10158188B · 109494a | — | 24.15 ms · 13061356B · 394062a |
| iterative-fib | 932.7 ns · 0B · 0a | 924.1 ns · 0B · 0a | 90.84 ns · 0B · 0a | 10.3× | 86.51 ns · 8B · 1a | 11.89 ns · 0B · 0a | 23.94 µs · 90592B · 61a | 1.158 µs · 160B · 0a | 4.24 µs · 368B · 20a | 6.206 µs · 2448B · 88a | — | 6.215 µs · 944B · 81a |
| mandelbrot | 236.1 µs · 0B · 0a | 196.6 µs · 0B · 0a | 11.24 µs · 0B · 0a | 21× | — | 6.324 µs · 0B · 0a | 960.2 µs · 292345B · 25008a | 491.5 µs · 169408B · 661a | 8.423 ms · 5558658B · 104191a | 1.495 ms · 324979B · 23643a | — | 1.53 ms · 365404B · 22513a |
| map-churn | 2.566 ms · 786608B · 49a | 2.586 ms · 786608B · 49a | 703.8 µs · 786608B · 49a | 3.65× | — | 691.5 µs · 19024B · 5a | — | 11.79 ms · 7213818B · 6563a | 15.8 ms · 2369300B · 176707a | — | — | 51.67 ms · 24395128B · 725811a |
| map-items | 2.512 ms · 163232B · 4228a | 2.517 ms · 163232B · 4228a | 846.6 µs · 169984B · 4580a | 2.97× | — | 357 µs · 57584B · 929a | 6.662 ms · 4080458B · 69972a | — | 103.8 ms · 82246952B · 954372a | 7.308 ms · 3412801B · 134876a | — | 7.297 ms · 1747228B · 139270a |
| map-iter | 1.938 ms · 58320B · 101a | 1.927 ms · 58320B · 101a | 281.3 µs · 58320B · 101a | 6.89× | — | 539.2 µs · 19024B · 5a | — | 12.53 ms · 6177869B · 26325a | 23.1 ms · 13957122B · 201529a | — | — | 5.935 ms · 972938B · 93724a |
| map-ops | 63.57 µs · 12976B · 4a | 63.62 µs · 12976B · 4a | 12.07 µs · 12976B · 4a | 5.27× | — | 11.32 µs · 4904B · 3a | — | 281.4 µs · 114328B · 198a | 383.4 µs · 66728B · 4078a | — | — | 1.1 ms · 501520B · 15813a |
| map-string | 6.703 ms · 174184B · 9244a | 6.667 ms · 174184B · 9244a | 1.995 ms · 388168B · 9464a | 3.36× | — | 1.123 ms · 52632B · 2112a | 8.201 ms · 1463607B · 126292a | 9.571 ms · 967156B · 9917a | 16.3 ms · 590599B · 59508a | 8.896 ms · 1037292B · 80209a | — | 9.323 ms · 1281223B · 94104a |
| mat-mul | 326 µs · 6216B · 6a | 326.1 µs · 6216B · 6a | 8.839 µs · 6216B · 6a | 36.9× | — | 5.52 µs · 6144B · 3a | 1.369 ms · 431714B · 34871a | 684.8 µs · 143168B · 478a | 1.221 ms · 61304B · 537a | 1.473 ms · 90712B · 9350a | — | 922.2 µs · 36614B · 6036a |
| n-body | 512.1 µs · 504B · 14a | 427.9 µs · 504B · 14a | 18.42 µs · 504B · 14a | 27.8× | — | 7.359 µs · 0B · 0a | 1.502 ms · 386897B · 35892a | 1.211 ms · 258913B · 2002a | 3.299 ms · 658436B · 81545a | 2.441 ms · 382715B · 34975a | — | 1.749 ms · 445465B · 20669a |
| n-queens | 293.8 µs · 120B · 6a | 334.1 µs · 120B · 6a | 31.15 µs · 120B · 6a | 9.43× | — | 6.005 µs · 0B · 0a | 949.9 µs · 234865B · 17784a | 569.8 µs · 14423B · 63a | 1.108 ms · 7424B · 35a | 1.464 ms · 410345B · 5147a | — | 2.009 ms · 765995B · 33371a |
| naive-checksum | 195.1 µs · 0B · 0a | 112 µs · 0B · 0a | 8.7 µs · 0B · 0a | 22.4× | — | 2.758 µs · 0B · 0a | 622 µs · 235753B · 18206a | 482.7 µs · 174768B · 682a | 881.7 µs · 155640B · 19402a | 792.1 µs · 163817B · 20409a | — | 312.8 µs · 8977B · 2071a |
| parallel-fanout | 2.492 ms · 30280B · 461a | 2.449 ms · 30280B · 461a | 367.5 µs · 30280B · 461a | 6.78× | — | 257.8 µs · 432B · 10a | 40.61 ms · 10262772B · 1271576a | 29.85 ms · 12562176B · 49071a | 53.98 ms · 10460906B · 1307575a | 47.37 ms · 10461924B · 1307592a | — | 10.12 ms · 1056100B · 262412a |
| permutation-flips | 106.4 µs · 7680B · 128a | 106.4 µs · 7680B · 128a | 15.74 µs · 7680B · 128a | 6.76× | — | 1.88 ns · 0B · 0a | 564.9 µs · 292857B · 9856a | 235 µs · 78808B · 451a | 543.8 µs · 122504B · 765a | 504.2 µs · 111976B · 2368a | — | 1.013 µs · 528B · 13a |
| recursive-fib-20 | 613.9 µs · 0B · 0a | 625.2 µs · 0B · 0a | 47.17 µs · 0B · 0a | 13× | 42.73 µs · 8B · 1a | 21.46 µs · 0B · 0a | 1.95 ms · 319346B · 28655a | 2.166 ms · 704B · 2a | 2.96 ms · 4680B · 39a | 11.62 ms · 9807907B · 109494a | — | 10.74 ms · 8302657B · 192847a |
| recursive-fib-35 | 834.6 ms · 0B · 0a | 842.5 ms · 0B · 0a | 64.02 ms · 0B · 0a | 13× | 58.18 ms · 8B · 1a | 29.12 ms · 0B · 0a | 2.58 s · 312797328B · 39088167a | 2.994 s · 971008B · 3793a | 4.047 s · 375360B · 46373a | 15.77 s · 13378018864B · 149349979a | — | — |
| sieve | 15.72 µs · 1048B · 2a | 15.63 µs · 1048B · 2a | 932.3 ns · 1048B · 2a | 16.9× | 1.021 µs · 8B · 1a | 352.1 ns · 0B · 0a | 143.1 µs · 122504B · 1611a | 51.7 µs · 18416B · 44a | 84.42 µs · 1872B · 25a | 78.63 µs · 5704B · 30a | — | 81.56 µs · 4368B · 795a |
| sort-stress | 394.8 µs · 5136B · 512a | 384.5 µs · 5136B · 512a | 12.68 µs · 5136B · 512a | 31.1× | — | 5.883 µs · 1024B · 2a | 1.282 ms · 270946B · 19965a | 845.6 µs · 36568B · 365a | 1.799 ms · 49104B · 3621a | 1.791 ms · 23448B · 2034a | — | 926.8 µs · 17474B · 1708a |
| spectral-norm | 444.9 µs · 648B · 6a | 354.4 µs · 648B · 6a | 8.261 µs · 648B · 6a | 53.9× | — | 7.099 µs · 576B · 3a | 2.071 ms · 571372B · 54822a | 1.092 ms · 234784B · 925a | 2.478 ms · 275338B · 33729a | 4.812 ms · 2457135B · 52718a | — | 4.221 ms · 2447997B · 74233a |
| string-build | 629.4 µs · 85408B · 4107a | 617.3 µs · 85408B · 4107a | 407.8 µs · 85408B · 4107a | 1.54× | — | 377.2 µs · 855889B · 5001a | 2.509 ms · 2211273B · 36101a | 2.355 ms · 1078108B · 13859a | 3.241 ms · 1147384B · 26883a | 2.545 ms · 1326243B · 24469a | — | 3.158 ms · 2372798B · 41432a |
| string-compare | 1.029 ms · 21136B · 1284a | 1.027 ms · 21136B · 1284a | 206.9 µs · 21136B · 1284a | 4.97× | — | 64.11 µs · 9632B · 1585a | 1.68 ms · 296281B · 20528a | 1.128 ms · 59711B · 3431a | 2.347 ms · 50744B · 3848a | 1.855 ms · 209521B · 5520a | — | 2.368 ms · 503599B · 31846a |
| struct-tree-walk | 269.7 µs · 768B · 8a | 269.9 µs · 768B · 8a | 110.1 µs · 768B · 8a | 2.45× | — | 1.899 ns · 0B · 0a | 654.7 µs · 458378B · 5114a | 1.359 ms · 818511B · 11253a | 1.085 ms · 558961B · 6149a | 3.423 ms · 2570663B · 34797a | — | 1.22 µs · 600B · 17a |
| tail-ping-pong | 22.07 µs · 0B · 0a | 21.94 µs · 0B · 0a | 470.2 ns · 0B · 0a | 46.9× | — | 891 ns · 0B · 0a | 109.5 µs · 106112B · 2001a | 36.23 µs · 21855B · 85a | 112.6 µs · 13984B · 1726a | 117.8 µs · 14280B · 1731a | — | 557.5 µs · 348833B · 9016a |
| tail-sum | 22.03 µs · 0B · 0a | 22.03 µs · 0B · 0a | 671.8 ns · 0B · 0a | 32.8× | — | 301.1 ns · 0B · 0a | 109.3 µs · 106112B · 2001a | 35.85 µs · 21856B · 85a | 113.4 µs · 13984B · 1726a | 118.8 µs · 14280B · 1731a | — | 84.82 µs · 4608B · 1017a |
| typed-array-sum | 5.973 µs · 0B · 0a | 5.987 µs · 0B · 0a | 282.5 ns · 0B · 0a | 21.1× | 267.1 ns · 8B · 1a | 1.875 ns · 0B · 0a | 44.53 µs · 94208B · 513a | 8.425 µs · 4000B · 15a | 27.18 µs · 2080B · 238a | 17.48 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.3 µs · 18424B · 2046a | 108.8 µs · 18424B · 2046a | 1.354 µs · 18424B · 2046a | 78.5× | — | 360.5 ns · 0B · 0a | 105.3 µs · 107608B · 2188a | — | 1.001 ms · 447264B · 12736a | 435.7 µs · 199937B · 7772a | — | 102.6 µs · 13545B · 1317a |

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
