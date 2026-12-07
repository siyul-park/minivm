# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.574 µs · 0B · 0a | 8.538 µs · 0B · 0a | 5.276 µs · 0B · 0a | 1.63× | — | 2.233 µs · 1024B · 128a | 35.83 µs · 96288B · 388a | 17.04 µs · 14376B · 256a | 69.67 µs · 78016B · 770a | 15.79 µs · 5712B · 266a | — | 31.02 µs · 2308B · 276a |
| any-add-fused | 5.969 ms · 0B · 0a | 5.927 ms · 0B · 0a | 144.3 µs · 0B · 0a | 41.4× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.43 ms · 1600943B · 200021a |
| any-add-split | 8.464 ms · 0B · 0a | 5.911 ms · 0B · 0a | 145 µs · 0B · 0a | 58.4× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.51 ms · 1600999B · 200021a |
| binary-trees | 1.755 ms · 768B · 8a | 1.747 ms · 768B · 8a | 610.1 µs · 768B · 8a | 2.88× | — | 290.7 µs · 201936B · 8414a | 3.793 ms · 1468183B · 62877a | 10.13 ms · 6995681B · 92703a | 8.905 ms · 5198700B · 69052a | 26.9 ms · 19457624B · 280714a | — | 29.16 ms · 15128162B · 446106a |
| branch-tree | 981.2 ns · 0B · 0a | 17.24 ns · 0B · 0a | 99.76 ns · 0B · 0a | 9.84× | 627.3 ns · 16B · 1a | 160.5 ns · 0B · 0a | 44.51 µs · 95384B · 660a | 15.16 µs · 2464B · 9a | 26.35 µs · 1992B · 196a | 24.07 µs · 2168B · 203a | — | 20.47 µs · 1640B · 219a |
| checked-sum | 5.5 ms · 0B · 0a | 5.017 ms · 0B · 0a | 238.5 µs · 0B · 0a | 23.1× | — | 87.92 µs · 0B · 0a | 15.46 ms · 4090052B · 499991a | — | 31.02 ms · 4780619B · 597520a | 17.49 ms · 3982816B · 497781a | — | 16.07 ms · 1601002B · 200022a |
| closure-counter | 5.317 µs · 64B · 2a | 5.317 µs · 64B · 2a | 922.2 ns · 64B · 2a | 5.77× | — | 40.47 ns · 0B · 0a | 40.71 µs · 92272B · 261a | 12.9 µs · 151B · 3a | 19.21 µs · 1264B · 13a | 77.41 µs · 58312B · 659a | — | 88.94 µs · 35629B · 922a |
| coroutine-gen | 55.72 µs · 240B · 3a | 55.68 µs · 240B · 3a | 9.554 µs · 240B · 3a | 5.83× | — | 42.88 µs · 208B · 7a | — | 333.4 µs · 149936B · 649a | 591.4 µs · 330649B · 6719a | 199.3 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150 µs · 672B · 6a | 152.4 µs · 688B · 6a | 51.66 µs · 672B · 6a | 2.9× | — | 86.41 µs · 400B · 13a | — | 753.5 µs · 299927B · 1300a | 2.907 ms · 1822977B · 27767a | 1.155 ms · 772901B · 14463a | — | — |
| fannkuch | 673.2 µs · 34608B · 1442a | 637 µs · 34608B · 1442a | 184.5 µs · 34608B · 1442a | 3.65× | — | 35.35 µs · 17280B · 720a | 2.036 ms · 456579B · 25621a | 1.546 ms · 443136B · 1460a | 19.15 ms · 14005345B · 164946a | 3.319 ms · 1367679B · 16944a | — | 4.763 ms · 2501424B · 88439a |
| fnv1a64 | 119.7 µs · 16400B · 2049a | 120.2 µs · 16400B · 2049a | 1.138 µs · 16400B · 2049a | 105× | — | 902.4 ns · 0B · 0a | 162 µs · 120808B · 3838a | — | 1.458 ms · 608259B · 18475a | 388.6 µs · 162921B · 7429a | — | 152.6 µs · 17282B · 2074a |
| host-call | 79.48 µs · 0B · 0a | 79.3 µs · 0B · 0a | 79.41 µs · 0B · 0a | 1× | — | 3.313 µs · 0B · 0a | 176.7 µs · 139264B · 3073a | 129.6 µs · 22536B · 1079a | 801.1 µs · 158048B · 14585a | 107.4 µs · 14920B · 1799a | — | 575.9 µs · 340639B · 9231a |
| i64-wide-fib | 27.39 ms · 2913456B · 364178a | 20.68 ms · 1942304B · 242785a | 679.1 µs · 16B · 1a | 40.3× | — | 240.2 µs · 0B · 0a | 22.39 µs · 90520B · 52a | — | 158.5 ms · 64193684B · 1942307a | 337.7 ms · 253473136B · 4248843a | — | 130.5 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 1.01 ms · 0B · 0a | 1.006 ms · 0B · 0a | 60.45 µs · 0B · 0a | 16.7× | 99.18 µs · 8B · 1a | 34.78 µs · 0B · 0a | 2.09 ms · 319345B · 28655a | 1.938 ms · 704B · 2a | 2.553 ms · 4680B · 39a | 11.06 ms · 10158183B · 109494a | — | 24.48 ms · 13061346B · 394061a |
| iterative-fib | 938.7 ns · 0B · 0a | 934.8 ns · 0B · 0a | 88.21 ns · 0B · 0a | 10.6× | 86.08 ns · 8B · 1a | 12.41 ns · 0B · 0a | 23.86 µs · 90592B · 61a | 1.199 µs · 160B · 0a | 4.23 µs · 368B · 20a | 6.162 µs · 2448B · 88a | — | 6.17 µs · 944B · 81a |
| mandelbrot | 237.3 µs · 0B · 0a | 197.8 µs · 0B · 0a | 11.2 µs · 0B · 0a | 21.2× | — | 6.319 µs · 0B · 0a | 964.8 µs · 292345B · 25008a | 486.6 µs · 169408B · 661a | 8.05 ms · 5558652B · 104191a | 1.519 ms · 324978B · 23643a | — | 1.537 ms · 365398B · 22513a |
| map-churn | 2.588 ms · 786608B · 49a | 2.585 ms · 786608B · 49a | 693.8 µs · 786608B · 49a | 3.73× | — | 688.5 µs · 19024B · 5a | — | 11.36 ms · 7213812B · 6563a | 15.68 ms · 2369304B · 176707a | — | — | 53.92 ms · 24395168B · 725811a |
| map-items | 2.509 ms · 163232B · 4228a | 2.508 ms · 163232B · 4228a | 849.7 µs · 169984B · 4580a | 2.95× | — | 354.6 µs · 57584B · 929a | 6.537 ms · 4080457B · 69972a | — | 100.2 ms · 82246989B · 954373a | 7.36 ms · 3412798B · 134876a | — | 7.35 ms · 1747205B · 139270a |
| map-iter | 1.851 ms · 58320B · 101a | 1.842 ms · 58320B · 101a | 281.9 µs · 58320B · 101a | 6.57× | — | 537 µs · 19024B · 5a | — | 12.43 ms · 6177860B · 26325a | 22.62 ms · 13957115B · 201529a | — | — | 5.967 ms · 972931B · 93724a |
| map-ops | 63.74 µs · 12976B · 4a | 63.91 µs · 12976B · 4a | 11.87 µs · 12976B · 4a | 5.37× | — | 11.24 µs · 4904B · 3a | — | 280.6 µs · 114328B · 198a | 384.7 µs · 66728B · 4078a | — | — | 1.149 ms · 501522B · 15813a |
| map-string | 6.665 ms · 174184B · 9244a | 6.628 ms · 174184B · 9244a | 1.979 ms · 503960B · 10735a | 3.37× | — | 1.12 ms · 52632B · 2112a | 8.312 ms · 1463606B · 126292a | 9.579 ms · 967131B · 9917a | 16.01 ms · 590606B · 59508a | 8.788 ms · 1037304B · 80210a | — | 9.327 ms · 1281255B · 94104a |
| mat-mul | 329 µs · 6216B · 6a | 326.6 µs · 6216B · 6a | 8.78 µs · 6216B · 6a | 37.5× | — | 5.511 µs · 6144B · 3a | 1.373 ms · 431714B · 34871a | 669.3 µs · 143169B · 478a | 1.198 ms · 61304B · 537a | 1.46 ms · 90712B · 9350a | — | 918.3 µs · 36615B · 6036a |
| n-body | 516.6 µs · 504B · 14a | 430.2 µs · 504B · 14a | 18.38 µs · 504B · 14a | 28.1× | — | 7.354 µs · 0B · 0a | 1.512 ms · 386898B · 35892a | 1.223 ms · 258914B · 2002a | 3.321 ms · 658435B · 81545a | 2.446 ms · 382714B · 34975a | — | 1.74 ms · 445464B · 20669a |
| n-queens | 287.7 µs · 120B · 6a | 332.7 µs · 120B · 6a | 31.27 µs · 120B · 6a | 9.2× | — | 6.018 µs · 0B · 0a | 958.4 µs · 234865B · 17784a | 572.5 µs · 14423B · 63a | 1.101 ms · 7424B · 35a | 1.441 ms · 410345B · 5147a | — | 2.021 ms · 766009B · 33371a |
| naive-checksum | 194.9 µs · 0B · 0a | 111.6 µs · 0B · 0a | 8.698 µs · 0B · 0a | 22.4× | — | 2.757 µs · 0B · 0a | 610.5 µs · 235753B · 18206a | 477.9 µs · 174768B · 682a | 893.8 µs · 155640B · 19402a | 800.9 µs · 163817B · 20409a | — | 310.5 µs · 8977B · 2071a |
| permutation-flips | 106.6 µs · 7680B · 128a | 106.3 µs · 7680B · 128a | 15.58 µs · 7680B · 128a | 6.84× | — | 1.876 ns · 0B · 0a | 561.7 µs · 292858B · 9856a | 234.3 µs · 78808B · 451a | 524.4 µs · 122504B · 765a | 494.6 µs · 111976B · 2368a | — | 1.054 µs · 528B · 13a |
| recursive-fib-20 | 613.3 µs · 0B · 0a | 622 µs · 0B · 0a | 47.31 µs · 0B · 0a | 13× | 42.74 µs · 8B · 1a | 21.49 µs · 0B · 0a | 1.947 ms · 319345B · 28655a | 2.281 ms · 704B · 2a | 3.012 ms · 4680B · 39a | 11.29 ms · 9807910B · 109494a | — | 10.93 ms · 8302700B · 192848a |
| recursive-fib-35 | 834.7 ms · 0B · 0a | 838.2 ms · 0B · 0a | 63.93 ms · 0B · 0a | 13.1× | 58.2 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.606 s · 312797424B · 39088167a | 2.959 s · 971008B · 3793a | 4.038 s · 375360B · 46373a | 15.51 s · 13378016976B · 149349961a | — | — |
| sieve | 15.59 µs · 1048B · 2a | 15.54 µs · 1048B · 2a | 945.4 ns · 1048B · 2a | 16.5× | 1.049 µs · 8B · 1a | 371.9 ns · 0B · 0a | 142 µs · 122504B · 1611a | 51.17 µs · 18416B · 44a | 84.32 µs · 1872B · 25a | 77.86 µs · 5704B · 30a | — | 80.72 µs · 4368B · 795a |
| sort-stress | 395.7 µs · 5136B · 512a | 380.3 µs · 5136B · 512a | 12.7 µs · 5136B · 512a | 31.1× | — | 5.379 µs · 1024B · 2a | 1.281 ms · 270945B · 19965a | 857.3 µs · 36567B · 365a | 1.792 ms · 49104B · 3621a | 1.778 ms · 23448B · 2034a | — | 920.3 µs · 17473B · 1708a |
| spectral-norm | 447.6 µs · 648B · 6a | 356 µs · 648B · 6a | 8.518 µs · 648B · 6a | 52.5× | — | 7.046 µs · 576B · 3a | 2.055 ms · 571371B · 54822a | 1.092 ms · 234783B · 925a | 2.451 ms · 275337B · 33729a | 4.657 ms · 2457134B · 52718a | — | 4.151 ms · 2448023B · 74233a |
| string-build | 621.5 µs · 85408B · 4107a | 605 µs · 85408B · 4107a | 514.2 µs · 85408B · 4107a | 1.21× | — | 384.3 µs · 855890B · 5001a | 2.505 ms · 2211273B · 36101a | 2.403 ms · 1078109B · 13859a | 3.127 ms · 1147382B · 26883a | 2.507 ms · 1326244B · 24469a | — | 3.126 ms · 2372777B · 41432a |
| string-compare | 1.03 ms · 21136B · 1284a | 1.026 ms · 21136B · 1284a | 201.9 µs · 21136B · 1284a | 5.1× | — | 63.14 µs · 9632B · 1585a | 1.67 ms · 296281B · 20528a | 1.142 ms · 59712B · 3431a | 2.33 ms · 50744B · 3848a | 1.847 ms · 209521B · 5520a | — | 2.365 ms · 503608B · 31846a |
| struct-tree-walk | 262.7 µs · 768B · 8a | 262.5 µs · 768B · 8a | 111.5 µs · 768B · 8a | 2.36× | — | 1.89 ns · 0B · 0a | 643.3 µs · 458378B · 5114a | 1.359 ms · 818514B · 11253a | 1.084 ms · 558960B · 6149a | 3.439 ms · 2570661B · 34797a | — | 1.2 µs · 600B · 17a |
| tail-ping-pong | 22.17 µs · 0B · 0a | 22.04 µs · 0B · 0a | 464.9 ns · 0B · 0a | 47.7× | — | 890.8 ns · 0B · 0a | 109.8 µs · 106112B · 2001a | 35.54 µs · 21855B · 85a | 111.7 µs · 13984B · 1726a | 117.9 µs · 14280B · 1731a | — | 544.3 µs · 348831B · 9016a |
| tail-sum | 22.14 µs · 0B · 0a | 22.15 µs · 0B · 0a | 665.8 ns · 0B · 0a | 33.2× | — | 302.5 ns · 0B · 0a | 110.3 µs · 106112B · 2001a | 35.95 µs · 21856B · 85a | 111.2 µs · 13984B · 1726a | 118.3 µs · 14280B · 1731a | — | 84.49 µs · 4608B · 1017a |
| typed-array-sum | 5.997 µs · 0B · 0a | 5.971 µs · 0B · 0a | 264.8 ns · 0B · 0a | 22.6× | 268 ns · 8B · 1a | 1.899 ns · 0B · 0a | 43.68 µs · 94208B · 513a | 8.214 µs · 3999B · 15a | 27.85 µs · 2080B · 238a | 17.51 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108.7 µs · 18424B · 2046a | 106.8 µs · 18424B · 2046a | 1.322 µs · 18424B · 2046a | 82.2× | — | 356.3 ns · 0B · 0a | 103.4 µs · 107608B · 2188a | — | 965.6 µs · 447251B · 12735a | 429.8 µs · 199938B · 7772a | — | 102.9 µs · 13545B · 1317a |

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
