# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.624 µs · 0B · 0a | 8.633 µs · 0B · 0a | 5.369 µs · 0B · 0a | 1.61× | — | 2.249 µs · 1024B · 128a | 37.06 µs · 96289B · 388a | 17.08 µs · 14376B · 256a | 68.53 µs · 78016B · 770a | 14.17 µs · 5712B · 266a | — | 31.25 µs · 2308B · 276a |
| any-add-fused | 5.913 ms · 0B · 0a | 5.897 ms · 0B · 0a | 144.6 µs · 0B · 0a | 40.9× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.72 ms · 1601014B · 200021a |
| any-add-split | 8.327 ms · 0B · 0a | 5.921 ms · 0B · 0a | 145.2 µs · 0B · 0a | 57.4× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.69 ms · 1600933B · 200021a |
| async-gather | 215.4 µs · 107608B · 1132a | 217.8 µs · 107608B · 1132a | 223.9 µs · 134208B · 1245a | 0.962× | — | 159.9 µs · 3375B · 66a | — | 1.727 ms · 7219453B · 3249a | 1.364 ms · 777237B · 9707a | 430.4 µs · 186106B · 4529a | — | 327.3 µs · 60319B · 2660a |
| binary-trees | 1.755 ms · 768B · 8a | 1.757 ms · 768B · 8a | 612.6 µs · 768B · 8a | 2.86× | — | 295.7 µs · 201936B · 8414a | 3.871 ms · 1468186B · 62877a | 10.34 ms · 6995679B · 92703a | 9.052 ms · 5198703B · 69052a | 27.19 ms · 19457606B · 280714a | — | 30.01 ms · 15128173B · 446106a |
| branch-tree | 985.4 ns · 0B · 0a | 21.61 ns · 0B · 0a | 103.1 ns · 0B · 0a | 9.56× | 625.1 ns · 16B · 1a | 160.4 ns · 0B · 0a | 44.12 µs · 95384B · 660a | 15.27 µs · 2464B · 9a | 26.66 µs · 1992B · 196a | 24.48 µs · 2168B · 203a | — | 20.59 µs · 1640B · 219a |
| channel-pingpong | 544.4 µs · 133832B · 5156a | 539.5 µs · 133832B · 5156a | 574.2 µs · 133832B · 5156a | 0.948× | — | 189.5 µs · 264B · 3a | — | — | — | — | — | 393.2 µs · 34967B · 3117a |
| checked-sum | 5.343 ms · 0B · 0a | 4.961 ms · 0B · 0a | 238.9 µs · 0B · 0a | 22.4× | — | 87.94 µs · 0B · 0a | 15.98 ms · 4090055B · 499991a | — | 31.86 ms · 4780617B · 597520a | 18.25 ms · 3982822B · 497781a | — | 16.26 ms · 1601022B · 200022a |
| closure-counter | 5.23 µs · 64B · 2a | 5.226 µs · 64B · 2a | 934.1 ns · 64B · 2a | 5.6× | — | 40.13 ns · 0B · 0a | 37.98 µs · 92272B · 261a | 13.03 µs · 151B · 3a | 19.27 µs · 1264B · 13a | 79.7 µs · 58312B · 659a | — | 92.38 µs · 35629B · 922a |
| coroutine-gen | 55.97 µs · 240B · 3a | 56.03 µs · 240B · 3a | 9.593 µs · 240B · 3a | 5.83× | — | 43.44 µs · 208B · 7a | — | 330.7 µs · 149935B · 649a | 602.9 µs · 330649B · 6719a | 202.2 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.8 µs · 672B · 6a | 152.1 µs · 688B · 6a | 48.26 µs · 672B · 6a | 3.1× | — | 88.34 µs · 400B · 13a | — | 755.4 µs · 299928B · 1300a | 2.97 ms · 1822978B · 27767a | 1.177 ms · 772901B · 14463a | — | — |
| fannkuch | 677.1 µs · 34608B · 1442a | 641.7 µs · 34608B · 1442a | 186.2 µs · 34608B · 1442a | 3.64× | — | 35.4 µs · 17280B · 720a | 2.053 ms · 456579B · 25621a | 1.6 ms · 443136B · 1460a | 19.35 ms · 14005348B · 164946a | 3.355 ms · 1367677B · 16944a | — | 4.774 ms · 2501407B · 88439a |
| fnv1a64 | 116.3 µs · 16400B · 2049a | 116.5 µs · 16400B · 2049a | 1.137 µs · 16400B · 2049a | 102× | — | 902.4 ns · 0B · 0a | 162.3 µs · 120808B · 3838a | — | 1.5 ms · 608272B · 18475a | 407.8 µs · 162921B · 7429a | — | 156.9 µs · 17282B · 2074a |
| host-call | 77.97 µs · 0B · 0a | 77.88 µs · 0B · 0a | 77.97 µs · 0B · 0a | 1× | — | 3.313 µs · 0B · 0a | 183.8 µs · 139264B · 3073a | 131.3 µs · 22536B · 1079a | 817.4 µs · 158048B · 14585a | 106.9 µs · 14920B · 1799a | — | 599.9 µs · 340633B · 9231a |
| i64-wide-fib | 26.93 ms · 2913456B · 364178a | 20.6 ms · 1942304B · 242785a | 679.4 µs · 16B · 1a | 39.6× | — | 239.3 µs · 0B · 0a | 22.6 µs · 90520B · 52a | — | 162.1 ms · 64193328B · 1942305a | 347.3 ms · 253472736B · 4248839a | — | 129.3 ms · 98686560B · 2138708a |
| indirect-recursive-fib | 1.023 ms · 0B · 0a | 1.01 ms · 0B · 0a | 60.46 µs · 0B · 0a | 16.9× | 98.86 µs · 8B · 1a | 34.82 µs · 0B · 0a | 2.103 ms · 319345B · 28655a | 1.947 ms · 704B · 2a | 2.542 ms · 4680B · 39a | 11.27 ms · 10158182B · 109494a | — | 24.92 ms · 13061290B · 394061a |
| iterative-fib | 944.1 ns · 0B · 0a | 923.7 ns · 0B · 0a | 103.6 ns · 0B · 0a | 9.11× | 85.92 ns · 8B · 1a | 11.89 ns · 0B · 0a | 23.02 µs · 90592B · 61a | 1.152 µs · 160B · 0a | 4.274 µs · 368B · 20a | 6.214 µs · 2448B · 88a | — | 6.163 µs · 944B · 81a |
| mandelbrot | 236 µs · 0B · 0a | 196.7 µs · 0B · 0a | 11.3 µs · 0B · 0a | 20.9× | — | 6.323 µs · 0B · 0a | 971.2 µs · 292345B · 25008a | 495 µs · 169408B · 661a | 8.144 ms · 5558656B · 104191a | 1.517 ms · 324979B · 23643a | — | 1.547 ms · 365400B · 22513a |
| map-churn | 2.491 ms · 786608B · 49a | 2.486 ms · 786608B · 49a | 645.5 µs · 786608B · 49a | 3.86× | — | 687.6 µs · 19024B · 5a | — | 11.65 ms · 7213792B · 6563a | 15.79 ms · 2369298B · 176707a | — | — | 55.66 ms · 24395122B · 725811a |
| map-items | 2.477 ms · 163232B · 4228a | 2.48 ms · 163232B · 4228a | 841.5 µs · 169984B · 4580a | 2.94× | — | 348.1 µs · 57584B · 929a | 6.304 ms · 4080454B · 69972a | — | 97.34 ms · 82247032B · 954373a | 7.296 ms · 3412910B · 134877a | — | 7.482 ms · 1747189B · 139270a |
| map-iter | 1.824 ms · 58320B · 101a | 1.816 ms · 58320B · 101a | 279 µs · 58320B · 101a | 6.54× | — | 537 µs · 19024B · 5a | — | 12.24 ms · 6177864B · 26325a | 22.15 ms · 13957119B · 201529a | — | — | 6.091 ms · 972931B · 93724a |
| map-ops | 63.35 µs · 12976B · 4a | 62.9 µs · 12976B · 4a | 11.26 µs · 12976B · 4a | 5.63× | — | 10.85 µs · 4904B · 3a | — | 273.5 µs · 114328B · 198a | 384.4 µs · 66728B · 4078a | — | — | 1.175 ms · 501519B · 15813a |
| map-string | 6.659 ms · 174184B · 9244a | 6.663 ms · 174184B · 9244a | 2.022 ms · 677320B · 13479a | 3.29× | — | 1.114 ms · 52632B · 2112a | 8.217 ms · 1463603B · 126292a | 9.501 ms · 967159B · 9917a | 16.11 ms · 590606B · 59508a | 8.843 ms · 1037368B · 80210a | — | 9.294 ms · 1281219B · 94104a |
| mat-mul | 324.4 µs · 6216B · 6a | 324.1 µs · 6216B · 6a | 8.558 µs · 6216B · 6a | 37.9× | — | 5.278 µs · 6144B · 3a | 1.371 ms · 431714B · 34871a | 669 µs · 143168B · 478a | 1.213 ms · 61304B · 537a | 1.461 ms · 90712B · 9350a | — | 930.1 µs · 36613B · 6036a |
| n-body | 514.3 µs · 504B · 14a | 428.5 µs · 504B · 14a | 18.35 µs · 504B · 14a | 28× | — | 7.356 µs · 0B · 0a | 1.521 ms · 386899B · 35892a | 1.215 ms · 258912B · 2002a | 3.395 ms · 658436B · 81545a | 2.474 ms · 382715B · 34975a | — | 1.736 ms · 445460B · 20669a |
| n-queens | 286.9 µs · 120B · 6a | 332.2 µs · 120B · 6a | 31.18 µs · 120B · 6a | 9.2× | — | 6.019 µs · 0B · 0a | 967.6 µs · 234865B · 17784a | 573.8 µs · 14423B · 63a | 1.092 ms · 7424B · 35a | 1.438 ms · 410346B · 5147a | — | 2.024 ms · 766004B · 33371a |
| naive-checksum | 195.3 µs · 0B · 0a | 111.6 µs · 0B · 0a | 8.7 µs · 0B · 0a | 22.4× | — | 2.758 µs · 0B · 0a | 627.3 µs · 235753B · 18206a | 476.8 µs · 174768B · 682a | 897 µs · 155640B · 19402a | 801.9 µs · 163817B · 20409a | — | 314.4 µs · 8977B · 2071a |
| parallel-fanout | 2.459 ms · 29664B · 478a | 2.435 ms · 29608B · 476a | 372.7 µs · 29608B · 476a | 6.6× | — | 258.9 µs · 432B · 10a | 40.31 ms · 10262766B · 1271576a | 29.54 ms · 12562176B · 49071a | 55.77 ms · 10460922B · 1307575a | 48.25 ms · 10461947B · 1307592a | — | 10.02 ms · 1056098B · 262412a |
| permutation-flips | 106.7 µs · 7680B · 128a | 106.6 µs · 7680B · 128a | 15.64 µs · 7680B · 128a | 6.82× | — | 1.877 ns · 0B · 0a | 557.4 µs · 292857B · 9856a | 232.2 µs · 78808B · 451a | 527.7 µs · 122504B · 765a | 498.5 µs · 111976B · 2368a | — | 1.021 µs · 528B · 13a |
| recursive-fib-20 | 616.9 µs · 0B · 0a | 628.8 µs · 0B · 0a | 47.23 µs · 0B · 0a | 13.1× | 42.71 µs · 8B · 1a | 21.47 µs · 0B · 0a | 1.931 ms · 319346B · 28655a | 2.177 ms · 704B · 2a | 2.963 ms · 4680B · 39a | 11.21 ms · 9807908B · 109494a | — | 11.38 ms · 8302708B · 192848a |
| recursive-fib-35 | 834.9 ms · 0B · 0a | 841 ms · 0B · 0a | 64.51 ms · 0B · 0a | 12.9× | 58.9 ms · 8B · 1a | 29.15 ms · 0B · 0a | 2.624 s · 312797440B · 39088167a | 2.965 s · 971008B · 3793a | 4.034 s · 375360B · 46373a | 15.31 s · 13378013904B · 149349921a | — | — |
| sieve | 15.57 µs · 1048B · 2a | 15.57 µs · 1048B · 2a | 912.9 ns · 1048B · 2a | 17.1× | 1.032 µs · 8B · 1a | 350.9 ns · 0B · 0a | 137.4 µs · 122504B · 1611a | 50.06 µs · 18416B · 44a | 84.1 µs · 1872B · 25a | 76.96 µs · 5704B · 30a | — | 81.87 µs · 4368B · 795a |
| sort-stress | 395.2 µs · 5136B · 512a | 380.9 µs · 5136B · 512a | 12.76 µs · 5136B · 512a | 31× | — | 5.785 µs · 1024B · 2a | 1.299 ms · 270945B · 19965a | 854.3 µs · 36567B · 365a | 1.827 ms · 49104B · 3621a | 1.783 ms · 23448B · 2034a | — | 927.9 µs · 17474B · 1708a |
| spectral-norm | 429.9 µs · 648B · 6a | 355.6 µs · 648B · 6a | 8.208 µs · 648B · 6a | 52.4× | — | 7.06 µs · 576B · 3a | 2.082 ms · 571370B · 54822a | 1.077 ms · 234784B · 925a | 2.488 ms · 275337B · 33729a | 4.59 ms · 2457135B · 52718a | — | 4.28 ms · 2448013B · 74233a |
| string-build | 632.1 µs · 85408B · 4107a | 621.4 µs · 85408B · 4107a | 412.1 µs · 85408B · 4107a | 1.53× | — | 330.8 µs · 855888B · 5001a | 2.33 ms · 2211273B · 36101a | 2.256 ms · 1078111B · 13859a | 3.123 ms · 1147382B · 26883a | 2.494 ms · 1326242B · 24469a | — | 3.06 ms · 2372779B · 41432a |
| string-compare | 1.03 ms · 21136B · 1284a | 1.026 ms · 21136B · 1284a | 209.2 µs · 21136B · 1284a | 4.92× | — | 64.18 µs · 9632B · 1585a | 1.688 ms · 296281B · 20528a | 1.141 ms · 59712B · 3431a | 2.317 ms · 50744B · 3848a | 1.833 ms · 209521B · 5520a | — | 2.421 ms · 503603B · 31846a |
| struct-tree-walk | 263 µs · 768B · 8a | 264.1 µs · 768B · 8a | 110.6 µs · 768B · 8a | 2.38× | — | 1.878 ns · 0B · 0a | 626.6 µs · 458380B · 5114a | 1.319 ms · 818511B · 11253a | 1.057 ms · 558962B · 6149a | 3.361 ms · 2570664B · 34797a | — | 1.228 µs · 600B · 17a |
| tail-ping-pong | 22.1 µs · 0B · 0a | 22.17 µs · 0B · 0a | 464.8 ns · 0B · 0a | 47.5× | — | 891.2 ns · 0B · 0a | 105.3 µs · 106112B · 2001a | 34.8 µs · 21856B · 85a | 110.5 µs · 13984B · 1726a | 121.2 µs · 14280B · 1731a | — | 560 µs · 348831B · 9016a |
| tail-sum | 22.11 µs · 0B · 0a | 22.14 µs · 0B · 0a | 657.1 ns · 0B · 0a | 33.6× | — | 300.8 ns · 0B · 0a | 106.9 µs · 106112B · 2001a | 35.22 µs · 21856B · 85a | 110.2 µs · 13984B · 1726a | 119.9 µs · 14280B · 1731a | — | 84.64 µs · 4608B · 1017a |
| typed-array-sum | 5.903 µs · 0B · 0a | 5.917 µs · 0B · 0a | 284.3 ns · 0B · 0a | 20.8× | 261.5 ns · 8B · 1a | 1.899 ns · 0B · 0a | 41.69 µs · 94208B · 513a | 8.223 µs · 4000B · 15a | 27.3 µs · 2080B · 238a | 17.61 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.2 µs · 18424B · 2046a | 106.9 µs · 18424B · 2046a | 1.407 µs · 18424B · 2046a | 76.2× | — | 362.4 ns · 0B · 0a | 103.1 µs · 107608B · 2188a | — | 1.001 ms · 447264B · 12736a | 435.7 µs · 199937B · 7772a | — | 103.3 µs · 13545B · 1317a |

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
