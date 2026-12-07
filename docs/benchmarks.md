# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.71 µs · 0B · 0a | 8.616 µs · 0B · 0a | 5.31 µs · 0B · 0a | 1.64× | — | 2.137 µs · 1024B · 128a | 37.89 µs · 96288B · 388a | 17.58 µs · 14376B · 256a | 74.23 µs · 78016B · 770a | 14.15 µs · 5712B · 266a | — | 30.91 µs · 2308B · 276a |
| any-add-fused | 5.975 ms · 0B · 0a | 5.928 ms · 0B · 0a | 145.2 µs · 0B · 0a | 41.1× | — | 42.88 µs · 0B · 0a | — | — | — | — | — | 14.57 ms · 1601016B · 200021a |
| any-add-split | 8.417 ms · 0B · 0a | 5.944 ms · 0B · 0a | 146 µs · 0B · 0a | 57.6× | — | 42.9 µs · 0B · 0a | — | — | — | — | — | 14.61 ms · 1600963B · 200021a |
| binary-trees | 1.776 ms · 768B · 8a | 1.777 ms · 768B · 8a | 612.9 µs · 768B · 8a | 2.9× | — | 291 µs · 201936B · 8414a | 3.721 ms · 1468183B · 62877a | 10.75 ms · 6995675B · 92703a | 8.95 ms · 5198698B · 69052a | 28.36 ms · 19457617B · 280714a | — | 28.68 ms · 15128174B · 446106a |
| branch-tree | 1.007 µs · 0B · 0a | 18.78 ns · 0B · 0a | 99.22 ns · 0B · 0a | 10.1× | 628 ns · 16B · 1a | 160.8 ns · 0B · 0a | 49.54 µs · 95385B · 660a | 15.35 µs · 2464B · 9a | 26.68 µs · 1992B · 196a | 24.44 µs · 2168B · 203a | — | 20.68 µs · 1640B · 219a |
| checked-sum | 5.403 ms · 0B · 0a | 5.027 ms · 0B · 0a | 239 µs · 0B · 0a | 22.6× | — | 88.07 µs · 0B · 0a | 15.64 ms · 4090051B · 499991a | — | 31.47 ms · 4780625B · 597520a | 17.71 ms · 3982817B · 497781a | — | 16.18 ms · 1600967B · 200022a |
| closure-counter | 5.356 µs · 64B · 2a | 5.331 µs · 64B · 2a | 935.2 ns · 64B · 2a | 5.73× | — | 40.53 ns · 0B · 0a | 43.69 µs · 92272B · 261a | 13.14 µs · 151B · 3a | 19.41 µs · 1264B · 13a | 82.55 µs · 58312B · 659a | — | 88.26 µs · 35629B · 922a |
| coroutine-gen | 55.12 µs · 240B · 3a | 55.18 µs · 240B · 3a | 9.568 µs · 240B · 3a | 5.76× | — | 42.61 µs · 208B · 7a | — | 334.4 µs · 149936B · 649a | 607.7 µs · 330650B · 6719a | 195 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150.6 µs · 672B · 6a | 153.3 µs · 688B · 6a | 51.79 µs · 672B · 6a | 2.91× | — | 87.49 µs · 400B · 13a | — | 761.1 µs · 299927B · 1300a | 3.05 ms · 1822979B · 27767a | 1.194 ms · 772901B · 14463a | — | — |
| fannkuch | 677.3 µs · 34608B · 1442a | 639.1 µs · 34608B · 1442a | 181.8 µs · 34608B · 1442a | 3.73× | — | 36.15 µs · 17280B · 720a | 2.015 ms · 456579B · 25621a | 1.626 ms · 443136B · 1460a | 20.49 ms · 14005348B · 164946a | 3.45 ms · 1367679B · 16944a | — | 4.935 ms · 2501456B · 88439a |
| fnv1a64 | 118.6 µs · 16400B · 2049a | 117.8 µs · 16400B · 2049a | 1.135 µs · 16400B · 2049a | 104× | — | 903.8 ns · 0B · 0a | 162.3 µs · 120808B · 3838a | — | 1.419 ms · 608259B · 18475a | 382.3 µs · 162921B · 7429a | — | 155.3 µs · 17282B · 2074a |
| host-call | 79.07 µs · 0B · 0a | 79.45 µs · 0B · 0a | 79.44 µs · 0B · 0a | 0.995× | — | 3.316 µs · 0B · 0a | 186.9 µs · 139264B · 3073a | 131 µs · 22536B · 1079a | 790.2 µs · 158048B · 14585a | 105.3 µs · 14920B · 1799a | — | 560.1 µs · 340639B · 9231a |
| i64-wide-fib | 27.29 ms · 2913456B · 364178a | 20.84 ms · 1942304B · 242785a | 682 µs · 16B · 1a | 40× | — | 239.9 µs · 0B · 0a | 23.57 µs · 90520B · 52a | — | 153.6 ms · 64193304B · 1942305a | 354.3 ms · 253472912B · 4248840a | — | 121.5 ms · 98686640B · 2138708a |
| indirect-recursive-fib | 1.016 ms · 0B · 0a | 1.008 ms · 0B · 0a | 60.56 µs · 0B · 0a | 16.8× | 99.21 µs · 8B · 1a | 35.06 µs · 0B · 0a | 2.06 ms · 319345B · 28655a | 1.958 ms · 704B · 2a | 2.588 ms · 4680B · 39a | 12.05 ms · 10158195B · 109494a | — | 24.47 ms · 13061337B · 394061a |
| iterative-fib | 944.4 ns · 0B · 0a | 938.9 ns · 0B · 0a | 89.32 ns · 0B · 0a | 10.6× | 84.47 ns · 8B · 1a | 12.49 ns · 0B · 0a | 24.87 µs · 90592B · 61a | 1.154 µs · 160B · 0a | 4.254 µs · 368B · 20a | 6.01 µs · 2448B · 88a | — | 6.219 µs · 944B · 81a |
| mandelbrot | 237 µs · 0B · 0a | 196.3 µs · 0B · 0a | 11.26 µs · 0B · 0a | 21.1× | — | 6.331 µs · 0B · 0a | 945.6 µs · 292346B · 25008a | 490.9 µs · 169408B · 661a | 8.271 ms · 5558658B · 104191a | 1.465 ms · 324978B · 23643a | — | 1.529 ms · 365398B · 22513a |
| map-churn | 2.547 ms · 786608B · 49a | 2.539 ms · 786608B · 49a | 665.1 µs · 786608B · 49a | 3.83× | — | 687.7 µs · 19024B · 5a | — | 11.91 ms · 7213806B · 6563a | 15.68 ms · 2369298B · 176707a | — | — | 51.13 ms · 24395136B · 725811a |
| map-items | 2.59 ms · 163232B · 4228a | 2.507 ms · 163232B · 4228a | 838.3 µs · 169984B · 4580a | 3.09× | — | 349.9 µs · 57584B · 929a | 6.623 ms · 4080461B · 69972a | — | 105.6 ms · 82247069B · 954373a | 7.546 ms · 3412865B · 134877a | — | 7.321 ms · 1747199B · 139270a |
| map-iter | 1.943 ms · 58320B · 101a | 1.939 ms · 58320B · 101a | 279.5 µs · 58320B · 101a | 6.95× | — | 537.2 µs · 19024B · 5a | — | 12.7 ms · 6177893B · 26325a | 23.92 ms · 13957133B · 201529a | — | — | 6.024 ms · 972952B · 93724a |
| map-ops | 64.23 µs · 12976B · 4a | 64.32 µs · 12976B · 4a | 12.04 µs · 12976B · 4a | 5.33× | — | 11.09 µs · 4904B · 3a | — | 287.2 µs · 114328B · 198a | 382.3 µs · 66728B · 4078a | — | — | 1.106 ms · 501522B · 15813a |
| map-string | 6.668 ms · 174184B · 9244a | 6.652 ms · 174184B · 9244a | 2.023 ms · 449776B · 10747a | 3.3× | — | 1.116 ms · 52632B · 2112a | 8.241 ms · 1463603B · 126292a | 9.516 ms · 967135B · 9917a | 15.78 ms · 590603B · 59508a | 8.78 ms · 1037340B · 80210a | — | 9.389 ms · 1281251B · 94104a |
| mat-mul | 334.1 µs · 6216B · 6a | 332 µs · 6216B · 6a | 8.97 µs · 6216B · 6a | 37.2× | — | 5.733 µs · 6144B · 3a | 1.371 ms · 431714B · 34871a | 667.5 µs · 143168B · 478a | 1.231 ms · 61304B · 537a | 1.444 ms · 90712B · 9350a | — | 924.5 µs · 36613B · 6036a |
| n-body | 514.1 µs · 504B · 14a | 428.2 µs · 504B · 14a | 18.73 µs · 504B · 14a | 27.4× | — | 7.369 µs · 0B · 0a | 1.496 ms · 386897B · 35892a | 1.255 ms · 258913B · 2002a | 3.329 ms · 658436B · 81545a | 2.399 ms · 382714B · 34975a | — | 1.753 ms · 445457B · 20669a |
| n-queens | 288.5 µs · 120B · 6a | 333.7 µs · 120B · 6a | 31.34 µs · 120B · 6a | 9.21× | — | 6.018 µs · 0B · 0a | 934.5 µs · 234865B · 17784a | 573.1 µs · 14423B · 63a | 1.109 ms · 7424B · 35a | 1.394 ms · 410346B · 5147a | — | 2.019 ms · 766004B · 33371a |
| naive-checksum | 199.7 µs · 0B · 0a | 111.6 µs · 0B · 0a | 8.733 µs · 0B · 0a | 22.9× | — | 2.761 µs · 0B · 0a | 602.4 µs · 235753B · 18206a | 479.3 µs · 174768B · 682a | 860.5 µs · 155640B · 19402a | 776.4 µs · 163816B · 20409a | — | 312.2 µs · 8977B · 2071a |
| permutation-flips | 107.2 µs · 7680B · 128a | 107 µs · 7680B · 128a | 15.65 µs · 7680B · 128a | 6.85× | — | 1.898 ns · 0B · 0a | 568.7 µs · 292858B · 9856a | 235.3 µs · 78808B · 451a | 534 µs · 122504B · 765a | 494.1 µs · 111976B · 2368a | — | 995.5 ns · 528B · 13a |
| recursive-fib-20 | 610.7 µs · 0B · 0a | 617.3 µs · 0B · 0a | 47.27 µs · 0B · 0a | 12.9× | 42.79 µs · 8B · 1a | 21.52 µs · 0B · 0a | 1.92 ms · 319345B · 28655a | 2.192 ms · 703B · 2a | 2.982 ms · 4680B · 39a | 11.96 ms · 9807922B · 109494a | — | 10.7 ms · 8302724B · 192848a |
| recursive-fib-35 | 830.3 ms · 0B · 0a | 837.4 ms · 0B · 0a | 64 ms · 0B · 0a | 13× | 58.32 ms · 8B · 1a | 29.17 ms · 0B · 0a | 2.569 s · 312797312B · 39088169a | 2.957 s · 971008B · 3793a | 4.056 s · 375360B · 46373a | 16.09 s · 13378024736B · 149350018a | — | — |
| sieve | 15.81 µs · 1048B · 2a | 15.77 µs · 1048B · 2a | 958.3 ns · 1048B · 2a | 16.5× | 1.036 µs · 8B · 1a | 372.4 ns · 0B · 0a | 142.7 µs · 122504B · 1611a | 51.66 µs · 18415B · 44a | 84.28 µs · 1872B · 25a | 76.05 µs · 5704B · 30a | — | 81.88 µs · 4368B · 795a |
| sort-stress | 394.1 µs · 5136B · 512a | 380.4 µs · 5136B · 512a | 12.73 µs · 5136B · 512a | 31× | — | 5.421 µs · 1024B · 2a | 1.249 ms · 270945B · 19965a | 852.7 µs · 36567B · 365a | 1.81 ms · 49104B · 3621a | 1.784 ms · 23448B · 2034a | — | 924.7 µs · 17473B · 1708a |
| spectral-norm | 447 µs · 648B · 6a | 358.1 µs · 648B · 6a | 8.268 µs · 648B · 6a | 54.1× | — | 7.078 µs · 576B · 3a | 1.986 ms · 571371B · 54822a | 1.076 ms · 234784B · 925a | 2.451 ms · 275337B · 33729a | 4.646 ms · 2457136B · 52718a | — | 4.082 ms · 2448022B · 74233a |
| string-build | 618.6 µs · 85408B · 4107a | 606.4 µs · 85408B · 4107a | 515.5 µs · 85408B · 4107a | 1.2× | — | 387.4 µs · 855890B · 5001a | 2.511 ms · 2211273B · 36101a | 2.362 ms · 1078110B · 13859a | 3.173 ms · 1147383B · 26883a | 2.501 ms · 1326244B · 24469a | — | 3.147 ms · 2372773B · 41432a |
| string-compare | 1.037 ms · 21136B · 1284a | 1.037 ms · 21136B · 1284a | 203.6 µs · 21136B · 1284a | 5.09× | — | 63.56 µs · 9632B · 1585a | 1.658 ms · 296281B · 20528a | 1.141 ms · 59712B · 3431a | 2.334 ms · 50744B · 3848a | 1.801 ms · 209521B · 5520a | — | 2.38 ms · 503617B · 31846a |
| struct-tree-walk | 266.1 µs · 768B · 8a | 266 µs · 768B · 8a | 111.7 µs · 768B · 8a | 2.38× | — | 1.866 ns · 0B · 0a | 661.6 µs · 458379B · 5114a | 1.374 ms · 818513B · 11253a | 1.101 ms · 558962B · 6149a | 3.56 ms · 2570664B · 34797a | — | 1.163 µs · 600B · 17a |
| tail-ping-pong | 22.03 µs · 0B · 0a | 22.13 µs · 0B · 0a | 462.2 ns · 0B · 0a | 47.7× | — | 892.3 ns · 0B · 0a | 108.9 µs · 106112B · 2001a | 36.9 µs · 21856B · 85a | 111.3 µs · 13984B · 1726a | 115.2 µs · 14280B · 1731a | — | 539.4 µs · 348831B · 9016a |
| tail-sum | 22.05 µs · 0B · 0a | 22.07 µs · 0B · 0a | 662.5 ns · 0B · 0a | 33.3× | — | 303.1 ns · 0B · 0a | 110.1 µs · 106112B · 2001a | 36.49 µs · 21855B · 85a | 111.4 µs · 13984B · 1726a | 115.1 µs · 14280B · 1731a | — | 84.79 µs · 4608B · 1017a |
| typed-array-sum | 5.992 µs · 0B · 0a | 5.997 µs · 0B · 0a | 275.8 ns · 0B · 0a | 21.7× | 266.4 ns · 8B · 1a | 1.867 ns · 0B · 0a | 46.89 µs · 94208B · 513a | 8.378 µs · 3999B · 15a | 27.38 µs · 2080B · 238a | 17.02 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.5 µs · 18424B · 2046a | 107.1 µs · 18424B · 2046a | 1.438 µs · 18424B · 2046a | 72.7× | — | 356.8 ns · 0B · 0a | 106.4 µs · 107608B · 2188a | — | 929.7 µs · 447259B · 12736a | 415.5 µs · 199938B · 7772a | — | 101.4 µs · 13545B · 1317a |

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
