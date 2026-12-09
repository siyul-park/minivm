# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.591 µs · 0B · 0a | 8.546 µs · 0B · 0a | 5.261 µs · 0B · 0a | 1.63× | — | 2.156 µs · 1024B · 128a | 37.38 µs · 96288B · 388a | 18.86 µs · 14376B · 256a | 81.41 µs · 78017B · 770a | 15.5 µs · 5712B · 266a | — | 31.03 µs · 2308B · 276a |
| any-add-fused | 5.932 ms · 0B · 0a | 5.906 ms · 0B · 0a | 145.5 µs · 0B · 0a | 40.8× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.72 ms · 1600922B · 200021a |
| any-add-split | 8.319 ms · 0B · 0a | 5.915 ms · 0B · 0a | 145.4 µs · 0B · 0a | 57.2× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.76 ms · 1600991B · 200021a |
| async-gather | 221.1 µs · 107608B · 1132a | 220.8 µs · 107608B · 1132a | 222.6 µs · 137960B · 1514a | 0.993× | — | 191.4 µs · 3389B · 66a | — | 1.811 ms · 7219451B · 3249a | 1.366 ms · 777238B · 9707a | 430 µs · 186106B · 4529a | — | 378.4 µs · 60319B · 2660a |
| binary-trees | 1.757 ms · 768B · 8a | 1.756 ms · 768B · 8a | 610 µs · 768B · 8a | 2.88× | — | 295.9 µs · 201936B · 8414a | 3.866 ms · 1468187B · 62877a | 10.32 ms · 6995674B · 92703a | 9.178 ms · 5198702B · 69052a | 26.89 ms · 19457602B · 280714a | — | 27.8 ms · 15128165B · 446106a |
| branch-tree | 1.068 µs · 0B · 0a | 22.35 ns · 0B · 0a | 110.9 ns · 0B · 0a | 9.63× | 625.9 ns · 16B · 1a | 160.4 ns · 0B · 0a | 45.25 µs · 95384B · 660a | 15.22 µs · 2463B · 9a | 26.41 µs · 1992B · 196a | 24.18 µs · 2168B · 203a | — | 20.63 µs · 1640B · 219a |
| channel-pingpong | 538 µs · 133832B · 5156a | 540.1 µs · 133832B · 5156a | 568.2 µs · 133832B · 5156a | 0.947× | — | 186.6 µs · 263B · 3a | — | — | — | — | — | 399 µs · 34960B · 3117a |
| checked-sum | 5.353 ms · 0B · 0a | 4.935 ms · 0B · 0a | 238.8 µs · 0B · 0a | 22.4× | — | 87.99 µs · 0B · 0a | 15.9 ms · 4090054B · 499991a | — | 31.48 ms · 4780619B · 597520a | 17.48 ms · 3982821B · 497781a | — | 16.22 ms · 1600988B · 200022a |
| closure-counter | 5.229 µs · 64B · 2a | 5.218 µs · 64B · 2a | 938.8 ns · 64B · 2a | 5.57× | — | 40.13 ns · 0B · 0a | 39.55 µs · 92272B · 261a | 13.02 µs · 151B · 3a | 19.23 µs · 1264B · 13a | 80.96 µs · 58312B · 659a | — | 87.83 µs · 35628B · 922a |
| coroutine-gen | 56.22 µs · 240B · 3a | 56.12 µs · 240B · 3a | 9.693 µs · 240B · 3a | 5.8× | — | 42.92 µs · 208B · 7a | — | 327.4 µs · 149936B · 649a | 608.1 µs · 330649B · 6719a | 202.6 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.8 µs · 672B · 6a | 152.4 µs · 688B · 6a | 48.27 µs · 672B · 6a | 3.1× | — | 89.24 µs · 400B · 13a | — | 742.3 µs · 299928B · 1300a | 3.055 ms · 1822978B · 27767a | 1.202 ms · 772901B · 14463a | — | — |
| fannkuch | 675.8 µs · 34608B · 1442a | 653.4 µs · 34608B · 1442a | 182.3 µs · 34608B · 1442a | 3.71× | — | 36.01 µs · 17280B · 720a | 2.047 ms · 456578B · 25621a | 1.544 ms · 443136B · 1460a | 19.66 ms · 14005342B · 164946a | 3.412 ms · 1367678B · 16944a | — | 4.732 ms · 2501432B · 88439a |
| fnv1a64 | 114.2 µs · 16400B · 2049a | 114.4 µs · 16400B · 2049a | 1.137 µs · 16400B · 2049a | 100× | — | 902.4 ns · 0B · 0a | 163.2 µs · 120808B · 3838a | — | 1.501 ms · 608281B · 18475a | 397.4 µs · 162921B · 7429a | — | 157.4 µs · 17282B · 2074a |
| host-call | 77.93 µs · 0B · 0a | 78.28 µs · 0B · 0a | 78.01 µs · 0B · 0a | 0.999× | — | 3.312 µs · 0B · 0a | 184.7 µs · 139264B · 3073a | 129.7 µs · 22536B · 1079a | 790.3 µs · 158048B · 14585a | 106.6 µs · 14920B · 1799a | — | 550.5 µs · 340634B · 9231a |
| i64-wide-fib | 26.77 ms · 2913456B · 364178a | 20.04 ms · 1942304B · 242785a | 682.6 µs · 16B · 1a | 39.2× | — | 239.4 µs · 0B · 0a | 21.94 µs · 90520B · 52a | — | 163.4 ms · 64193328B · 1942305a | 352.9 ms · 253472832B · 4248840a | — | 123 ms · 98686640B · 2138708a |
| indirect-recursive-fib | 1.01 ms · 0B · 0a | 1.013 ms · 0B · 0a | 60.51 µs · 0B · 0a | 16.7× | 100.1 µs · 8B · 1a | 35.22 µs · 0B · 0a | 2.061 ms · 319345B · 28655a | 1.947 ms · 704B · 2a | 2.541 ms · 4680B · 39a | 11.99 ms · 10158196B · 109494a | — | 24.41 ms · 13061297B · 394061a |
| iterative-fib | 940.6 ns · 0B · 0a | 921.9 ns · 0B · 0a | 99.83 ns · 0B · 0a | 9.42× | 85.26 ns · 8B · 1a | 11.9 ns · 0B · 0a | 23.41 µs · 90592B · 61a | 1.162 µs · 160B · 0a | 4.242 µs · 368B · 20a | 6.173 µs · 2448B · 88a | — | 6.194 µs · 944B · 81a |
| mandelbrot | 236.6 µs · 0B · 0a | 196.5 µs · 0B · 0a | 11.31 µs · 0B · 0a | 20.9× | — | 6.327 µs · 0B · 0a | 945.1 µs · 292345B · 25008a | 513.9 µs · 169408B · 661a | 8.428 ms · 5558652B · 104191a | 1.5 ms · 324979B · 23643a | — | 1.526 ms · 365397B · 22513a |
| map-churn | 2.558 ms · 786608B · 49a | 2.58 ms · 786608B · 49a | 701.9 µs · 786608B · 49a | 3.64× | — | 692.3 µs · 19024B · 5a | — | 11.61 ms · 7213799B · 6563a | 15.73 ms · 2369297B · 176707a | — | — | 51.22 ms · 24395133B · 725811a |
| map-items | 2.48 ms · 163232B · 4228a | 2.479 ms · 163232B · 4228a | 843.8 µs · 169984B · 4580a | 2.94× | — | 354.8 µs · 57584B · 929a | 6.522 ms · 4080460B · 69972a | — | 101.1 ms · 82247069B · 954373a | 7.525 ms · 3412809B · 134876a | — | 7.291 ms · 1747160B · 139270a |
| map-iter | 1.825 ms · 58320B · 101a | 1.827 ms · 58320B · 101a | 281.9 µs · 58320B · 101a | 6.48× | — | 538.9 µs · 19024B · 5a | — | 12.54 ms · 6177864B · 26325a | 22.78 ms · 13957125B · 201529a | — | — | 5.933 ms · 972940B · 93724a |
| map-ops | 65.26 µs · 12976B · 4a | 65.17 µs · 12976B · 4a | 12.3 µs · 12976B · 4a | 5.3× | — | 11.35 µs · 4904B · 3a | — | 281.1 µs · 114328B · 198a | 383.3 µs · 66728B · 4078a | — | — | 1.103 ms · 501521B · 15813a |
| map-string | 6.69 ms · 174184B · 9244a | 6.656 ms · 174184B · 9244a | 1.987 ms · 554568B · 11614a | 3.37× | — | 1.121 ms · 52632B · 2112a | 8.251 ms · 1463609B · 126292a | 9.534 ms · 967128B · 9917a | 16.26 ms · 590605B · 59508a | 8.822 ms · 1037326B · 80210a | — | 9.336 ms · 1281212B · 94103a |
| mat-mul | 325.5 µs · 6216B · 6a | 326.8 µs · 6216B · 6a | 8.768 µs · 6216B · 6a | 37.1× | — | 5.808 µs · 6144B · 3a | 1.379 ms · 431714B · 34871a | 689.6 µs · 143168B · 478a | 1.221 ms · 61304B · 537a | 1.461 ms · 90712B · 9350a | — | 925 µs · 36613B · 6036a |
| n-body | 514.5 µs · 504B · 14a | 429.3 µs · 504B · 14a | 18.58 µs · 504B · 14a | 27.7× | — | 7.362 µs · 0B · 0a | 1.521 ms · 386898B · 35892a | 1.237 ms · 258913B · 2002a | 3.321 ms · 658435B · 81545a | 2.437 ms · 382715B · 34975a | — | 1.744 ms · 445462B · 20669a |
| n-queens | 287.1 µs · 120B · 6a | 332.6 µs · 120B · 6a | 31.24 µs · 120B · 6a | 9.19× | — | 6.008 µs · 0B · 0a | 970.6 µs · 234865B · 17784a | 576.5 µs · 14423B · 63a | 1.094 ms · 7424B · 35a | 1.462 ms · 410345B · 5147a | — | 2.004 ms · 765996B · 33371a |
| naive-checksum | 194.9 µs · 0B · 0a | 111.7 µs · 0B · 0a | 8.71 µs · 0B · 0a | 22.4× | — | 2.758 µs · 0B · 0a | 628.2 µs · 235753B · 18206a | 482.5 µs · 174768B · 682a | 870.9 µs · 155640B · 19402a | 790 µs · 163817B · 20409a | — | 313.4 µs · 8977B · 2071a |
| parallel-fanout | 2.432 ms · 29624B · 476a | 2.414 ms · 29608B · 476a | 362.6 µs · 29568B · 474a | 6.71× | — | 259.7 µs · 432B · 10a | 40.68 ms · 10262776B · 1271576a | 30.34 ms · 12562176B · 49071a | 53.81 ms · 10460914B · 1307575a | 47.42 ms · 10461942B · 1307592a | — | 9.894 ms · 1056081B · 262412a |
| permutation-flips | 107.1 µs · 7680B · 128a | 107.4 µs · 7680B · 128a | 15.81 µs · 7680B · 128a | 6.77× | — | 1.877 ns · 0B · 0a | 573.2 µs · 292857B · 9856a | 238.1 µs · 78808B · 451a | 534.5 µs · 122504B · 765a | 497.1 µs · 111976B · 2368a | — | 982.8 ns · 528B · 13a |
| recursive-fib-20 | 617 µs · 0B · 0a | 620 µs · 0B · 0a | 47.16 µs · 0B · 0a | 13.1× | 42.73 µs · 8B · 1a | 21.49 µs · 0B · 0a | 1.938 ms · 319345B · 28655a | 2.209 ms · 704B · 2a | 2.968 ms · 4680B · 39a | 11.74 ms · 9807908B · 109494a | — | 10.64 ms · 8302697B · 192848a |
| recursive-fib-35 | 834.6 ms · 0B · 0a | 845 ms · 0B · 0a | 63.9 ms · 0B · 0a | 13.1× | 58.21 ms · 8B · 1a | 29.06 ms · 0B · 0a | 2.594 s · 312797392B · 39088167a | 2.964 s · 971008B · 3793a | 4.039 s · 375360B · 46373a | 15.99 s · 13378013696B · 149349934a | — | — |
| sieve | 15.71 µs · 1048B · 2a | 15.65 µs · 1048B · 2a | 969.5 ns · 1048B · 2a | 16.2× | 1.024 µs · 8B · 1a | 351.2 ns · 0B · 0a | 145.7 µs · 122504B · 1611a | 51.75 µs · 18415B · 44a | 84.34 µs · 1872B · 25a | 77.84 µs · 5704B · 30a | — | 82.05 µs · 4368B · 795a |
| sort-stress | 397.9 µs · 5136B · 512a | 381.3 µs · 5136B · 512a | 12.84 µs · 5136B · 512a | 31× | — | 5.95 µs · 1024B · 2a | 1.277 ms · 270945B · 19965a | 860 µs · 36568B · 365a | 1.829 ms · 49104B · 3621a | 1.785 ms · 23448B · 2034a | — | 928.7 µs · 17474B · 1708a |
| spectral-norm | 431 µs · 648B · 6a | 356.9 µs · 648B · 6a | 8.341 µs · 648B · 6a | 51.7× | — | 7.129 µs · 576B · 3a | 2.03 ms · 571371B · 54822a | 1.098 ms · 234784B · 925a | 2.458 ms · 275337B · 33729a | 4.733 ms · 2457134B · 52718a | — | 4.1 ms · 2447994B · 74233a |
| string-build | 621 µs · 85408B · 4107a | 611 µs · 85408B · 4107a | 522.9 µs · 85408B · 4107a | 1.19× | — | 480.6 µs · 855889B · 5001a | 2.545 ms · 2211271B · 36101a | 2.326 ms · 1078111B · 13859a | 3.23 ms · 1147384B · 26883a | 2.566 ms · 1326242B · 24469a | — | 3.165 ms · 2372800B · 41432a |
| string-compare | 1.028 ms · 21136B · 1284a | 1.028 ms · 21136B · 1284a | 207.2 µs · 21136B · 1284a | 4.96× | — | 65.06 µs · 9632B · 1585a | 1.668 ms · 296281B · 20528a | 1.138 ms · 59712B · 3431a | 2.328 ms · 50744B · 3848a | 1.81 ms · 209521B · 5520a | — | 2.379 ms · 503613B · 31846a |
| struct-tree-walk | 263.9 µs · 768B · 8a | 265.3 µs · 768B · 8a | 111.6 µs · 768B · 8a | 2.36× | — | 1.876 ns · 0B · 0a | 664.9 µs · 458378B · 5114a | 1.371 ms · 818513B · 11253a | 1.083 ms · 558961B · 6149a | 3.47 ms · 2570662B · 34797a | — | 1.178 µs · 600B · 17a |
| tail-ping-pong | 22.21 µs · 0B · 0a | 22.22 µs · 0B · 0a | 468.1 ns · 0B · 0a | 47.5× | — | 891.2 ns · 0B · 0a | 111.6 µs · 106112B · 2001a | 36.9 µs · 21855B · 85a | 109.7 µs · 13984B · 1726a | 120.2 µs · 14280B · 1731a | — | 540.7 µs · 348832B · 9016a |
| tail-sum | 22.26 µs · 0B · 0a | 22.22 µs · 0B · 0a | 666.9 ns · 0B · 0a | 33.4× | — | 300.9 ns · 0B · 0a | 111.8 µs · 106112B · 2001a | 36.72 µs · 21856B · 85a | 109.6 µs · 13984B · 1726a | 119.8 µs · 14280B · 1731a | — | 84.91 µs · 4608B · 1017a |
| typed-array-sum | 5.965 µs · 0B · 0a | 5.889 µs · 0B · 0a | 282.2 ns · 0B · 0a | 21.1× | 261.7 ns · 8B · 1a | 1.9 ns · 0B · 0a | 46.58 µs · 94208B · 513a | 8.608 µs · 4000B · 15a | 27.31 µs · 2080B · 238a | 17.37 µs · 2496B · 246a | — | — |
| xorshift-i64 | 105.6 µs · 18424B · 2046a | 105.5 µs · 18424B · 2046a | 1.369 µs · 18424B · 2046a | 77.1× | — | 360.4 ns · 0B · 0a | 105 µs · 107608B · 2188a | — | 1.004 ms · 447265B · 12736a | 436.2 µs · 199938B · 7772a | — | 102.6 µs · 13545B · 1317a |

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
