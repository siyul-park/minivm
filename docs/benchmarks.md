# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.316 µs · 0B · 0a | 6.306 µs · 0B · 0a | 3.915 µs · 0B · 0a | 1.61× | — | 1.939 µs · 1024B · 128a | 26.72 µs · 96288B · 388a | 14.07 µs · 14376B · 256a | 58.37 µs · 78016B · 770a | 10.77 µs · 5712B · 266a | — | 22.58 µs · 2308B · 276a |
| any-add-fused | 4.645 ms · 0B · 0a | 4.641 ms · 0B · 0a | 117.1 µs · 0B · 0a | 39.7× | — | 31.42 µs · 0B · 0a | — | — | — | — | — | 9.997 ms · 1600907B · 200020a |
| any-add-split | 6.418 ms · 0B · 0a | 4.624 ms · 0B · 0a | 115.6 µs · 0B · 0a | 55.5× | — | 31.38 µs · 0B · 0a | — | — | — | — | — | 9.843 ms · 1600909B · 200021a |
| async-gather | 157.8 µs · 97400B · 429a | 157.9 µs · 97400B · 429a | 159.7 µs · 162704B · 1429a | 0.988× | — | 187.3 µs · 3382B · 66a | — | 1.29 ms · 7219452B · 3249a | 1.081 ms · 777241B · 9707a | 324.8 µs · 186105B · 4529a | — | 320.2 µs · 60320B · 2660a |
| binary-trees | 1.208 ms · 768B · 8a | 1.211 ms · 768B · 8a | 444.7 µs · 768B · 8a | 2.72× | — | 236.5 µs · 201936B · 8414a | 3.064 ms · 1468184B · 62877a | 8.414 ms · 6995677B · 92703a | 7.129 ms · 5198698B · 69052a | 21.36 ms · 19457589B · 280714a | — | 21.95 ms · 15128168B · 446106a |
| branch-tree | 830.2 ns · 0B · 0a | 14.8 ns · 0B · 0a | 74.05 ns · 0B · 0a | 11.2× | 643.7 ns · 16B · 1a | 109.7 ns · 0B · 0a | 34.9 µs · 95384B · 660a | 11.16 µs · 2463B · 9a | 20.16 µs · 1992B · 196a | 17.49 µs · 2168B · 203a | — | 14.57 µs · 1640B · 219a |
| channel-pingpong | 349.8 µs · 60600B · 2081a | 350.2 µs · 60600B · 2081a | 415.3 µs · 60600B · 2081a | 0.842× | — | 176.6 µs · 261B · 3a | — | — | — | — | — | 303.5 µs · 34963B · 3117a |
| checked-sum | 4.005 ms · 0B · 0a | 3.737 ms · 0B · 0a | 255.5 µs · 0B · 0a | 15.7× | — | 70.35 µs · 0B · 0a | 12.63 ms · 4090056B · 499991a | — | 24.98 ms · 4780632B · 597520a | 12.98 ms · 3982827B · 497781a | — | 10.99 ms · 1600925B · 200021a |
| closure-counter | 4.337 µs · 64B · 2a | 4.363 µs · 64B · 2a | 676.5 ns · 64B · 2a | 6.41× | — | 42.93 ns · 0B · 0a | 30.49 µs · 92272B · 261a | 11 µs · 151B · 3a | 14.79 µs · 1264B · 13a | 60 µs · 58312B · 659a | — | 71.21 µs · 35628B · 922a |
| coroutine-gen | 41.26 µs · 240B · 3a | 41.33 µs · 240B · 3a | 6.567 µs · 240B · 3a | 6.28× | — | 42.48 µs · 208B · 7a | — | 236.4 µs · 149936B · 649a | 452.4 µs · 330649B · 6719a | 148.4 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 107 µs · 672B · 6a | 107.6 µs · 688B · 6a | 36.09 µs · 672B · 6a | 2.96× | — | 89.81 µs · 400B · 13a | — | 539.6 µs · 299928B · 1300a | 2.286 ms · 1822978B · 27767a | 901.7 µs · 772900B · 14463a | — | — |
| fannkuch | 538.6 µs · 34608B · 1442a | 496.9 µs · 34608B · 1442a | 127 µs · 34608B · 1442a | 4.24× | — | 26.3 µs · 17280B · 720a | 1.595 ms · 456578B · 25621a | 1.245 ms · 443136B · 1460a | 15.38 ms · 14005360B · 164946a | 2.554 ms · 1367677B · 16944a | — | 3.468 ms · 2501420B · 88439a |
| fnv1a64 | 85.76 µs · 16400B · 2049a | 85.37 µs · 16400B · 2049a | 1.13 µs · 16400B · 2049a | 75.9× | — | 953.7 ns · 0B · 0a | 126.5 µs · 120808B · 3838a | — | 1.134 ms · 608276B · 18475a | 283.2 µs · 162921B · 7429a | — | 105.5 µs · 17282B · 2074a |
| host-call | 61.38 µs · 0B · 0a | 61.6 µs · 0B · 0a | 61.82 µs · 0B · 0a | 0.993× | — | 3.516 µs · 0B · 0a | 132 µs · 139264B · 3073a | 94.22 µs · 22536B · 1079a | 564.6 µs · 158048B · 14585a | 78.13 µs · 14920B · 1799a | — | 425.1 µs · 340636B · 9231a |
| i64-wide-fib | 18.1 ms · 2913456B · 364178a | 13.74 ms · 1942288B · 242785a | 449.3 µs · 16B · 1a | 40.3× | — | 246.8 µs · 0B · 0a | 18.25 µs · 90520B · 52a | — | 117.2 ms · 64193274B · 1942305a | 270.7 ms · 253472720B · 4248839a | — | 93.9 ms · 98686592B · 2138708a |
| indirect-recursive-fib | 732.6 µs · 0B · 0a | 731.7 µs · 0B · 0a | 43.76 µs · 0B · 0a | 16.7× | 80.97 µs · 8B · 1a | 29.09 µs · 0B · 0a | 1.482 ms · 319345B · 28655a | 1.596 ms · 704B · 2a | 1.803 ms · 4680B · 39a | 9.068 ms · 10158187B · 109494a | — | 18.25 ms · 13061281B · 394061a |
| iterative-fib | 711.8 ns · 0B · 0a | 710.7 ns · 0B · 0a | 67.92 ns · 0B · 0a | 10.5× | 76.54 ns · 8B · 1a | 14.15 ns · 0B · 0a | 19.55 µs · 90592B · 61a | 874.2 ns · 159B · 0a | 3.385 µs · 368B · 20a | 4.542 µs · 2448B · 88a | — | 4.326 µs · 944B · 81a |
| mandelbrot | 191.2 µs · 0B · 0a | 157.5 µs · 0B · 0a | 10.51 µs · 0B · 0a | 18.2× | — | 6.342 µs · 0B · 0a | 760.5 µs · 292345B · 25008a | 373.2 µs · 169408B · 661a | 6.339 ms · 5558658B · 104191a | 1.113 ms · 324979B · 23643a | — | 968.2 µs · 365397B · 22513a |
| map-churn | 1.978 ms · 786608B · 49a | 1.993 ms · 786608B · 49a | 586.4 µs · 786608B · 49a | 3.37× | — | 537.2 µs · 19024B · 5a | — | 9.099 ms · 7213820B · 6563a | 11.86 ms · 2369294B · 176707a | — | — | 38.73 ms · 24395114B · 725811a |
| map-items | 1.839 ms · 163232B · 4228a | 1.843 ms · 163232B · 4228a | 588 µs · 169984B · 4580a | 3.13× | — | 281 µs · 57584B · 929a | 5.176 ms · 4080457B · 69972a | — | 76.46 ms · 82246984B · 954372a | 6.255 ms · 3412766B · 134876a | — | 5 ms · 1747156B · 139269a |
| map-iter | 1.367 ms · 58320B · 101a | 1.363 ms · 58320B · 101a | 213.9 µs · 58320B · 101a | 6.39× | — | 394.5 µs · 19024B · 5a | — | 9.341 ms · 6177884B · 26325a | 17.19 ms · 13957149B · 201529a | — | — | 4.434 ms · 972922B · 93724a |
| map-ops | 51.52 µs · 12976B · 4a | 51.41 µs · 12976B · 4a | 10.53 µs · 12976B · 4a | 4.9× | — | 8.727 µs · 4904B · 3a | — | 213.3 µs · 114328B · 198a | 287.8 µs · 66728B · 4078a | — | — | 824.1 µs · 501516B · 15813a |
| map-string | 4.922 ms · 174184B · 9244a | 4.945 ms · 174184B · 9244a | 1.412 ms · 511328B · 11037a | 3.48× | — | 845.7 µs · 52632B · 2112a | 6.287 ms · 1463604B · 126292a | 7.511 ms · 967090B · 9916a | 12.13 ms · 590600B · 59508a | 6.39 ms · 1037342B · 80210a | — | 6.597 ms · 1281189B · 94103a |
| mat-mul | 247 µs · 6216B · 6a | 246.6 µs · 6216B · 6a | 7.398 µs · 6216B · 6a | 33.4× | — | 5.115 µs · 6144B · 3a | 1.06 ms · 431714B · 34871a | 503.1 µs · 143168B · 478a | 912 µs · 61304B · 537a | 1.031 ms · 90712B · 9350a | — | 617.7 µs · 36613B · 6036a |
| n-body | 399.3 µs · 504B · 14a | 332.6 µs · 504B · 14a | 14.08 µs · 504B · 14a | 28.4× | — | 5.805 µs · 0B · 0a | 1.142 ms · 386898B · 35892a | 859 µs · 258913B · 2002a | 2.359 ms · 658437B · 81545a | 1.74 ms · 382714B · 34975a | — | 1.178 ms · 445459B · 20669a |
| n-queens | 226.6 µs · 120B · 6a | 265 µs · 120B · 6a | 22.57 µs · 120B · 6a | 10× | — | 4.312 µs · 0B · 0a | 755.7 µs · 234865B · 17784a | 433.4 µs · 14423B · 63a | 867.2 µs · 7424B · 35a | 1.081 ms · 410346B · 5147a | — | 1.411 ms · 765996B · 33371a |
| naive-checksum | 162.8 µs · 0B · 0a | 95.29 µs · 0B · 0a | 10.12 µs · 0B · 0a | 16.1× | — | 2.577 µs · 0B · 0a | 480.6 µs · 235753B · 18206a | 392.8 µs · 174768B · 682a | 661.9 µs · 155640B · 19402a | 578.9 µs · 163817B · 20409a | — | 229.4 µs · 8977B · 2071a |
| parallel-fanout | 1.994 ms · 30336B · 461a | 2.016 ms · 30280B · 461a | 360.6 µs · 30280B · 461a | 5.53× | — | 268.9 µs · 432B · 10a | 32.47 ms · 10262772B · 1271576a | 25.01 ms · 12562176B · 49071a | 39.44 ms · 10460904B · 1307575a | 34.63 ms · 10461948B · 1307592a | — | 7.223 ms · 1056102B · 262412a |
| permutation-flips | 83.26 µs · 7680B · 128a | 84.13 µs · 7680B · 128a | 13.33 µs · 7680B · 128a | 6.25× | — | 2.061 ns · 0B · 0a | 439 µs · 292857B · 9856a | 180.2 µs · 78808B · 451a | 402 µs · 122504B · 765a | 374.6 µs · 111976B · 2368a | — | 753.6 ns · 528B · 13a |
| recursive-fib-20 | 426.2 µs · 0B · 0a | 439 µs · 0B · 0a | 30.47 µs · 0B · 0a | 14× | 43.15 µs · 8B · 1a | 22.62 µs · 0B · 0a | 1.412 ms · 319346B · 28655a | 1.622 ms · 704B · 2a | 2.036 ms · 4680B · 39a | 8.993 ms · 9807913B · 109494a | — | 8.408 ms · 8302689B · 192848a |
| recursive-fib-35 | 581.1 ms · 0B · 0a | 594.4 ms · 0B · 0a | 42.2 ms · 0B · 0a | 13.8× | 58.67 ms · 8B · 1a | 30.6 ms · 0B · 0a | 1.888 s · 312797200B · 39088167a | 2.298 s · 971008B · 3793a | 2.793 s · 375360B · 46373a | 12.11 s · 13378019056B · 149349961a | — | — |
| sieve | 12.23 µs · 1048B · 2a | 12.27 µs · 1048B · 2a | 733.6 ns · 1048B · 2a | 16.7× | 704 ns · 8B · 1a | 288.5 ns · 0B · 0a | 105.4 µs · 122504B · 1611a | 39.68 µs · 18416B · 44a | 64.68 µs · 1872B · 25a | 56.8 µs · 5704B · 30a | — | 56.2 µs · 4368B · 795a |
| sort-stress | 323.4 µs · 5136B · 512a | 301.2 µs · 5136B · 512a | 9.32 µs · 5136B · 512a | 34.7× | — | 4.262 µs · 1024B · 2a | 1.002 ms · 270945B · 19965a | 660.6 µs · 36567B · 365a | 1.318 ms · 49104B · 3621a | 1.304 ms · 23448B · 2034a | — | 663.2 µs · 17473B · 1708a |
| spectral-norm | 339 µs · 648B · 6a | 287.2 µs · 648B · 6a | 8.672 µs · 648B · 6a | 39.1× | — | 3.949 µs · 576B · 3a | 1.525 ms · 571371B · 54822a | 826.9 µs · 234784B · 925a | 1.86 ms · 275337B · 33729a | 3.532 ms · 2457133B · 52718a | — | 2.932 ms · 2447989B · 74233a |
| string-build | 459 µs · 85408B · 4107a | 456.3 µs · 85408B · 4107a | 291.5 µs · 85408B · 4107a | 1.57× | — | 313.2 µs · 855889B · 5001a | 1.794 ms · 2211274B · 36101a | 1.721 ms · 1078110B · 13859a | 2.41 ms · 1147384B · 26883a | 1.787 ms · 1326244B · 24469a | — | 2.148 ms · 2372768B · 41432a |
| string-compare | 773.1 µs · 21136B · 1284a | 771.1 µs · 21136B · 1284a | 141.9 µs · 21136B · 1284a | 5.45× | — | 53.54 µs · 9632B · 1585a | 1.274 ms · 296281B · 20528a | 853.8 µs · 59712B · 3431a | 1.713 ms · 50744B · 3848a | 1.344 ms · 209521B · 5520a | — | 1.583 ms · 503602B · 31846a |
| struct-tree-walk | 178.4 µs · 768B · 8a | 178 µs · 768B · 8a | 80.84 µs · 768B · 8a | 2.21× | — | 2.09 ns · 0B · 0a | 518.3 µs · 458378B · 5114a | 1.087 ms · 818513B · 11253a | 857.1 µs · 558961B · 6149a | 2.622 ms · 2570664B · 34797a | — | 866.6 ns · 600B · 17a |
| tail-ping-pong | 16.98 µs · 0B · 0a | 17.1 µs · 0B · 0a | 411.1 ns · 0B · 0a | 41.3× | — | 788.6 ns · 0B · 0a | 84.04 µs · 106112B · 2001a | 27.11 µs · 21856B · 85a | 86.55 µs · 13984B · 1726a | 90.35 µs · 14280B · 1731a | — | 387.4 µs · 348830B · 9016a |
| tail-sum | 16.98 µs · 0B · 0a | 16.83 µs · 0B · 0a | 576.5 ns · 0B · 0a | 29.5× | — | 405.8 ns · 0B · 0a | 84.67 µs · 106112B · 2001a | 27.37 µs · 21855B · 85a | 87.51 µs · 13984B · 1726a | 90.33 µs · 14280B · 1731a | — | 58.36 µs · 4608B · 1017a |
| typed-array-sum | 4.528 µs · 0B · 0a | 4.514 µs · 0B · 0a | 234.6 ns · 0B · 0a | 19.3× | 189.4 ns · 8B · 1a | 2.067 ns · 0B · 0a | 33.83 µs · 94208B · 513a | 6.215 µs · 4000B · 15a | 21.02 µs · 2080B · 238a | 13.11 µs · 2496B · 246a | — | — |
| xorshift-i64 | 73.91 µs · 18424B · 2046a | 74.05 µs · 18424B · 2046a | 1.16 µs · 18424B · 2046a | 63.7× | — | 356.3 ns · 0B · 0a | 82.05 µs · 107608B · 2188a | — | 733.6 µs · 447267B · 12736a | 302.9 µs · 199937B · 7772a | — | 67.2 µs · 13545B · 1317a |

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
