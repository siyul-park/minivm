# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.474 µs · 0B · 0a | 8.512 µs · 0B · 0a | 5.269 µs · 0B · 0a | 1.61× | — | 2.288 µs · 1024B · 128a | 37.98 µs · 96289B · 388a | 17.9 µs · 14376B · 256a | 73.38 µs · 78016B · 770a | 14.4 µs · 5712B · 266a | — | 31.6 µs · 2308B · 276a |
| any-add-fused | 5.863 ms · 0B · 0a | 5.894 ms · 0B · 0a | 144.9 µs · 0B · 0a | 40.5× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.63 ms · 1600942B · 200021a |
| any-add-split | 8.386 ms · 0B · 0a | 5.883 ms · 0B · 0a | 146.2 µs · 0B · 0a | 57.4× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.57 ms · 1600942B · 200021a |
| async-gather | 219.7 µs · 106696B · 1143a | 221.2 µs · 106696B · 1143a | 223.1 µs · 174568B · 1841a | 0.985× | — | 208.9 µs · 3384B · 66a | — | 1.837 ms · 7219452B · 3249a | 1.428 ms · 777238B · 9707a | 439.7 µs · 186106B · 4529a | — | — |
| binary-trees | 1.765 ms · 768B · 8a | 1.767 ms · 768B · 8a | 615.9 µs · 768B · 8a | 2.87× | — | 310.3 µs · 201936B · 8414a | 4.011 ms · 1468184B · 62877a | 10.84 ms · 6995687B · 92703a | 9.415 ms · 5198702B · 69052a | 28.25 ms · 19457621B · 280714a | — | 28.55 ms · 15128170B · 446106a |
| branch-tree | 1.008 µs · 0B · 0a | 20.44 ns · 0B · 0a | 102.3 ns · 0B · 0a | 9.85× | 628 ns · 16B · 1a | 160.4 ns · 0B · 0a | 46.54 µs · 95384B · 660a | 15.16 µs · 2464B · 9a | 26.85 µs · 1992B · 196a | 24.44 µs · 2168B · 203a | — | 20.81 µs · 1640B · 219a |
| channel-pingpong | 550 µs · 133984B · 5168a | 550.6 µs · 133984B · 5168a | 570 µs · 133984B · 5168a | 0.965× | — | 190.4 µs · 262B · 3a | — | — | — | — | — | 406.3 µs · 34963B · 3117a |
| checked-sum | 5.347 ms · 0B · 0a | 4.968 ms · 0B · 0a | 239 µs · 0B · 0a | 22.4× | — | 87.96 µs · 0B · 0a | 15.93 ms · 4090061B · 499991a | — | 31.36 ms · 4780620B · 597520a | 18.08 ms · 3982818B · 497781a | — | 16.19 ms · 1601025B · 200022a |
| closure-counter | 5.376 µs · 64B · 2a | 5.357 µs · 64B · 2a | 922.3 ns · 64B · 2a | 5.83× | — | 40.11 ns · 0B · 0a | 42.14 µs · 92272B · 261a | 12.87 µs · 152B · 3a | 19.26 µs · 1264B · 13a | 83.77 µs · 58312B · 659a | — | 88.42 µs · 35628B · 922a |
| coroutine-gen | 56.04 µs · 240B · 3a | 56.22 µs · 240B · 3a | 9.609 µs · 240B · 3a | 5.83× | — | 41.65 µs · 208B · 7a | — | 327.9 µs · 149936B · 649a | 628.1 µs · 330650B · 6719a | 206.1 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.7 µs · 672B · 6a | 151.8 µs · 688B · 6a | 48.09 µs · 672B · 6a | 3.11× | — | 86.52 µs · 400B · 13a | — | 756.4 µs · 299927B · 1300a | 3.11 ms · 1822978B · 27767a | 1.243 ms · 772901B · 14463a | — | — |
| fannkuch | 673.1 µs · 34608B · 1442a | 641.7 µs · 34608B · 1442a | 182.3 µs · 34608B · 1442a | 3.69× | — | 36.46 µs · 17280B · 720a | 2.071 ms · 456578B · 25621a | 1.568 ms · 443135B · 1460a | 20.31 ms · 14005338B · 164946a | 3.507 ms · 1367678B · 16944a | — | 4.821 ms · 2501432B · 88439a |
| fnv1a64 | 115.8 µs · 16400B · 2049a | 113.5 µs · 16400B · 2049a | 1.147 µs · 16400B · 2049a | 101× | — | 903.1 ns · 0B · 0a | 165.5 µs · 120808B · 3838a | — | 1.527 ms · 608270B · 18475a | 409.5 µs · 162921B · 7429a | — | 154 µs · 17282B · 2074a |
| host-call | 80.21 µs · 0B · 0a | 80.08 µs · 0B · 0a | 80.07 µs · 0B · 0a | 1× | — | 3.312 µs · 0B · 0a | 186.9 µs · 139264B · 3073a | 133.9 µs · 22536B · 1079a | 836.6 µs · 158048B · 14585a | 105.3 µs · 14920B · 1799a | — | 580.4 µs · 340638B · 9231a |
| i64-wide-fib | 26.75 ms · 2913456B · 364178a | 20.14 ms · 1942304B · 242785a | 680.6 µs · 16B · 1a | 39.3× | — | 238.6 µs · 0B · 0a | 23.84 µs · 90520B · 52a | — | 167.9 ms · 64193296B · 1942305a | 367.2 ms · 253472864B · 4248839a | — | 131.2 ms · 98686602B · 2138708a |
| indirect-recursive-fib | 1.004 ms · 0B · 0a | 1.004 ms · 0B · 0a | 60.47 µs · 0B · 0a | 16.6× | 100.2 µs · 8B · 1a | 34.78 µs · 0B · 0a | 2.107 ms · 319345B · 28655a | 1.944 ms · 704B · 2a | 2.554 ms · 4680B · 39a | 12.26 ms · 10158182B · 109494a | — | 24.48 ms · 13061304B · 394061a |
| iterative-fib | 941.7 ns · 0B · 0a | 929.4 ns · 0B · 0a | 96.49 ns · 0B · 0a | 9.76× | 85.3 ns · 8B · 1a | 11.92 ns · 0B · 0a | 24.82 µs · 90592B · 61a | 1.154 µs · 160B · 0a | 4.248 µs · 368B · 20a | 6.362 µs · 2448B · 88a | — | 6.208 µs · 944B · 81a |
| mandelbrot | 242.9 µs · 0B · 0a | 197.5 µs · 0B · 0a | 11.26 µs · 0B · 0a | 21.6× | — | 6.327 µs · 0B · 0a | 977.2 µs · 292345B · 25008a | 493.7 µs · 169408B · 661a | 8.635 ms · 5558649B · 104191a | 1.512 ms · 324978B · 23643a | — | 1.539 ms · 365401B · 22513a |
| map-churn | 2.61 ms · 786608B · 49a | 2.602 ms · 786608B · 49a | 719.4 µs · 786608B · 49a | 3.63× | — | 693.3 µs · 19024B · 5a | — | 11.91 ms · 7213778B · 6563a | 15.85 ms · 2369294B · 176707a | — | — | 53.38 ms · 24395138B · 725811a |
| map-items | 2.474 ms · 163232B · 4228a | 2.475 ms · 163232B · 4228a | 848.3 µs · 169984B · 4580a | 2.92× | — | 358.3 µs · 57584B · 929a | 6.783 ms · 4080457B · 69972a | — | 106.7 ms · 82246920B · 954372a | 7.568 ms · 3412808B · 134876a | — | 7.367 ms · 1747199B · 139270a |
| map-iter | 1.94 ms · 58320B · 101a | 1.933 ms · 58320B · 101a | 284.9 µs · 58320B · 101a | 6.81× | — | 538.9 µs · 19024B · 5a | — | 12.78 ms · 6177860B · 26325a | 23.95 ms · 13957137B · 201529a | — | — | 6.044 ms · 972951B · 93724a |
| map-ops | 64.31 µs · 12976B · 4a | 64.05 µs · 12976B · 4a | 12.3 µs · 12976B · 4a | 5.23× | — | 11.4 µs · 4904B · 3a | — | 282.1 µs · 114328B · 198a | 390.8 µs · 66728B · 4078a | — | — | 1.145 ms · 501519B · 15813a |
| map-string | 6.691 ms · 174184B · 9244a | 6.655 ms · 174184B · 9244a | 1.99 ms · 234136B · 11633a | 3.36× | — | 1.116 ms · 52632B · 2112a | 8.434 ms · 1463606B · 126292a | 9.547 ms · 967116B · 9917a | 16.42 ms · 590607B · 59508a | 8.869 ms · 1037350B · 80210a | — | 9.381 ms · 1281230B · 94104a |
| mat-mul | 324.5 µs · 6216B · 6a | 325.3 µs · 6216B · 6a | 9.047 µs · 6216B · 6a | 35.9× | — | 5.732 µs · 6144B · 3a | 1.407 ms · 431714B · 34871a | 667.3 µs · 143168B · 478a | 1.223 ms · 61304B · 537a | 1.467 ms · 90712B · 9350a | — | 923.2 µs · 36614B · 6036a |
| n-body | 514 µs · 504B · 14a | 433.3 µs · 504B · 14a | 18.68 µs · 504B · 14a | 27.5× | — | 7.346 µs · 0B · 0a | 1.532 ms · 386897B · 35892a | 1.239 ms · 258913B · 2002a | 3.431 ms · 658436B · 81545a | 2.451 ms · 382714B · 34975a | — | 1.795 ms · 445469B · 20669a |
| n-queens | 288.6 µs · 120B · 6a | 332.8 µs · 120B · 6a | 31.19 µs · 120B · 6a | 9.25× | — | 6.006 µs · 0B · 0a | 974.4 µs · 234865B · 17784a | 569.8 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.468 ms · 410346B · 5147a | — | 2.053 ms · 766004B · 33371a |
| naive-checksum | 195.3 µs · 0B · 0a | 111.8 µs · 0B · 0a | 8.703 µs · 0B · 0a | 22.4× | — | 2.758 µs · 0B · 0a | 634.7 µs · 235753B · 18206a | 482.8 µs · 174768B · 682a | 892.1 µs · 155640B · 19402a | 804.4 µs · 163816B · 20409a | — | 313.5 µs · 8977B · 2071a |
| permutation-flips | 107.3 µs · 7680B · 128a | 106.8 µs · 7680B · 128a | 16.24 µs · 7680B · 128a | 6.61× | — | 1.864 ns · 0B · 0a | 586.9 µs · 292858B · 9856a | 237.4 µs · 78808B · 451a | 539.5 µs · 122504B · 765a | 502.7 µs · 111976B · 2368a | — | 1.053 µs · 528B · 13a |
| recursive-fib-20 | 619.9 µs · 0B · 0a | 614 µs · 0B · 0a | 47.04 µs · 0B · 0a | 13.2× | 42.71 µs · 8B · 1a | 21.57 µs · 0B · 0a | 1.972 ms · 319345B · 28655a | 2.162 ms · 704B · 2a | 2.975 ms · 4680B · 39a | 11.97 ms · 9807914B · 109494a | — | 11.21 ms · 8302687B · 192848a |
| recursive-fib-35 | 824.9 ms · 0B · 0a | 833.2 ms · 0B · 0a | 63.89 ms · 0B · 0a | 12.9× | 58.19 ms · 8B · 1a | 29.15 ms · 0B · 0a | 2.684 s · 312797888B · 39088171a | 2.949 s · 971008B · 3793a | 4.046 s · 375360B · 46373a | 16.52 s · 13378016160B · 149349961a | — | — |
| sieve | 15.72 µs · 1048B · 2a | 15.6 µs · 1048B · 2a | 945 ns · 1048B · 2a | 16.6× | 1.045 µs · 8B · 1a | 350.9 ns · 0B · 0a | 144.5 µs · 122504B · 1611a | 50.8 µs · 18416B · 44a | 83.89 µs · 1872B · 25a | 77.61 µs · 5704B · 30a | — | 82.05 µs · 4368B · 795a |
| sort-stress | 394.1 µs · 5136B · 512a | 378 µs · 5136B · 512a | 12.63 µs · 5136B · 512a | 31.2× | — | 5.848 µs · 1024B · 2a | 1.318 ms · 270945B · 19965a | 850.2 µs · 36568B · 365a | 1.79 ms · 49104B · 3621a | 1.774 ms · 23448B · 2034a | — | 923.6 µs · 17475B · 1708a |
| spectral-norm | 440.3 µs · 648B · 6a | 357 µs · 648B · 6a | 8.232 µs · 648B · 6a | 53.5× | — | 7.077 µs · 576B · 3a | 2.142 ms · 571371B · 54822a | 1.079 ms · 234784B · 925a | 2.54 ms · 275337B · 33729a | 4.935 ms · 2457139B · 52718a | — | 4.437 ms · 2448008B · 74233a |
| string-build | 640.1 µs · 85408B · 4107a | 627.8 µs · 85408B · 4107a | 532 µs · 85408B · 4107a | 1.2× | — | 389.6 µs · 855888B · 5001a | 2.536 ms · 2211274B · 36101a | 2.374 ms · 1078110B · 13859a | 3.271 ms · 1147381B · 26883a | 2.575 ms · 1326244B · 24469a | — | 3.251 ms · 2372796B · 41432a |
| string-compare | 1.043 ms · 21136B · 1284a | 1.029 ms · 21136B · 1284a | 207 µs · 21136B · 1284a | 5.04× | — | 65.55 µs · 9632B · 1585a | 1.702 ms · 296281B · 20528a | 1.157 ms · 59712B · 3431a | 2.338 ms · 50744B · 3848a | 1.837 ms · 209521B · 5520a | — | 2.417 ms · 503614B · 31846a |
| struct-tree-walk | 267.4 µs · 768B · 8a | 266.6 µs · 768B · 8a | 110.9 µs · 768B · 8a | 2.41× | — | 1.865 ns · 0B · 0a | 666.2 µs · 458379B · 5114a | 1.416 ms · 818511B · 11253a | 1.13 ms · 558961B · 6149a | 3.582 ms · 2570662B · 34797a | — | 1.277 µs · 600B · 17a |
| tail-ping-pong | 22.07 µs · 0B · 0a | 22.1 µs · 0B · 0a | 463.8 ns · 0B · 0a | 47.6× | — | 891.6 ns · 0B · 0a | 110.7 µs · 106112B · 2001a | 35.9 µs · 21856B · 85a | 112.9 µs · 13984B · 1726a | 118.4 µs · 14280B · 1731a | — | 565.9 µs · 348835B · 9016a |
| tail-sum | 22.08 µs · 0B · 0a | 22.13 µs · 0B · 0a | 671 ns · 0B · 0a | 32.9× | — | 301.1 ns · 0B · 0a | 110.6 µs · 106112B · 2001a | 35.66 µs · 21856B · 85a | 114 µs · 13984B · 1726a | 116.9 µs · 14280B · 1731a | — | 84.72 µs · 4608B · 1017a |
| typed-array-sum | 5.839 µs · 0B · 0a | 5.876 µs · 0B · 0a | 290 ns · 0B · 0a | 20.1× | 265.1 ns · 8B · 1a | 1.869 ns · 0B · 0a | 46.61 µs · 94208B · 513a | 8.431 µs · 4000B · 15a | 27.25 µs · 2080B · 238a | 17.41 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108 µs · 18424B · 2046a | 107.6 µs · 18424B · 2046a | 1.371 µs · 18424B · 2046a | 78.8× | — | 360.1 ns · 0B · 0a | 107 µs · 107608B · 2188a | — | 1.038 ms · 447265B · 12736a | 456.8 µs · 199938B · 7772a | — | 101.6 µs · 13545B · 1317a |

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
