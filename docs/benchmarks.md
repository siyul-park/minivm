# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.293 µs · 0B · 0a | 6.294 µs · 0B · 0a | 3.91 µs · 0B · 0a | 1.61× | — | 1.86 µs · 1024B · 128a | 25.34 µs · 96288B · 388a | 13.41 µs · 14376B · 256a | 53.72 µs · 78016B · 770a | 10.57 µs · 5712B · 266a | — | 23.06 µs · 2308B · 276a |
| any-add-fused | 4.644 ms · 0B · 0a | 4.633 ms · 0B · 0a | 117.6 µs · 0B · 0a | 39.5× | — | 31.39 µs · 0B · 0a | — | — | — | — | — | 9.972 ms · 1600918B · 200021a |
| any-add-split | 6.415 ms · 0B · 0a | 4.635 ms · 0B · 0a | 115.7 µs · 0B · 0a | 55.5× | — | 31.39 µs · 0B · 0a | — | — | — | — | — | 9.983 ms · 1600910B · 200021a |
| async-gather | 165.7 µs · 107608B · 1132a | 165.6 µs · 107608B · 1132a | 170.1 µs · 170568B · 1994a | 0.974× | — | 164.5 µs · 3376B · 66a | — | 1.253 ms · 7219453B · 3249a | 1.019 ms · 777240B · 9707a | 326.9 µs · 186105B · 4529a | — | — |
| binary-trees | 1.226 ms · 768B · 8a | 1.22 ms · 768B · 8a | 446.8 µs · 768B · 8a | 2.74× | — | 223.3 µs · 201936B · 8414a | 2.989 ms · 1468184B · 62877a | 8.107 ms · 6995670B · 92703a | 7.014 ms · 5198701B · 69052a | 20.27 ms · 19457580B · 280714a | — | 21.73 ms · 15128163B · 446106a |
| branch-tree | 851.7 ns · 0B · 0a | 14.61 ns · 0B · 0a | 79.01 ns · 0B · 0a | 10.8× | 644.2 ns · 16B · 1a | 109.7 ns · 0B · 0a | 32.06 µs · 95384B · 660a | 11.08 µs · 2463B · 9a | 20.26 µs · 1992B · 196a | 17.29 µs · 2168B · 203a | — | 14.66 µs · 1640B · 219a |
| channel-pingpong | 412.8 µs · 133832B · 5156a | 407.6 µs · 133832B · 5156a | 436.9 µs · 133832B · 5156a | 0.945× | — | 177.7 µs · 263B · 3a | — | — | — | — | — | 302 µs · 34962B · 3117a |
| checked-sum | 4.01 ms · 0B · 0a | 3.728 ms · 0B · 0a | 254.7 µs · 0B · 0a | 15.7× | — | 70.43 µs · 0B · 0a | 12.33 ms · 4090058B · 499991a | — | 22.52 ms · 4780616B · 597520a | 12.89 ms · 3982816B · 497781a | — | 11.03 ms · 1600940B · 200021a |
| closure-counter | 4.344 µs · 64B · 2a | 4.346 µs · 64B · 2a | 789.1 ns · 64B · 2a | 5.51× | — | 53.73 ns · 0B · 0a | 31.7 µs · 92272B · 261a | 11.04 µs · 151B · 3a | 14.77 µs · 1264B · 13a | 58.44 µs · 58312B · 659a | — | 68.94 µs · 35628B · 922a |
| coroutine-gen | 41.16 µs · 240B · 3a | 41.14 µs · 240B · 3a | 6.477 µs · 240B · 3a | 6.35× | — | 43.2 µs · 208B · 7a | — | 240 µs · 149936B · 649a | 439.9 µs · 330649B · 6719a | 143.4 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 105.7 µs · 672B · 6a | 106.6 µs · 688B · 6a | 36.96 µs · 672B · 6a | 2.86× | — | 90.9 µs · 400B · 13a | — | 539.1 µs · 299927B · 1300a | 2.234 ms · 1822979B · 27767a | 855.3 µs · 772900B · 14463a | — | — |
| fannkuch | 533.9 µs · 34608B · 1442a | 499.7 µs · 34608B · 1442a | 125.6 µs · 34608B · 1442a | 4.25× | — | 25.06 µs · 17280B · 720a | 1.556 ms · 456578B · 25621a | 1.189 ms · 443135B · 1460a | 14.56 ms · 14005344B · 164946a | 2.486 ms · 1367678B · 16944a | — | 3.351 ms · 2501428B · 88439a |
| fnv1a64 | 84.84 µs · 16400B · 2049a | 84.91 µs · 16400B · 2049a | 1.129 µs · 16400B · 2049a | 75.1× | — | 953.4 ns · 0B · 0a | 125.2 µs · 120808B · 3838a | — | 1.072 ms · 608278B · 18475a | 271.7 µs · 162921B · 7429a | — | 105.3 µs · 17282B · 2074a |
| host-call | 60.4 µs · 0B · 0a | 60.45 µs · 0B · 0a | 61.22 µs · 0B · 0a | 0.987× | — | 3.516 µs · 0B · 0a | 128.7 µs · 139264B · 3073a | 91.09 µs · 22536B · 1079a | 542.8 µs · 158048B · 14585a | 77.87 µs · 14920B · 1799a | — | 400 µs · 340633B · 9231a |
| i64-wide-fib | 17.85 ms · 2913440B · 364178a | 13.53 ms · 1942304B · 242785a | 463.2 µs · 16B · 1a | 38.5× | — | 250.2 µs · 0B · 0a | 17.37 µs · 90520B · 52a | — | 111.8 ms · 64193301B · 1942305a | 252.8 ms · 253472776B · 4248839a | — | 92.71 ms · 98686568B · 2138708a |
| indirect-recursive-fib | 731.3 µs · 0B · 0a | 734.1 µs · 0B · 0a | 43.67 µs · 0B · 0a | 16.7× | 80.39 µs · 8B · 1a | 29.21 µs · 0B · 0a | 1.472 ms · 319345B · 28655a | 1.594 ms · 704B · 2a | 1.896 ms · 4680B · 39a | 8.465 ms · 10158183B · 109494a | — | 17.39 ms · 13061306B · 394061a |
| iterative-fib | 711 ns · 0B · 0a | 709.4 ns · 0B · 0a | 70.98 ns · 0B · 0a | 10× | 77.44 ns · 8B · 1a | 12.22 ns · 0B · 0a | 17.9 µs · 90592B · 61a | 875.4 ns · 160B · 0a | 3.397 µs · 368B · 20a | 4.464 µs · 2448B · 88a | — | 4.26 µs · 944B · 81a |
| mandelbrot | 192.6 µs · 0B · 0a | 158.7 µs · 0B · 0a | 10.53 µs · 0B · 0a | 18.3× | — | 6.338 µs · 0B · 0a | 733.1 µs · 292345B · 25008a | 364.6 µs · 169408B · 661a | 5.893 ms · 5558659B · 104191a | 1.099 ms · 324978B · 23643a | — | 967.1 µs · 365396B · 22513a |
| map-churn | 1.955 ms · 786608B · 49a | 1.951 ms · 786608B · 49a | 549.3 µs · 786608B · 49a | 3.56× | — | 534.7 µs · 19024B · 5a | — | 9.083 ms · 7213816B · 6563a | 11.65 ms · 2369293B · 176707a | — | — | 38.35 ms · 24395120B · 725811a |
| map-items | 1.824 ms · 163232B · 4228a | 1.821 ms · 163232B · 4228a | 597.8 µs · 169984B · 4580a | 3.05× | — | 276.3 µs · 57584B · 929a | 5.004 ms · 4080456B · 69972a | — | 74.12 ms · 82247009B · 954372a | 6.105 ms · 3412848B · 134876a | — | 4.972 ms · 1747146B · 139269a |
| map-iter | 1.362 ms · 58320B · 101a | 1.36 ms · 58320B · 101a | 212.1 µs · 58320B · 101a | 6.42× | — | 391.7 µs · 19024B · 5a | — | 9.17 ms · 6177872B · 26325a | 15.62 ms · 13957126B · 201529a | — | — | 4.308 ms · 972921B · 93724a |
| map-ops | 51.05 µs · 12976B · 4a | 51.06 µs · 12976B · 4a | 10.42 µs · 12976B · 4a | 4.9× | — | 8.621 µs · 4904B · 3a | — | 206.6 µs · 114328B · 198a | 276.7 µs · 66728B · 4078a | — | — | 797.6 µs · 501519B · 15813a |
| map-string | 4.937 ms · 174184B · 9244a | 4.959 ms · 174184B · 9244a | 1.423 ms · 559088B · 11444a | 3.47× | — | 840.8 µs · 52632B · 2112a | 6.383 ms · 1463605B · 126292a | 7.497 ms · 967097B · 9916a | 12.21 ms · 590600B · 59508a | 6.405 ms · 1037314B · 80209a | — | 6.55 ms · 1281185B · 94103a |
| mat-mul | 247.4 µs · 6216B · 6a | 247 µs · 6216B · 6a | 7.25 µs · 6216B · 6a | 34.1× | — | 4.118 µs · 6144B · 3a | 1.031 ms · 431714B · 34871a | 498.9 µs · 143168B · 478a | 863.5 µs · 61304B · 537a | 1.041 ms · 90712B · 9350a | — | 620.5 µs · 36612B · 6036a |
| n-body | 401 µs · 504B · 14a | 334.7 µs · 504B · 14a | 14.05 µs · 504B · 14a | 28.5× | — | 5.806 µs · 0B · 0a | 1.101 ms · 386898B · 35892a | 846.5 µs · 258913B · 2002a | 2.315 ms · 658436B · 81545a | 1.755 ms · 382714B · 34975a | — | 1.161 ms · 445459B · 20669a |
| n-queens | 238.6 µs · 120B · 6a | 257.1 µs · 120B · 6a | 22.68 µs · 120B · 6a | 10.5× | — | 4.295 µs · 0B · 0a | 743.2 µs · 234865B · 17784a | 433.4 µs · 14423B · 63a | 885.2 µs · 7424B · 35a | 1.065 ms · 410346B · 5147a | — | 1.367 ms · 765998B · 33371a |
| naive-checksum | 165 µs · 0B · 0a | 96.19 µs · 0B · 0a | 10.13 µs · 0B · 0a | 16.3× | — | 2.576 µs · 0B · 0a | 467.7 µs · 235753B · 18206a | 388.7 µs · 174767B · 682a | 647.1 µs · 155640B · 19402a | 572.5 µs · 163817B · 20409a | — | 231.8 µs · 8977B · 2071a |
| parallel-fanout | 2.004 ms · 29608B · 476a | 2.29 ms · 29680B · 478a | 357.3 µs · 29608B · 476a | 5.61× | — | 269.8 µs · 432B · 10a | 31.93 ms · 10262771B · 1271576a | 24.58 ms · 12562176B · 49071a | 39.14 ms · 10460910B · 1307575a | 33.83 ms · 10461943B · 1307592a | — | 6.847 ms · 1062344B · 262414a |
| permutation-flips | 86 µs · 7680B · 128a | 85.41 µs · 7680B · 128a | 13 µs · 7680B · 128a | 6.62× | — | 2.054 ns · 0B · 0a | 418.1 µs · 292857B · 9856a | 175.7 µs · 78808B · 451a | 395.3 µs · 122504B · 765a | 370.3 µs · 111976B · 2368a | — | 742.1 ns · 528B · 13a |
| recursive-fib-20 | 426.4 µs · 0B · 0a | 437.7 µs · 0B · 0a | 32.08 µs · 0B · 0a | 13.3× | 43.15 µs · 8B · 1a | 22.9 µs · 0B · 0a | 1.407 ms · 319346B · 28655a | 1.603 ms · 704B · 2a | 2.043 ms · 4680B · 39a | 8.464 ms · 9807912B · 109494a | — | 7.682 ms · 8302669B · 192847a |
| recursive-fib-35 | 580.8 ms · 0B · 0a | 593.8 ms · 0B · 0a | 49.78 ms · 0B · 0a | 11.7× | 58.81 ms · 8B · 1a | 31.22 ms · 0B · 0a | 1.892 s · 312797184B · 39088167a | 2.19 s · 971008B · 3793a | 2.828 s · 375360B · 46373a | 11.49 s · 13378021536B · 149349971a | — | — |
| sieve | 12.19 µs · 1048B · 2a | 12.17 µs · 1048B · 2a | 706.3 ns · 1048B · 2a | 17.3× | 713.3 ns · 8B · 1a | 295.8 ns · 0B · 0a | 100.8 µs · 122504B · 1611a | 39.08 µs · 18416B · 44a | 64.33 µs · 1872B · 25a | 56.74 µs · 5704B · 30a | — | 57.02 µs · 4368B · 795a |
| sort-stress | 322.4 µs · 5136B · 512a | 303.3 µs · 5136B · 512a | 9.287 µs · 5136B · 512a | 34.7× | — | 4.199 µs · 1024B · 2a | 996.4 µs · 270945B · 19965a | 657.5 µs · 36567B · 365a | 1.31 ms · 49104B · 3621a | 1.308 ms · 23448B · 2034a | — | 672.7 µs · 17474B · 1708a |
| spectral-norm | 338.7 µs · 648B · 6a | 289.1 µs · 648B · 6a | 8.764 µs · 648B · 6a | 38.6× | — | 3.922 µs · 576B · 3a | 1.49 ms · 571372B · 54822a | 827.9 µs · 234784B · 925a | 1.803 ms · 275337B · 33729a | 3.489 ms · 2457139B · 52718a | — | 2.88 ms · 2447991B · 74233a |
| string-build | 460.3 µs · 85408B · 4107a | 456.6 µs · 85408B · 4107a | 348.4 µs · 85408B · 4107a | 1.32× | — | 273.3 µs · 855890B · 5001a | 1.678 ms · 2211271B · 36101a | 1.661 ms · 1078109B · 13859a | 2.323 ms · 1147383B · 26883a | 1.77 ms · 1326242B · 24469a | — | 2.086 ms · 2372758B · 41432a |
| string-compare | 784.5 µs · 21136B · 1284a | 779.8 µs · 21136B · 1284a | 144.3 µs · 21136B · 1284a | 5.44× | — | 53.47 µs · 9632B · 1585a | 1.271 ms · 296281B · 20528a | 866.1 µs · 59712B · 3431a | 1.709 ms · 50744B · 3848a | 1.345 ms · 209521B · 5520a | — | 1.587 ms · 503603B · 31846a |
| struct-tree-walk | 177.8 µs · 768B · 8a | 177.6 µs · 768B · 8a | 80.69 µs · 768B · 8a | 2.2× | — | 2.048 ns · 0B · 0a | 517.6 µs · 458379B · 5114a | 1.07 ms · 818512B · 11253a | 844.8 µs · 558961B · 6149a | 2.521 ms · 2570663B · 34797a | — | 837.2 ns · 600B · 17a |
| tail-ping-pong | 17.03 µs · 0B · 0a | 16.91 µs · 0B · 0a | 412.5 ns · 0B · 0a | 41.3× | — | 788.1 ns · 0B · 0a | 80.27 µs · 106112B · 2001a | 26.34 µs · 21856B · 85a | 85.62 µs · 13984B · 1726a | 90.88 µs · 14280B · 1731a | — | 382.2 µs · 348830B · 9016a |
| tail-sum | 16.86 µs · 0B · 0a | 16.91 µs · 0B · 0a | 574.9 ns · 0B · 0a | 29.3× | — | 323.8 ns · 0B · 0a | 80.42 µs · 106112B · 2001a | 26.36 µs · 21856B · 85a | 86.2 µs · 13984B · 1726a | 91 µs · 14280B · 1731a | — | 59.16 µs · 4608B · 1017a |
| typed-array-sum | 4.681 µs · 0B · 0a | 4.509 µs · 0B · 0a | 237.1 ns · 0B · 0a | 19.7× | 188.1 ns · 8B · 1a | 2.053 ns · 0B · 0a | 32.42 µs · 94208B · 513a | 6.071 µs · 4000B · 15a | 20.6 µs · 2080B · 238a | 13.16 µs · 2496B · 246a | — | — |
| xorshift-i64 | 74.26 µs · 18424B · 2046a | 74.06 µs · 18424B · 2046a | 1.149 µs · 18424B · 2046a | 64.6× | — | 357.1 ns · 0B · 0a | 77.36 µs · 107608B · 2188a | — | 694.9 µs · 447268B · 12736a | 291.6 µs · 199938B · 7772a | — | 67.53 µs · 13545B · 1317a |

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
