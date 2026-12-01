# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.254 µs · 0B · 0a | 8.22 µs · 0B · 0a | 5.358 µs · 0B · 0a | 1.54× | — | 2.178 µs · 1024B · 128a | 36.83 µs · 96289B · 388a | 17.4 µs · 14376B · 256a | 71.74 µs · 78016B · 770a | 14.74 µs · 5712B · 266a | — | 31.46 µs · 2308B · 276a |
| any-add-fused | 6.19 ms · 0B · 0a | 6.136 ms · 0B · 0a | 435.2 µs · 0B · 0a | 14.2× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.47 ms · 1600933B · 200021a |
| any-add-split | 8.804 ms · 0B · 0a | 8.747 ms · 0B · 0a | 438.3 µs · 0B · 0a | 20.1× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.48 ms · 1600982B · 200021a |
| binary-trees | 1.701 ms · 768B · 8a | 1.701 ms · 768B · 8a | 617.3 µs · 768B · 8a | 2.76× | — | 298.6 µs · 201936B · 8414a | 3.917 ms · 1468184B · 62877a | 10.61 ms · 6995673B · 92703a | 9.099 ms · 5198695B · 69052a | 27.5 ms · 19457609B · 280714a | — | 29.85 ms · 15128189B · 446106a |
| branch-tree | 1.039 µs · 0B · 0a | 16.91 ns · 0B · 0a | 84.4 ns · 0B · 0a | 12.3× | 627.1 ns · 16B · 1a | 160.4 ns · 0B · 0a | 45.63 µs · 95384B · 660a | 15.28 µs · 2463B · 9a | 26.55 µs · 1992B · 196a | 24.22 µs · 2168B · 203a | — | 20.62 µs · 1640B · 219a |
| checked-sum | 5.058 ms · 0B · 0a | 4.703 ms · 0B · 0a | 239.1 µs · 0B · 0a | 21.2× | — | 87.94 µs · 0B · 0a | 16.14 ms · 4090058B · 499991a | — | 32.46 ms · 4780616B · 597520a | 18.35 ms · 3982816B · 497781a | — | 16.05 ms · 1601034B · 200022a |
| closure-counter | 5.166 µs · 64B · 2a | 5.192 µs · 64B · 2a | 934.5 ns · 64B · 2a | 5.53× | — | 40.11 ns · 0B · 0a | 40.18 µs · 92272B · 261a | 12.99 µs · 151B · 3a | 19.25 µs · 1264B · 13a | 80.14 µs · 58312B · 659a | — | 93.64 µs · 35629B · 922a |
| coroutine-gen | 57.73 µs · 128B · 2a | 57.91 µs · 128B · 2a | 57.86 µs · 128B · 2a | 0.998× | — | 42.76 µs · 208B · 7a | — | 330.3 µs · 149936B · 649a | 607.7 µs · 330650B · 6719a | 202.2 µs · 91800B · 3646a | — | — |
| fannkuch | 660.6 µs · 34608B · 1442a | 620.4 µs · 34608B · 1442a | 217.6 µs · 34608B · 1442a | 3.04× | — | 35.67 µs · 17280B · 720a | 2.031 ms · 456578B · 25621a | 1.552 ms · 443136B · 1460a | 19.73 ms · 14005340B · 164946a | 3.394 ms · 1367676B · 16944a | — | 4.885 ms · 2501423B · 88439a |
| fnv1a64 | 117.5 µs · 16400B · 2049a | 117.4 µs · 16400B · 2049a | 1.152 µs · 16400B · 2049a | 102× | — | 902.6 ns · 0B · 0a | 163.1 µs · 120808B · 3838a | — | 1.528 ms · 608259B · 18475a | 398.6 µs · 162921B · 7429a | — | 153.7 µs · 17282B · 2074a |
| host-call | 461.8 µs · 41752B · 3080a | 471.5 µs · 41752B · 3080a | 476 µs · 41752B · 3080a | 0.97× | — | 3.319 µs · 0B · 0a | 180.7 µs · 139264B · 3073a | 132.3 µs · 22536B · 1079a | 823.8 µs · 158049B · 14585a | 106.6 µs · 14920B · 1799a | — | 597.3 µs · 340641B · 9231a |
| i64-wide-fib | 26.86 ms · 2913456B · 364178a | 19.72 ms · 1942304B · 242785a | 680.6 µs · 16B · 1a | 39.5× | — | 238.6 µs · 0B · 0a | 24.51 µs · 90520B · 52a | — | 163.1 ms · 64193328B · 1942306a | 350.1 ms · 253472784B · 4248841a | — | 132.7 ms · 98686581B · 2138708a |
| indirect-recursive-fib | 971.5 µs · 0B · 0a | 970 µs · 0B · 0a | 60.46 µs · 0B · 0a | 16.1× | 98.56 µs · 8B · 1a | 35.1 µs · 0B · 0a | 2.108 ms · 319347B · 28655a | 1.937 ms · 704B · 2a | 2.533 ms · 4680B · 39a | 11.44 ms · 10158196B · 109494a | — | 24.75 ms · 13061306B · 394061a |
| iterative-fib | 887.5 ns · 0B · 0a | 879.8 ns · 0B · 0a | 81.75 ns · 0B · 0a | 10.9× | 86.38 ns · 8B · 1a | 11.91 ns · 0B · 0a | 24.15 µs · 90592B · 61a | 1.167 µs · 159B · 0a | 4.264 µs · 368B · 20a | 6.207 µs · 2448B · 88a | — | 6.146 µs · 944B · 81a |
| mandelbrot | 228 µs · 0B · 0a | 190.8 µs · 0B · 0a | 11.26 µs · 0B · 0a | 20.2× | — | 6.322 µs · 0B · 0a | 995.9 µs · 292345B · 25008a | 493.2 µs · 169408B · 661a | 8.239 ms · 5558656B · 104191a | 1.515 ms · 324978B · 23643a | — | 1.558 ms · 365403B · 22513a |
| map-churn | 2.462 ms · 786608B · 49a | 2.456 ms · 786608B · 49a | 641.9 µs · 786608B · 49a | 3.84× | — | 685.6 µs · 19024B · 5a | — | 11.63 ms · 7213821B · 6563a | 15.86 ms · 2369292B · 176707a | — | — | 55.82 ms · 24395120B · 725811a |
| map-iter | 3.205 ms · 249040B · 24645a | 3.016 ms · 249040B · 24645a | 2.952 ms · 249040B · 24645a | 1.09× | — | 534.5 µs · 19024B · 5a | — | 12.41 ms · 6177859B · 26325a | 22.76 ms · 13957115B · 201529a | — | — | 6.001 ms · 972942B · 93724a |
| map-ops | 60.4 µs · 12976B · 4a | 60.45 µs · 12976B · 4a | 11.45 µs · 12976B · 4a | 5.27× | — | 10.82 µs · 4904B · 3a | — | 278.4 µs · 114328B · 198a | 383.1 µs · 66728B · 4078a | — | — | 1.211 ms · 501523B · 15813a |
| map-string | 6.562 ms · 174184B · 9244a | 6.602 ms · 174184B · 9244a | 2.091 ms · 709280B · 12201a | 3.14× | — | 1.116 ms · 52632B · 2112a | 8.318 ms · 1463602B · 126292a | 9.445 ms · 967148B · 9917a | 16.13 ms · 590606B · 59508a | 8.926 ms · 1037343B · 80210a | — | 9.417 ms · 1281233B · 94104a |
| mat-mul | 313.3 µs · 6216B · 6a | 313.4 µs · 6216B · 6a | 8.499 µs · 6216B · 6a | 36.9× | — | 5.44 µs · 6144B · 3a | 1.388 ms · 431714B · 34871a | 669.7 µs · 143168B · 478a | 1.206 ms · 61304B · 537a | 1.478 ms · 90712B · 9350a | — | 920.2 µs · 36612B · 6036a |
| n-body | 494.6 µs · 504B · 14a | 411.2 µs · 504B · 14a | 19.24 µs · 504B · 14a | 25.7× | — | 7.346 µs · 0B · 0a | 1.527 ms · 386897B · 35892a | 1.211 ms · 258913B · 2002a | 3.385 ms · 658435B · 81545a | 2.493 ms · 382714B · 34975a | — | 1.777 ms · 445467B · 20669a |
| n-queens | 276.5 µs · 120B · 6a | 317.8 µs · 120B · 6a | 31.79 µs · 120B · 6a | 8.7× | — | 6.001 µs · 0B · 0a | 965.6 µs · 234865B · 17784a | 570.6 µs · 14423B · 63a | 1.091 ms · 7424B · 35a | 1.44 ms · 410346B · 5147a | — | 2.019 ms · 766003B · 33371a |
| naive-checksum | 189.4 µs · 0B · 0a | 107.9 µs · 0B · 0a | 8.767 µs · 0B · 0a | 21.6× | — | 2.759 µs · 0B · 0a | 623 µs · 235753B · 18206a | 481.4 µs · 174768B · 682a | 880.7 µs · 155641B · 19402a | 809.4 µs · 163816B · 20409a | — | 310.8 µs · 8977B · 2071a |
| permutation-flips | 103.4 µs · 7680B · 128a | 103.8 µs · 7680B · 128a | 17.3 µs · 7680B · 128a | 5.98× | — | 1.864 ns · 0B · 0a | 569.2 µs · 292857B · 9856a | 236.9 µs · 78808B · 451a | 529.2 µs · 122504B · 765a | 497.3 µs · 111976B · 2368a | — | 1.04 µs · 528B · 13a |
| recursive-fib-20 | 581.2 µs · 0B · 0a | 581.9 µs · 0B · 0a | 47.35 µs · 0B · 0a | 12.3× | 42.74 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.948 ms · 319345B · 28655a | 2.193 ms · 703B · 2a | 2.959 ms · 4680B · 39a | 11.54 ms · 9807915B · 109494a | — | 11.19 ms · 8302722B · 192848a |
| recursive-fib-35 | 790.6 ms · 0B · 0a | 793.1 ms · 0B · 0a | 63.98 ms · 0B · 0a | 12.4× | 58.26 ms · 8B · 1a | 29.11 ms · 0B · 0a | 2.568 s · 312797344B · 39088167a | 2.965 s · 971008B · 3793a | 4.024 s · 375360B · 46373a | 15.7 s · 13378016544B · 149349951a | — | — |
| sieve | 15.16 µs · 1048B · 2a | 15.19 µs · 1048B · 2a | 935.1 ns · 1048B · 2a | 16.2× | 1.033 µs · 8B · 1a | 351.5 ns · 0B · 0a | 140.2 µs · 122504B · 1611a | 50.98 µs · 18416B · 44a | 84.25 µs · 1872B · 25a | 77.43 µs · 5704B · 30a | — | 80.44 µs · 4368B · 795a |
| sort-stress | 387.1 µs · 5136B · 512a | 369.1 µs · 5136B · 512a | 12.74 µs · 5136B · 512a | 30.4× | — | 5.875 µs · 1024B · 2a | 1.298 ms · 270945B · 19965a | 857.1 µs · 36567B · 365a | 1.792 ms · 49104B · 3621a | 1.781 ms · 23448B · 2034a | — | 924 µs · 17474B · 1708a |
| spectral-norm | 428.6 µs · 648B · 6a | 351.2 µs · 648B · 6a | 8.607 µs · 648B · 6a | 49.8× | — | 7.07 µs · 576B · 3a | 2.105 ms · 571371B · 54822a | 1.095 ms · 234784B · 925a | 2.493 ms · 275337B · 33729a | 4.767 ms · 2457134B · 52718a | — | 4.31 ms · 2448018B · 74233a |
| string-build | 621.9 µs · 85408B · 4107a | 611.3 µs · 85408B · 4107a | 565.6 µs · 85408B · 4107a | 1.1× | — | 368.7 µs · 855889B · 5001a | 2.473 ms · 2211273B · 36101a | 2.307 ms · 1078111B · 13859a | 3.174 ms · 1147381B · 26883a | 2.522 ms · 1326244B · 24469a | — | 3.131 ms · 2372784B · 41432a |
| string-compare | 998.5 µs · 21136B · 1284a | 993.7 µs · 21136B · 1284a | 218.3 µs · 21136B · 1284a | 4.57× | — | 63.74 µs · 9632B · 1585a | 1.694 ms · 296282B · 20528a | 1.136 ms · 59712B · 3431a | 2.333 ms · 50744B · 3848a | 1.87 ms · 209521B · 5520a | — | 2.408 ms · 503615B · 31846a |
| struct-tree-walk | 259.3 µs · 768B · 8a | 258.7 µs · 768B · 8a | 111.4 µs · 768B · 8a | 2.33× | — | 1.864 ns · 0B · 0a | 660.8 µs · 458379B · 5114a | 1.37 ms · 818512B · 11253a | 1.113 ms · 558961B · 6149a | 3.544 ms · 2570664B · 34797a | — | 1.236 µs · 600B · 17a |
| tail-ping-pong | 21.72 µs · 0B · 0a | 21.64 µs · 0B · 0a | 472.6 ns · 0B · 0a | 46× | — | 891.2 ns · 0B · 0a | 108.6 µs · 106112B · 2001a | 36.28 µs · 21856B · 85a | 113.8 µs · 13984B · 1726a | 121.5 µs · 14280B · 1731a | — | 565.1 µs · 348831B · 9016a |
| tail-sum | 21.63 µs · 0B · 0a | 21.71 µs · 0B · 0a | 665 ns · 0B · 0a | 32.5× | — | 300.9 ns · 0B · 0a | 109.3 µs · 106112B · 2001a | 36.31 µs · 21856B · 85a | 113.2 µs · 13984B · 1726a | 122.3 µs · 14280B · 1731a | — | 84.22 µs · 4608B · 1017a |
| typed-array-sum | 5.663 µs · 0B · 0a | 5.702 µs · 0B · 0a | 260.4 ns · 0B · 0a | 21.7× | 267.2 ns · 8B · 1a | 1.869 ns · 0B · 0a | 45.45 µs · 94208B · 513a | 8.691 µs · 3999B · 15a | 27.5 µs · 2080B · 238a | 17.57 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.7 µs · 18424B · 2046a | 105.2 µs · 18424B · 2046a | 1.324 µs · 18424B · 2046a | 79.1× | — | 361.3 ns · 0B · 0a | 105.5 µs · 107608B · 2188a | — | 1.032 ms · 447258B · 12736a | 449.9 µs · 199938B · 7772a | — | 101.8 µs · 13545B · 1317a |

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
