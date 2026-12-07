# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.839 µs · 0B · 0a | 8.726 µs · 0B · 0a | 5.282 µs · 0B · 0a | 1.67× | — | 2.129 µs · 1024B · 128a | 40.86 µs · 96288B · 388a | 17.84 µs · 14376B · 256a | 76.71 µs · 78016B · 770a | 13.46 µs · 5712B · 266a | — | 31.48 µs · 2308B · 276a |
| any-add-fused | 5.899 ms · 0B · 0a | 5.884 ms · 0B · 0a | 145.4 µs · 0B · 0a | 40.6× | — | 42.93 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600943B · 200021a |
| any-add-split | 8.451 ms · 0B · 0a | 5.897 ms · 0B · 0a | 146.2 µs · 0B · 0a | 57.8× | — | 42.89 µs · 0B · 0a | — | — | — | — | — | 14.69 ms · 1600952B · 200021a |
| binary-trees | 1.805 ms · 768B · 8a | 1.775 ms · 768B · 8a | 613.6 µs · 768B · 8a | 2.94× | — | 288.5 µs · 201936B · 8414a | 4.292 ms · 1468191B · 62877a | 11.75 ms · 6995747B · 92703a | 8.902 ms · 5198708B · 69052a | 27.57 ms · 19457608B · 280714a | — | 28.4 ms · 15128164B · 446106a |
| branch-tree | 972.3 ns · 0B · 0a | 18.12 ns · 0B · 0a | 100.5 ns · 0B · 0a | 9.67× | 629.7 ns · 16B · 1a | 160.8 ns · 0B · 0a | 48.39 µs · 95384B · 660a | 15.6 µs · 2464B · 9a | 26.99 µs · 1992B · 196a | 24.43 µs · 2168B · 203a | — | 20.72 µs · 1640B · 219a |
| checked-sum | 5.389 ms · 0B · 0a | 5.02 ms · 0B · 0a | 239.3 µs · 0B · 0a | 22.5× | — | 88.12 µs · 0B · 0a | 14.98 ms · 4090048B · 499991a | — | 31.12 ms · 4780627B · 597520a | 17.26 ms · 3982812B · 497781a | — | 16.14 ms · 1600958B · 200022a |
| closure-counter | 5.332 µs · 64B · 2a | 5.337 µs · 64B · 2a | 938.2 ns · 64B · 2a | 5.68× | — | 40.55 ns · 0B · 0a | 43.7 µs · 92272B · 261a | 12.98 µs · 151B · 3a | 19.22 µs · 1264B · 13a | 80.13 µs · 58312B · 659a | — | 89.49 µs · 35629B · 922a |
| coroutine-gen | 55.54 µs · 240B · 3a | 55.68 µs · 240B · 3a | 9.69 µs · 240B · 3a | 5.73× | — | 42.27 µs · 208B · 7a | — | 342.8 µs · 149936B · 649a | 593.6 µs · 330649B · 6719a | 196.4 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150.4 µs · 672B · 6a | 153 µs · 688B · 6a | 52.56 µs · 672B · 6a | 2.86× | — | 87.64 µs · 400B · 13a | — | 783 µs · 299929B · 1300a | 2.956 ms · 1822979B · 27767a | 1.163 ms · 772901B · 14463a | — | — |
| fannkuch | 686 µs · 34608B · 1442a | 642 µs · 34608B · 1442a | 186.5 µs · 34608B · 1442a | 3.68× | — | 36.09 µs · 17280B · 720a | 1.962 ms · 456578B · 25621a | 1.601 ms · 443136B · 1460a | 19.84 ms · 14005371B · 164946a | 3.313 ms · 1367680B · 16944a | — | 4.89 ms · 2501433B · 88439a |
| fnv1a64 | 116.6 µs · 16400B · 2049a | 116.4 µs · 16400B · 2049a | 1.137 µs · 16400B · 2049a | 103× | — | 903.7 ns · 0B · 0a | 165 µs · 120808B · 3838a | — | 1.407 ms · 608268B · 18475a | 371.2 µs · 162921B · 7429a | — | 155.6 µs · 17282B · 2074a |
| host-call | 80.19 µs · 0B · 0a | 79.8 µs · 0B · 0a | 80.17 µs · 0B · 0a | 1× | — | 3.317 µs · 0B · 0a | 190.5 µs · 139264B · 3073a | 129.9 µs · 22536B · 1079a | 785.4 µs · 158048B · 14585a | 105.3 µs · 14920B · 1799a | — | 556.2 µs · 340635B · 9231a |
| i64-wide-fib | 27.25 ms · 2913456B · 364178a | 20.34 ms · 1942304B · 242785a | 681.7 µs · 16B · 1a | 40× | — | 239.9 µs · 0B · 0a | 26.23 µs · 90520B · 52a | — | 149.2 ms · 64193248B · 1942305a | 356.5 ms · 253472800B · 4248840a | — | 123.1 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 1.013 ms · 0B · 0a | 1.011 ms · 0B · 0a | 60.58 µs · 0B · 0a | 16.7× | 99.4 µs · 8B · 1a | 34.95 µs · 0B · 0a | 2.085 ms · 319346B · 28655a | 1.958 ms · 703B · 2a | 2.554 ms · 4680B · 39a | 11.97 ms · 10158183B · 109494a | — | 24.25 ms · 13061330B · 394061a |
| iterative-fib | 939.8 ns · 0B · 0a | 930 ns · 0B · 0a | 87.59 ns · 0B · 0a | 10.7× | 85.97 ns · 8B · 1a | 12.44 ns · 0B · 0a | 26.53 µs · 90592B · 61a | 1.174 µs · 160B · 0a | 4.274 µs · 368B · 20a | 5.965 µs · 2448B · 88a | — | 6.206 µs · 944B · 81a |
| mandelbrot | 236.6 µs · 0B · 0a | 198 µs · 0B · 0a | 11.26 µs · 0B · 0a | 21× | — | 6.327 µs · 0B · 0a | 912.9 µs · 292345B · 25008a | 495.3 µs · 169415B · 661a | 8.144 ms · 5558650B · 104191a | 1.465 ms · 324978B · 23643a | — | 1.531 ms · 365399B · 22513a |
| map-churn | 2.57 ms · 786608B · 49a | 2.567 ms · 786608B · 49a | 674.9 µs · 786608B · 49a | 3.81× | — | 687.7 µs · 19024B · 5a | — | 12.32 ms · 7213795B · 6563a | 15.52 ms · 2369293B · 176707a | — | — | 51.11 ms · 24395138B · 725811a |
| map-items | 2.516 ms · 163232B · 4228a | 2.518 ms · 163232B · 4228a | 837.2 µs · 169984B · 4580a | 3.01× | — | 351.9 µs · 57584B · 929a | 6.726 ms · 4080462B · 69972a | — | 104.7 ms · 82247218B · 954374a | 7.271 ms · 3412839B · 134876a | — | 7.35 ms · 1747197B · 139270a |
| map-iter | 1.895 ms · 58320B · 101a | 1.882 ms · 58320B · 101a | 280.2 µs · 58320B · 101a | 6.76× | — | 537.6 µs · 19024B · 5a | — | 12.6 ms · 6177857B · 26325a | 22.83 ms · 13957114B · 201529a | — | — | 6.109 ms · 972948B · 93724a |
| map-ops | 64.21 µs · 12976B · 4a | 64.33 µs · 12976B · 4a | 11.98 µs · 12976B · 4a | 5.36× | — | 11.11 µs · 4904B · 3a | — | 286.6 µs · 114328B · 198a | 386 µs · 66728B · 4078a | — | — | 1.111 ms · 501525B · 15813a |
| map-string | 6.723 ms · 174184B · 9244a | 6.747 ms · 174184B · 9244a | 2.051 ms · 778880B · 13319a | 3.28× | — | 1.123 ms · 52632B · 2112a | 8.202 ms · 1463603B · 126292a | 9.526 ms · 967152B · 9917a | 16.19 ms · 590604B · 59508a | 8.806 ms · 1037339B · 80210a | — | 9.409 ms · 1281233B · 94104a |
| mat-mul | 334 µs · 6216B · 6a | 332.8 µs · 6216B · 6a | 8.98 µs · 6216B · 6a | 37.2× | — | 5.833 µs · 6144B · 3a | 1.324 ms · 431714B · 34871a | 682.8 µs · 143168B · 478a | 1.229 ms · 61304B · 537a | 1.453 ms · 90712B · 9350a | — | 929.9 µs · 36613B · 6036a |
| n-body | 516.5 µs · 504B · 14a | 430 µs · 504B · 14a | 18.82 µs · 504B · 14a | 27.4× | — | 7.37 µs · 0B · 0a | 1.447 ms · 386897B · 35892a | 1.223 ms · 258913B · 2002a | 3.245 ms · 658436B · 81545a | 2.408 ms · 382714B · 34975a | — | 1.758 ms · 445463B · 20669a |
| n-queens | 289 µs · 120B · 6a | 333 µs · 120B · 6a | 31.43 µs · 120B · 6a | 9.19× | — | 6.027 µs · 0B · 0a | 934.5 µs · 234865B · 17784a | 576.5 µs · 14423B · 63a | 1.104 ms · 7424B · 35a | 1.416 ms · 410346B · 5147a | — | 2.032 ms · 766002B · 33371a |
| naive-checksum | 195.1 µs · 0B · 0a | 111.3 µs · 0B · 0a | 8.765 µs · 0B · 0a | 22.3× | — | 2.763 µs · 0B · 0a | 582.5 µs · 235753B · 18206a | 484.1 µs · 174768B · 682a | 860 µs · 155640B · 19402a | 768.1 µs · 163816B · 20409a | — | 313.4 µs · 8977B · 2071a |
| permutation-flips | 107.1 µs · 7680B · 128a | 106.6 µs · 7680B · 128a | 15.12 µs · 7680B · 128a | 7.08× | — | 1.879 ns · 0B · 0a | 562.3 µs · 292857B · 9856a | 235.1 µs · 78808B · 451a | 531.4 µs · 122504B · 765a | 486.6 µs · 111976B · 2368a | — | 980.1 ns · 528B · 13a |
| recursive-fib-20 | 621.5 µs · 0B · 0a | 623.9 µs · 0B · 0a | 47.2 µs · 0B · 0a | 13.2× | 43.03 µs · 8B · 1a | 21.56 µs · 0B · 0a | 1.91 ms · 319345B · 28655a | 2.212 ms · 704B · 2a | 3.015 ms · 4680B · 39a | 11.79 ms · 9807916B · 109494a | — | 10.66 ms · 8302689B · 192848a |
| recursive-fib-35 | 835.6 ms · 0B · 0a | 839.1 ms · 0B · 0a | 63.99 ms · 0B · 0a | 13.1× | 58.29 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.557 s · 312797120B · 39088167a | 2.968 s · 971008B · 3793a | 4.052 s · 375360B · 46373a | 16.04 s · 13378020640B · 149349981a | — | — |
| sieve | 15.7 µs · 1048B · 2a | 15.77 µs · 1048B · 2a | 986.5 ns · 1048B · 2a | 15.9× | 1.026 µs · 8B · 1a | 372.4 ns · 0B · 0a | 143.5 µs · 122504B · 1611a | 52.34 µs · 18416B · 44a | 85.02 µs · 1872B · 25a | 77.86 µs · 5704B · 30a | — | 81.68 µs · 4368B · 795a |
| sort-stress | 401 µs · 5136B · 512a | 381.4 µs · 5136B · 512a | 12.76 µs · 5136B · 512a | 31.4× | — | 5.399 µs · 1024B · 2a | 1.247 ms · 270945B · 19965a | 865.8 µs · 36567B · 365a | 1.805 ms · 49104B · 3621a | 1.793 ms · 23448B · 2034a | — | 927.8 µs · 17475B · 1708a |
| spectral-norm | 448.9 µs · 648B · 6a | 364.2 µs · 648B · 6a | 8.493 µs · 648B · 6a | 52.9× | — | 7.103 µs · 576B · 3a | 1.986 ms · 571371B · 54822a | 1.108 ms · 234784B · 925a | 2.453 ms · 275337B · 33729a | 4.583 ms · 2457135B · 52718a | — | 4.122 ms · 2448011B · 74233a |
| string-build | 618.1 µs · 85408B · 4107a | 606.1 µs · 85408B · 4107a | 408.6 µs · 85408B · 4107a | 1.51× | — | 405.7 µs · 855888B · 5001a | 2.549 ms · 2211273B · 36101a | 2.381 ms · 1078109B · 13859a | 3.173 ms · 1147384B · 26883a | 2.537 ms · 1326245B · 24469a | — | 3.14 ms · 2372782B · 41432a |
| string-compare | 1.033 ms · 21136B · 1284a | 1.033 ms · 21136B · 1284a | 203.5 µs · 21136B · 1284a | 5.08× | — | 62.95 µs · 9632B · 1585a | 1.66 ms · 296282B · 20528a | 1.157 ms · 59712B · 3431a | 2.334 ms · 50744B · 3848a | 1.808 ms · 209521B · 5520a | — | 2.401 ms · 503615B · 31846a |
| struct-tree-walk | 265.2 µs · 768B · 8a | 265 µs · 768B · 8a | 111.6 µs · 768B · 8a | 2.38× | — | 1.891 ns · 0B · 0a | 674.9 µs · 458378B · 5114a | 1.339 ms · 818513B · 11253a | 1.092 ms · 558961B · 6149a | 3.421 ms · 2570666B · 34797a | — | 1.185 µs · 600B · 17a |
| tail-ping-pong | 22.23 µs · 0B · 0a | 22.19 µs · 0B · 0a | 476.2 ns · 0B · 0a | 46.7× | — | 892.5 ns · 0B · 0a | 110.4 µs · 106112B · 2001a | 36.65 µs · 21856B · 85a | 112 µs · 13984B · 1726a | 118.3 µs · 14280B · 1731a | — | 541.8 µs · 348834B · 9016a |
| tail-sum | 22.33 µs · 0B · 0a | 22.16 µs · 0B · 0a | 678.5 ns · 0B · 0a | 32.9× | — | 303 ns · 0B · 0a | 110.3 µs · 106112B · 2001a | 36.49 µs · 21856B · 85a | 111.7 µs · 13984B · 1726a | 117.4 µs · 14280B · 1731a | — | 84.34 µs · 4608B · 1017a |
| typed-array-sum | 5.978 µs · 0B · 0a | 5.938 µs · 0B · 0a | 270.3 ns · 0B · 0a | 22.1× | 265.8 ns · 8B · 1a | 1.901 ns · 0B · 0a | 47.52 µs · 94208B · 513a | 8.551 µs · 4000B · 15a | 27.1 µs · 2080B · 238a | 17.28 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104 µs · 18424B · 2046a | 104.2 µs · 18424B · 2046a | 1.412 µs · 18424B · 2046a | 73.7× | — | 357.3 ns · 0B · 0a | 106.5 µs · 107608B · 2188a | — | 930 µs · 447263B · 12736a | 414.3 µs · 199938B · 7772a | — | 103.6 µs · 13545B · 1317a |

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
