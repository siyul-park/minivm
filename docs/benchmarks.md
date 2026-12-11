# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.583 µs · 0B · 0a | 8.577 µs · 0B · 0a | 5.434 µs · 0B · 0a | 1.58× | — | 2.3 µs · 1024B · 128a | 38.13 µs · 96288B · 388a | 17.8 µs · 14376B · 256a | 70.98 µs · 78016B · 770a | 14.57 µs · 5712B · 266a | — | 31.52 µs · 2308B · 276a |
| any-add-fused | 5.96 ms · 0B · 0a | 5.94 ms · 0B · 0a | 145 µs · 0B · 0a | 41.1× | — | 42.88 µs · 0B · 0a | — | — | — | — | — | 14.91 ms · 1600933B · 200021a |
| any-add-split | 8.336 ms · 0B · 0a | 5.951 ms · 0B · 0a | 145.6 µs · 0B · 0a | 57.2× | — | 42.87 µs · 0B · 0a | — | — | — | — | — | 14.99 ms · 1600943B · 200021a |
| async-gather | 204.9 µs · 97400B · 429a | 204.6 µs · 97400B · 429a | 211.9 µs · 165264B · 1238a | 0.967× | — | 169.8 µs · 3377B · 66a | — | 1.795 ms · 7219453B · 3249a | 1.391 ms · 777239B · 9707a | 436.1 µs · 186106B · 4529a | — | 351.2 µs · 60319B · 2660a |
| binary-trees | 1.769 ms · 768B · 8a | 1.769 ms · 768B · 8a | 614.2 µs · 768B · 8a | 2.88× | — | 305.8 µs · 201936B · 8414a | 3.958 ms · 1468185B · 62877a | 10.52 ms · 6995681B · 92703a | 9.301 ms · 5198703B · 69052a | 27.5 ms · 19457619B · 280714a | — | 30.66 ms · 15128178B · 446106a |
| branch-tree | 1.03 µs · 0B · 0a | 20.13 ns · 0B · 0a | 106.2 ns · 0B · 0a | 9.7× | 629.4 ns · 16B · 1a | 160.5 ns · 0B · 0a | 45.04 µs · 95384B · 660a | 15.33 µs · 2463B · 9a | 27.02 µs · 1992B · 196a | 24.5 µs · 2168B · 203a | — | 20.69 µs · 1640B · 219a |
| channel-pingpong | 477.7 µs · 60600B · 2081a | 473.2 µs · 60600B · 2081a | 565.6 µs · 60600B · 2081a | 0.845× | — | 191.4 µs · 263B · 3a | — | — | — | — | — | 404.8 µs · 34965B · 3117a |
| checked-sum | 5.35 ms · 0B · 0a | 4.949 ms · 0B · 0a | 239.3 µs · 0B · 0a | 22.4× | — | 88.08 µs · 0B · 0a | 16.35 ms · 4090053B · 499991a | — | 32.89 ms · 4780622B · 597520a | 18.52 ms · 3982819B · 497781a | — | 16.44 ms · 1600979B · 200022a |
| closure-counter | 5.309 µs · 64B · 2a | 5.281 µs · 64B · 2a | 934.8 ns · 64B · 2a | 5.68× | — | 40.18 ns · 0B · 0a | 38.88 µs · 92272B · 261a | 13.06 µs · 151B · 3a | 19.12 µs · 1264B · 13a | 83.08 µs · 58312B · 659a | — | 93.58 µs · 35628B · 922a |
| coroutine-gen | 58.06 µs · 240B · 3a | 58.24 µs · 240B · 3a | 9.704 µs · 240B · 3a | 5.98× | — | 42.68 µs · 208B · 7a | — | 339 µs · 149936B · 649a | 628 µs · 330649B · 6719a | 211.9 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 154.3 µs · 672B · 6a | 156.8 µs · 688B · 6a | 48.9 µs · 672B · 6a | 3.16× | — | 88.05 µs · 400B · 13a | — | 751.8 µs · 299928B · 1300a | 3.056 ms · 1822978B · 27767a | 1.201 ms · 772900B · 14463a | — | — |
| fannkuch | 678.2 µs · 34608B · 1442a | 645.2 µs · 34608B · 1442a | 190.6 µs · 34608B · 1442a | 3.56× | — | 35.92 µs · 17280B · 720a | 2.058 ms · 456578B · 25621a | 1.535 ms · 443135B · 1460a | 20.25 ms · 14005346B · 164946a | 3.445 ms · 1367678B · 16944a | — | 4.855 ms · 2501427B · 88439a |
| fnv1a64 | 119.9 µs · 16400B · 2049a | 118.8 µs · 16400B · 2049a | 1.14 µs · 16400B · 2049a | 105× | — | 903.9 ns · 0B · 0a | 167.3 µs · 120808B · 3838a | — | 1.529 ms · 608274B · 18475a | 418.9 µs · 162921B · 7429a | — | 156.5 µs · 17283B · 2074a |
| host-call | 81.83 µs · 0B · 0a | 81.93 µs · 0B · 0a | 81.76 µs · 0B · 0a | 1× | — | 3.32 µs · 0B · 0a | 185.1 µs · 139264B · 3073a | 132.7 µs · 22536B · 1079a | 841.9 µs · 158048B · 14585a | 109.3 µs · 14920B · 1799a | — | 605.5 µs · 340635B · 9231a |
| i64-wide-fib | 27.57 ms · 2913440B · 364178a | 20.52 ms · 1942304B · 242785a | 680.5 µs · 16B · 1a | 40.5× | — | 239.8 µs · 0B · 0a | 23.18 µs · 90520B · 52a | — | 163.3 ms · 64193352B · 1942305a | 361.4 ms · 253472976B · 4248841a | — | 136.4 ms · 98686586B · 2138708a |
| indirect-recursive-fib | 1.012 ms · 0B · 0a | 1.012 ms · 0B · 0a | 60.62 µs · 0B · 0a | 16.7× | 99.16 µs · 8B · 1a | 34.98 µs · 0B · 0a | 2.116 ms · 319345B · 28655a | 1.959 ms · 703B · 2a | 2.471 ms · 4680B · 39a | 11.8 ms · 10158182B · 109494a | — | 25.88 ms · 13061317B · 394061a |
| iterative-fib | 937.9 ns · 0B · 0a | 928.3 ns · 0B · 0a | 90.55 ns · 0B · 0a | 10.4× | 87.84 ns · 8B · 1a | 11.91 ns · 0B · 0a | 25.98 µs · 90592B · 61a | 1.16 µs · 160B · 0a | 4.322 µs · 368B · 20a | 6.349 µs · 2448B · 88a | — | 6.276 µs · 944B · 81a |
| mandelbrot | 236.8 µs · 0B · 0a | 196.8 µs · 0B · 0a | 11.28 µs · 0B · 0a | 21× | — | 6.328 µs · 0B · 0a | 985.1 µs · 292345B · 25008a | 493.4 µs · 169408B · 661a | 8.617 ms · 5558653B · 104191a | 1.526 ms · 324978B · 23643a | — | 1.569 ms · 365401B · 22513a |
| map-churn | 2.52 ms · 786608B · 49a | 2.515 ms · 786608B · 49a | 678.9 µs · 786608B · 49a | 3.71× | — | 690.8 µs · 19024B · 5a | — | 11.57 ms · 7213776B · 6563a | 16.37 ms · 2369294B · 176707a | — | — | 54.27 ms · 24395168B · 725811a |
| map-items | 2.51 ms · 163232B · 4228a | 2.506 ms · 163232B · 4228a | 853.5 µs · 169984B · 4580a | 2.94× | — | 350.8 µs · 57584B · 929a | 6.618 ms · 4080466B · 69972a | — | 104 ms · 82246898B · 954372a | 7.53 ms · 3412830B · 134877a | — | 7.309 ms · 1747163B · 139270a |
| map-iter | 1.93 ms · 58320B · 101a | 1.929 ms · 58320B · 101a | 279.3 µs · 58320B · 101a | 6.91× | — | 537.4 µs · 19024B · 5a | — | 12.47 ms · 6177865B · 26325a | 23.36 ms · 13957131B · 201529a | — | — | 5.976 ms · 972948B · 93724a |
| map-ops | 63.44 µs · 12976B · 4a | 63.65 µs · 12976B · 4a | 11.97 µs · 12976B · 4a | 5.3× | — | 11.04 µs · 4904B · 3a | — | 281 µs · 114327B · 198a | 385.4 µs · 66728B · 4078a | — | — | 1.155 ms · 501518B · 15813a |
| map-string | 6.685 ms · 174184B · 9244a | 6.704 ms · 174184B · 9244a | 2.001 ms · 638640B · 12490a | 3.34× | — | 1.12 ms · 52632B · 2112a | 8.34 ms · 1463604B · 126292a | 9.529 ms · 967116B · 9917a | 16.21 ms · 590599B · 59508a | 8.887 ms · 1037367B · 80210a | — | 9.356 ms · 1281224B · 94104a |
| mat-mul | 325.4 µs · 6216B · 6a | 329.4 µs · 6216B · 6a | 8.852 µs · 6216B · 6a | 36.8× | — | 5.59 µs · 6144B · 3a | 1.383 ms · 431714B · 34871a | 677.6 µs · 143168B · 478a | 1.216 ms · 61304B · 537a | 1.488 ms · 90713B · 9350a | — | 923.9 µs · 36613B · 6036a |
| n-body | 513.7 µs · 504B · 14a | 428.6 µs · 504B · 14a | 18.63 µs · 504B · 14a | 27.6× | — | 7.371 µs · 0B · 0a | 1.535 ms · 386897B · 35892a | 1.225 ms · 258913B · 2002a | 3.317 ms · 658436B · 81545a | 2.437 ms · 382714B · 34975a | — | 1.758 ms · 445462B · 20669a |
| n-queens | 290 µs · 120B · 6a | 334.9 µs · 120B · 6a | 31.3 µs · 120B · 6a | 9.27× | — | 6.016 µs · 0B · 0a | 967.3 µs · 234865B · 17784a | 572.8 µs · 14423B · 63a | 1.104 ms · 7424B · 35a | 1.472 ms · 410346B · 5147a | — | 2.019 ms · 766002B · 33371a |
| naive-checksum | 195.2 µs · 0B · 0a | 112.3 µs · 0B · 0a | 8.74 µs · 0B · 0a | 22.3× | — | 2.763 µs · 0B · 0a | 637.7 µs · 235753B · 18206a | 482.6 µs · 174768B · 682a | 872.2 µs · 155641B · 19402a | 776.7 µs · 163817B · 20409a | — | 314.4 µs · 8977B · 2071a |
| parallel-fanout | 2.522 ms · 30336B · 463a | 2.466 ms · 30224B · 459a | 376.3 µs · 30280B · 461a | 6.7× | — | 259.6 µs · 432B · 10a | 41.33 ms · 10262774B · 1271576a | 30.31 ms · 12562176B · 49071a | 54.71 ms · 10460917B · 1307575a | 47.56 ms · 10461924B · 1307592a | — | 10.05 ms · 1056108B · 262412a |
| permutation-flips | 106.7 µs · 7680B · 128a | 107.1 µs · 7680B · 128a | 16.13 µs · 7680B · 128a | 6.61× | — | 1.882 ns · 0B · 0a | 574.2 µs · 292857B · 9856a | 237.6 µs · 78808B · 451a | 539.6 µs · 122504B · 765a | 504.4 µs · 111976B · 2368a | — | 1.05 µs · 528B · 13a |
| recursive-fib-20 | 614.3 µs · 0B · 0a | 621.6 µs · 0B · 0a | 47.29 µs · 0B · 0a | 13× | 42.83 µs · 8B · 1a | 21.53 µs · 0B · 0a | 1.99 ms · 319345B · 28655a | 2.163 ms · 704B · 2a | 2.967 ms · 4680B · 39a | 11.93 ms · 9807913B · 109494a | — | 10.73 ms · 8302690B · 192848a |
| recursive-fib-35 | 836.8 ms · 0B · 0a | 842.3 ms · 0B · 0a | 64.01 ms · 0B · 0a | 13.1× | 58.29 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.661 s · 312797424B · 39088167a | 2.958 s · 971008B · 3793a | 4.036 s · 375360B · 46373a | 15.83 s · 13378017824B · 149349980a | — | — |
| sieve | 15.64 µs · 1048B · 2a | 15.76 µs · 1048B · 2a | 915.7 ns · 1048B · 2a | 17.1× | 1.035 µs · 8B · 1a | 352.7 ns · 0B · 0a | 139.1 µs · 122504B · 1611a | 51.05 µs · 18416B · 44a | 84.62 µs · 1872B · 25a | 77.93 µs · 5704B · 30a | — | 81.65 µs · 4368B · 795a |
| sort-stress | 394.5 µs · 5136B · 512a | 379.6 µs · 5136B · 512a | 12.71 µs · 5136B · 512a | 31× | — | 5.811 µs · 1024B · 2a | 1.313 ms · 270945B · 19965a | 849.8 µs · 36568B · 365a | 1.804 ms · 49104B · 3621a | 1.791 ms · 23448B · 2034a | — | 930.3 µs · 17474B · 1708a |
| spectral-norm | 445.2 µs · 648B · 6a | 355.3 µs · 648B · 6a | 8.271 µs · 648B · 6a | 53.8× | — | 7.085 µs · 576B · 3a | 2.132 ms · 571371B · 54822a | 1.084 ms · 234783B · 925a | 2.568 ms · 275337B · 33729a | 4.773 ms · 2457136B · 52718a | — | 4.256 ms · 2447993B · 74233a |
| string-build | 644.9 µs · 85408B · 4107a | 631.3 µs · 85408B · 4107a | 529 µs · 85408B · 4107a | 1.22× | — | 356.3 µs · 855888B · 5001a | 2.4 ms · 2211274B · 36101a | 2.287 ms · 1078111B · 13859a | 3.205 ms · 1147385B · 26883a | 2.51 ms · 1326244B · 24469a | — | 3.104 ms · 2372781B · 41432a |
| string-compare | 1.034 ms · 21136B · 1284a | 1.034 ms · 21136B · 1284a | 208.8 µs · 21136B · 1284a | 4.95× | — | 65.94 µs · 9632B · 1585a | 1.706 ms · 296282B · 20528a | 1.139 ms · 59712B · 3431a | 2.351 ms · 50744B · 3848a | 1.879 ms · 209521B · 5520a | — | 2.475 ms · 503607B · 31846a |
| struct-tree-walk | 271.2 µs · 768B · 8a | 270.9 µs · 768B · 8a | 111.1 µs · 768B · 8a | 2.44× | — | 1.901 ns · 0B · 0a | 655.7 µs · 458379B · 5114a | 1.371 ms · 818513B · 11253a | 1.09 ms · 558961B · 6149a | 3.454 ms · 2570664B · 34797a | — | 1.25 µs · 600B · 17a |
| tail-ping-pong | 22.1 µs · 0B · 0a | 22.02 µs · 0B · 0a | 470.6 ns · 0B · 0a | 47× | — | 892.2 ns · 0B · 0a | 106.4 µs · 106112B · 2001a | 36.06 µs · 21856B · 85a | 113.1 µs · 13984B · 1726a | 119.8 µs · 14280B · 1731a | — | 563.8 µs · 348833B · 9016a |
| tail-sum | 22.17 µs · 0B · 0a | 22.07 µs · 0B · 0a | 666.5 ns · 0B · 0a | 33.3× | — | 301.4 ns · 0B · 0a | 107.1 µs · 106112B · 2001a | 35.83 µs · 21856B · 85a | 113.6 µs · 13984B · 1726a | 120.1 µs · 14280B · 1731a | — | 85.39 µs · 4608B · 1017a |
| typed-array-sum | 5.98 µs · 0B · 0a | 6.017 µs · 0B · 0a | 274.3 ns · 0B · 0a | 21.8× | 267.8 ns · 8B · 1a | 1.879 ns · 0B · 0a | 43.52 µs · 94208B · 513a | 8.375 µs · 4000B · 15a | 27.52 µs · 2080B · 238a | 17.68 µs · 2496B · 246a | — | — |
| xorshift-i64 | 109.3 µs · 18424B · 2046a | 109.7 µs · 18424B · 2046a | 1.311 µs · 18424B · 2046a | 83.3× | — | 361.1 ns · 0B · 0a | 103.1 µs · 107608B · 2188a | — | 1.004 ms · 447264B · 12736a | 440 µs · 199938B · 7772a | — | 104.6 µs · 13545B · 1317a |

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
