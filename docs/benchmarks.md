# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.474 µs · 0B · 0a | 8.429 µs · 0B · 0a | 5.245 µs · 0B · 0a | 1.62× | — | 2.109 µs · 1024B · 128a | 43.16 µs · 96289B · 388a | 19.82 µs · 14376B · 256a | 75.47 µs · 78016B · 770a | 13.58 µs · 5712B · 266a | — | 31.11 µs · 2308B · 276a |
| any-add-fused | 5.953 ms · 0B · 0a | 5.942 ms · 0B · 0a | 144.5 µs · 0B · 0a | 41.2× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.5 ms · 1600943B · 200021a |
| any-add-split | 8.333 ms · 0B · 0a | 5.959 ms · 0B · 0a | 144.9 µs · 0B · 0a | 57.5× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.5 ms · 1600939B · 200021a |
| async-gather | 207.9 µs · 97400B · 429a | 207.5 µs · 97400B · 429a | 213.8 µs · 172000B · 1209a | 0.972× | — | 199.4 µs · 3380B · 66a | — | 1.963 ms · 7219451B · 3249a | 1.388 ms · 777240B · 9707a | 428.2 µs · 186106B · 4529a | — | 375.3 µs · 60322B · 2660a |
| binary-trees | 1.778 ms · 768B · 8a | 1.768 ms · 768B · 8a | 608.5 µs · 768B · 8a | 2.92× | — | 293.5 µs · 201936B · 8414a | 3.793 ms · 1468186B · 62877a | 10.42 ms · 6995677B · 92703a | 9.104 ms · 5198699B · 69052a | 27.21 ms · 19457624B · 280714a | — | 28.12 ms · 15128184B · 446106a |
| branch-tree | 991.3 ns · 0B · 0a | 20.09 ns · 0B · 0a | 98.34 ns · 0B · 0a | 10.1× | 630 ns · 16B · 1a | 160.5 ns · 0B · 0a | 46.73 µs · 95384B · 660a | 15.3 µs · 2464B · 9a | 26.34 µs · 1992B · 196a | 24.08 µs · 2168B · 203a | — | 20.63 µs · 1640B · 219a |
| channel-pingpong | 463.3 µs · 60600B · 2081a | 459.4 µs · 60600B · 2081a | 551.7 µs · 60600B · 2081a | 0.84× | — | 190.9 µs · 261B · 3a | — | — | — | — | — | 401.7 µs · 34965B · 3117a |
| checked-sum | 5.338 ms · 0B · 0a | 4.943 ms · 0B · 0a | 238.8 µs · 0B · 0a | 22.3× | — | 87.94 µs · 0B · 0a | 15.34 ms · 4090059B · 499991a | — | 30.9 ms · 4780625B · 597520a | 17.3 ms · 3982823B · 497781a | — | 16.19 ms · 1600960B · 200022a |
| closure-counter | 5.309 µs · 64B · 2a | 5.308 µs · 64B · 2a | 938.4 ns · 64B · 2a | 5.66× | — | 40.41 ns · 0B · 0a | 47.06 µs · 92272B · 261a | 12.95 µs · 151B · 3a | 19.09 µs · 1264B · 13a | 85.71 µs · 58312B · 659a | — | 87.75 µs · 35628B · 922a |
| coroutine-gen | 57.95 µs · 240B · 3a | 57.9 µs · 240B · 3a | 9.795 µs · 240B · 3a | 5.92× | — | 43.41 µs · 208B · 7a | — | 328.5 µs · 149936B · 649a | 617 µs · 330649B · 6719a | 205.2 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.6 µs · 672B · 6a | 156.7 µs · 688B · 6a | 48.64 µs · 672B · 6a | 3.16× | — | 87.19 µs · 400B · 13a | — | 757.1 µs · 299927B · 1300a | 3.09 ms · 1822979B · 27767a | 1.226 ms · 772901B · 14463a | — | — |
| fannkuch | 672.8 µs · 34608B · 1442a | 640.4 µs · 34608B · 1442a | 181.4 µs · 34608B · 1442a | 3.71× | — | 36.13 µs · 17280B · 720a | 1.999 ms · 456578B · 25621a | 1.553 ms · 443136B · 1460a | 20.23 ms · 14005360B · 164946a | 3.394 ms · 1367678B · 16944a | — | 4.724 ms · 2501426B · 88439a |
| fnv1a64 | 114.9 µs · 16400B · 2049a | 114.6 µs · 16400B · 2049a | 1.136 µs · 16400B · 2049a | 101× | — | 902.6 ns · 0B · 0a | 165.6 µs · 120808B · 3838a | — | 1.503 ms · 608270B · 18475a | 397.8 µs · 162921B · 7429a | — | 154.4 µs · 17282B · 2074a |
| host-call | 81.61 µs · 0B · 0a | 81.6 µs · 0B · 0a | 82.14 µs · 0B · 0a | 0.993× | — | 3.311 µs · 0B · 0a | 188.2 µs · 139264B · 3073a | 129.7 µs · 22536B · 1079a | 790.4 µs · 158048B · 14585a | 106 µs · 14920B · 1799a | — | 553.5 µs · 340635B · 9231a |
| i64-wide-fib | 26.87 ms · 2913456B · 364178a | 20.28 ms · 1942304B · 242785a | 679.3 µs · 16B · 1a | 39.5× | — | 239.4 µs · 0B · 0a | 23.37 µs · 90520B · 52a | — | 156.2 ms · 64193336B · 1942305a | 360.3 ms · 253472624B · 4248839a | — | 125.3 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 1.011 ms · 0B · 0a | 1.009 ms · 0B · 0a | 60.46 µs · 0B · 0a | 16.7× | 98.84 µs · 8B · 1a | 35.06 µs · 0B · 0a | 2.075 ms · 319345B · 28655a | 1.966 ms · 704B · 2a | 2.466 ms · 4680B · 39a | 12.03 ms · 10158180B · 109494a | — | 24.13 ms · 13061305B · 394061a |
| iterative-fib | 961.1 ns · 0B · 0a | 927.3 ns · 0B · 0a | 90.52 ns · 0B · 0a | 10.6× | 85.99 ns · 8B · 1a | 11.9 ns · 0B · 0a | 24.02 µs · 90592B · 61a | 1.159 µs · 160B · 0a | 4.225 µs · 368B · 20a | 6.157 µs · 2448B · 88a | — | 6.199 µs · 944B · 81a |
| mandelbrot | 235.8 µs · 0B · 0a | 196.4 µs · 0B · 0a | 11.24 µs · 0B · 0a | 21× | — | 6.329 µs · 0B · 0a | 942.6 µs · 292345B · 25008a | 496.5 µs · 169408B · 661a | 8.533 ms · 5558653B · 104191a | 1.488 ms · 324978B · 23643a | — | 1.527 ms · 365397B · 22513a |
| map-churn | 2.52 ms · 786608B · 49a | 2.511 ms · 786608B · 49a | 681.4 µs · 786608B · 49a | 3.7× | — | 688.7 µs · 19024B · 5a | — | 11.59 ms · 7213797B · 6563a | 15.58 ms · 2369304B · 176707a | — | — | 51.05 ms · 24395152B · 725811a |
| map-items | 2.493 ms · 163232B · 4228a | 2.498 ms · 163232B · 4228a | 834.7 µs · 169984B · 4580a | 2.99× | — | 350.1 µs · 57584B · 929a | 6.615 ms · 4080460B · 69972a | — | 104.5 ms · 82246952B · 954372a | 7.477 ms · 3412836B · 134876a | — | 7.285 ms · 1747184B · 139270a |
| map-iter | 1.925 ms · 58320B · 101a | 1.915 ms · 58320B · 101a | 280 µs · 58320B · 101a | 6.88× | — | 536 µs · 19024B · 5a | — | 12.54 ms · 6177891B · 26325a | 23.32 ms · 13957138B · 201529a | — | — | 5.945 ms · 972951B · 93724a |
| map-ops | 63.66 µs · 12976B · 4a | 63.44 µs · 12976B · 4a | 12.18 µs · 12976B · 4a | 5.23× | — | 11.13 µs · 4904B · 3a | — | 284.6 µs · 114328B · 198a | 379.9 µs · 66728B · 4078a | — | — | 1.12 ms · 501521B · 15813a |
| map-string | 6.648 ms · 174184B · 9244a | 6.658 ms · 174184B · 9244a | 2.022 ms · 474864B · 12527a | 3.29× | — | 1.118 ms · 52632B · 2112a | 8.178 ms · 1463611B · 126292a | 9.496 ms · 967176B · 9917a | 16.07 ms · 590604B · 59508a | 8.799 ms · 1037321B · 80210a | — | 9.346 ms · 1281208B · 94103a |
| mat-mul | 324.8 µs · 6216B · 6a | 325.1 µs · 6216B · 6a | 8.967 µs · 6216B · 6a | 36.2× | — | 5.744 µs · 6144B · 3a | 1.325 ms · 431714B · 34871a | 677.7 µs · 143168B · 478a | 1.214 ms · 61304B · 537a | 1.464 ms · 90712B · 9350a | — | 924.3 µs · 36614B · 6036a |
| n-body | 512.9 µs · 504B · 14a | 428.1 µs · 504B · 14a | 18.53 µs · 504B · 14a | 27.7× | — | 7.36 µs · 0B · 0a | 1.46 ms · 386898B · 35892a | 1.219 ms · 258913B · 2002a | 3.274 ms · 658436B · 81545a | 2.4 ms · 382715B · 34975a | — | 1.769 ms · 445462B · 20669a |
| n-queens | 289.9 µs · 120B · 6a | 335.1 µs · 120B · 6a | 31.24 µs · 120B · 6a | 9.28× | — | 6.011 µs · 0B · 0a | 930.1 µs · 234865B · 17784a | 570 µs · 14423B · 63a | 1.096 ms · 7424B · 35a | 1.418 ms · 410346B · 5147a | — | 2.008 ms · 766007B · 33371a |
| naive-checksum | 195.9 µs · 0B · 0a | 111.5 µs · 0B · 0a | 8.702 µs · 0B · 0a | 22.5× | — | 2.759 µs · 0B · 0a | 598.3 µs · 235753B · 18206a | 485.1 µs · 174768B · 682a | 873.5 µs · 155640B · 19402a | 761.6 µs · 163817B · 20409a | — | 312.8 µs · 8977B · 2071a |
| parallel-fanout | 2.503 ms · 30280B · 461a | 2.435 ms · 30280B · 461a | 374.9 µs · 30280B · 461a | 6.68× | — | 258.5 µs · 432B · 10a | 38.79 ms · 10262776B · 1271576a | 29.99 ms · 12562176B · 49071a | 52.74 ms · 10460914B · 1307575a | 45.74 ms · 10461940B · 1307592a | — | 10.21 ms · 1056104B · 262412a |
| permutation-flips | 106.6 µs · 7680B · 128a | 106.6 µs · 7680B · 128a | 15.29 µs · 7680B · 128a | 6.97× | — | 1.88 ns · 0B · 0a | 569.2 µs · 292857B · 9856a | 233.4 µs · 78808B · 451a | 531.2 µs · 122504B · 765a | 490.3 µs · 111976B · 2368a | — | 1.002 µs · 528B · 13a |
| recursive-fib-20 | 615.4 µs · 0B · 0a | 621.4 µs · 0B · 0a | 47.2 µs · 0B · 0a | 13× | 43.27 µs · 8B · 1a | 21.56 µs · 0B · 0a | 1.913 ms · 319345B · 28655a | 2.161 ms · 704B · 2a | 3.032 ms · 4680B · 39a | 11.8 ms · 9807909B · 109494a | — | 10.54 ms · 8302658B · 192847a |
| recursive-fib-35 | 836.8 ms · 0B · 0a | 840.2 ms · 0B · 0a | 63.86 ms · 0B · 0a | 13.1× | 58.18 ms · 8B · 1a | 29.2 ms · 0B · 0a | 2.562 s · 312797344B · 39088167a | 2.953 s · 971008B · 3793a | 4.028 s · 375360B · 46373a | 15.86 s · 13378019888B · 149349978a | — | — |
| sieve | 15.65 µs · 1048B · 2a | 15.69 µs · 1048B · 2a | 943.2 ns · 1048B · 2a | 16.6× | 1.036 µs · 8B · 1a | 352.2 ns · 0B · 0a | 141.7 µs · 122504B · 1611a | 51.41 µs · 18416B · 44a | 84.62 µs · 1872B · 25a | 77.88 µs · 5704B · 30a | — | 81.38 µs · 4368B · 795a |
| sort-stress | 395.4 µs · 5136B · 512a | 378 µs · 5136B · 512a | 12.66 µs · 5136B · 512a | 31.2× | — | 5.857 µs · 1024B · 2a | 1.248 ms · 270945B · 19965a | 846.3 µs · 36567B · 365a | 1.795 ms · 49104B · 3621a | 1.784 ms · 23448B · 2034a | — | 924.9 µs · 17474B · 1708a |
| spectral-norm | 445.2 µs · 648B · 6a | 354.8 µs · 648B · 6a | 8.242 µs · 648B · 6a | 54× | — | 7.044 µs · 576B · 3a | 1.98 ms · 571371B · 54822a | 1.074 ms · 234784B · 925a | 2.442 ms · 275338B · 33729a | 4.641 ms · 2457137B · 52718a | — | 4.02 ms · 2447996B · 74233a |
| string-build | 617.9 µs · 85408B · 4107a | 609.9 µs · 85408B · 4107a | 516.1 µs · 85408B · 4107a | 1.2× | — | 390.9 µs · 855889B · 5001a | 2.491 ms · 2211272B · 36101a | 2.304 ms · 1078111B · 13859a | 3.217 ms · 1147383B · 26883a | 2.529 ms · 1326243B · 24469a | — | 3.13 ms · 2372776B · 41432a |
| string-compare | 1.029 ms · 21136B · 1284a | 1.026 ms · 21136B · 1284a | 203.1 µs · 21136B · 1284a | 5.07× | — | 63.08 µs · 9632B · 1585a | 1.658 ms · 296282B · 20528a | 1.122 ms · 59712B · 3431a | 2.33 ms · 50744B · 3848a | 1.835 ms · 209521B · 5520a | — | 2.373 ms · 503615B · 31846a |
| struct-tree-walk | 270.7 µs · 768B · 8a | 270.3 µs · 768B · 8a | 110.8 µs · 768B · 8a | 2.44× | — | 1.899 ns · 0B · 0a | 664.8 µs · 458379B · 5114a | 1.342 ms · 818512B · 11253a | 1.078 ms · 558962B · 6149a | 3.382 ms · 2570661B · 34797a | — | 1.188 µs · 600B · 17a |
| tail-ping-pong | 22.05 µs · 0B · 0a | 21.98 µs · 0B · 0a | 472.9 ns · 0B · 0a | 46.6× | — | 891.1 ns · 0B · 0a | 109.4 µs · 106112B · 2001a | 36.98 µs · 21856B · 85a | 110.4 µs · 13984B · 1726a | 116.9 µs · 14280B · 1731a | — | 533.1 µs · 348835B · 9016a |
| tail-sum | 22.04 µs · 0B · 0a | 22.05 µs · 0B · 0a | 676.8 ns · 0B · 0a | 32.6× | — | 301 ns · 0B · 0a | 109.1 µs · 106112B · 2001a | 36.51 µs · 21856B · 85a | 110.6 µs · 13984B · 1726a | 116.8 µs · 14280B · 1731a | — | 84.59 µs · 4608B · 1017a |
| typed-array-sum | 6.494 µs · 0B · 0a | 5.959 µs · 0B · 0a | 284.6 ns · 0B · 0a | 22.8× | 266.3 ns · 8B · 1a | 1.876 ns · 0B · 0a | 45.51 µs · 94208B · 513a | 8.55 µs · 4000B · 15a | 27.04 µs · 2080B · 238a | 17.2 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.1 µs · 18424B · 2046a | 104.8 µs · 18424B · 2046a | 1.389 µs · 18424B · 2046a | 75.7× | — | 360 ns · 0B · 0a | 104.6 µs · 107608B · 2188a | — | 919.9 µs · 447267B · 12736a | 400.8 µs · 199938B · 7772a | — | 101.9 µs · 13545B · 1317a |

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
