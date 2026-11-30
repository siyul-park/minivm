# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.271 µs · 0B · 0a | 8.195 µs · 0B · 0a | 5.342 µs · 0B · 0a | 1.55× | — | 2.265 µs · 1024B · 128a | 38.45 µs · 96288B · 388a | 17.53 µs · 14375B · 256a | 71.99 µs · 78016B · 770a | 14.68 µs · 5712B · 266a | — | 31.14 µs · 2308B · 276a |
| binary-trees | 1.706 ms · 768B · 8a | 1.694 ms · 768B · 8a | 620.1 µs · 768B · 8a | 2.75× | — | 326.1 µs · 201936B · 8414a | 4.067 ms · 1468185B · 62877a | 10.35 ms · 6995669B · 92703a | 8.945 ms · 5198705B · 69052a | 27.96 ms · 19457598B · 280714a | — | 29.57 ms · 15128218B · 446106a |
| branch-tree | 982.3 ns · 0B · 0a | 17.04 ns · 0B · 0a | 83.19 ns · 0B · 0a | 11.8× | 625.1 ns · 16B · 1a | 160.4 ns · 0B · 0a | 46.26 µs · 95384B · 660a | 15.13 µs · 2464B · 9a | 26.9 µs · 1992B · 196a | 24.5 µs · 2168B · 203a | — | 20.79 µs · 1640B · 219a |
| checked-sum | 5.089 ms · 0B · 0a | 4.693 ms · 0B · 0a | 239 µs · 0B · 0a | 21.3× | — | 88.01 µs · 0B · 0a | 15.87 ms · 4090060B · 499991a | — | 32.25 ms · 4780635B · 597520a | 18.56 ms · 3982829B · 497781a | — | 16.24 ms · 1601029B · 200022a |
| closure-counter | 5.22 µs · 64B · 2a | 5.216 µs · 64B · 2a | 914.2 ns · 64B · 2a | 5.71× | — | 40.52 ns · 0B · 0a | 41.01 µs · 92272B · 261a | 12.99 µs · 151B · 3a | 19.41 µs · 1264B · 13a | 79.72 µs · 58312B · 659a | — | 91.61 µs · 35629B · 922a |
| coroutine-gen | 58.02 µs · 128B · 2a | 58.31 µs · 128B · 2a | 58.21 µs · 128B · 2a | 0.997× | — | 43.56 µs · 208B · 7a | — | 330.2 µs · 149936B · 649a | 610.5 µs · 330649B · 6719a | 201.8 µs · 91800B · 3646a | — | — |
| fannkuch | 656.6 µs · 34608B · 1442a | 622.7 µs · 34608B · 1442a | 218 µs · 34608B · 1442a | 3.01× | — | 36.12 µs · 17280B · 720a | 2.046 ms · 456579B · 25621a | 1.552 ms · 443136B · 1460a | 19.6 ms · 14005368B · 164946a | 3.411 ms · 1367677B · 16944a | — | 4.764 ms · 2501435B · 88439a |
| fnv1a64 | 113.5 µs · 16400B · 2049a | 114.6 µs · 16400B · 2049a | 1.15 µs · 16400B · 2049a | 98.7× | — | 902.4 ns · 0B · 0a | 162.2 µs · 120808B · 3838a | — | 1.527 ms · 608255B · 18475a | 400.5 µs · 162921B · 7429a | — | 154.9 µs · 17282B · 2074a |
| host-call | 472.2 µs · 41752B · 3080a | 488.2 µs · 41752B · 3080a | 478.2 µs · 41752B · 3080a | 0.987× | — | 3.312 µs · 0B · 0a | 181.4 µs · 139264B · 3073a | 131.1 µs · 22536B · 1079a | 784.8 µs · 158048B · 14585a | 106.2 µs · 14920B · 1799a | — | 572.9 µs · 340640B · 9231a |
| i64-wide-fib | 26.7 ms · 2913456B · 364178a | 19.91 ms · 1942304B · 242785a | 680.3 µs · 16B · 1a | 39.2× | — | 238.7 µs · 0B · 0a | 22.77 µs · 90520B · 52a | — | 164.5 ms · 64193500B · 1942306a | 353.7 ms · 253472656B · 4248840a | — | 133.4 ms · 98686586B · 2138708a |
| indirect-recursive-fib | 971.2 µs · 0B · 0a | 971.3 µs · 0B · 0a | 60.48 µs · 0B · 0a | 16.1× | 101 µs · 8B · 1a | 35.08 µs · 0B · 0a | 2.095 ms · 319345B · 28655a | 1.976 ms · 704B · 2a | 2.603 ms · 4680B · 39a | 11.77 ms · 10158201B · 109494a | — | 24.11 ms · 13061361B · 394062a |
| iterative-fib | 883.6 ns · 0B · 0a | 875.5 ns · 0B · 0a | 83.68 ns · 0B · 0a | 10.6× | 85.32 ns · 8B · 1a | 12.42 ns · 0B · 0a | 25.36 µs · 90592B · 61a | 1.15 µs · 160B · 0a | 4.262 µs · 368B · 20a | 6.188 µs · 2448B · 88a | — | 6.188 µs · 944B · 81a |
| mandelbrot | 228.2 µs · 0B · 0a | 189.9 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.3× | — | 6.352 µs · 0B · 0a | 958.5 µs · 292345B · 25008a | 485.4 µs · 169408B · 661a | 8.306 ms · 5558649B · 104191a | 1.507 ms · 324978B · 23643a | — | 1.535 ms · 365399B · 22513a |
| map-churn | 2.524 ms · 786608B · 49a | 2.544 ms · 786608B · 49a | 722 µs · 786608B · 49a | 3.5× | — | 688.1 µs · 19024B · 5a | — | 11.74 ms · 7213814B · 6563a | 16.02 ms · 2369290B · 176707a | — | — | 52.76 ms · 24395117B · 725811a |
| map-iter | 3.067 ms · 249040B · 24645a | 3.058 ms · 249040B · 24645a | 3.018 ms · 249040B · 24645a | 1.02× | — | 545.2 µs · 19024B · 5a | — | 12.8 ms · 6177866B · 26325a | 23.45 ms · 13957109B · 201529a | — | — | 5.974 ms · 972954B · 93724a |
| map-ops | 60.88 µs · 12976B · 4a | 61.34 µs · 12976B · 4a | 11.95 µs · 12976B · 4a | 5.1× | — | 11.07 µs · 4904B · 3a | — | 283.8 µs · 114328B · 198a | 388.8 µs · 66728B · 4078a | — | — | 1.147 ms · 501516B · 15813a |
| map-string | 6.532 ms · 174184B · 9244a | 6.52 ms · 174184B · 9244a | 2.104 ms · 767320B · 13718a | 3.11× | — | 1.119 ms · 52632B · 2112a | 8.422 ms · 1463603B · 126292a | 9.538 ms · 967162B · 9917a | 16.2 ms · 590600B · 59508a | 8.884 ms · 1037298B · 80209a | — | 9.354 ms · 1281236B · 94104a |
| mat-mul | 311.8 µs · 6216B · 6a | 311.9 µs · 6216B · 6a | 8.826 µs · 6216B · 6a | 35.3× | — | 5.588 µs · 6144B · 3a | 1.385 ms · 431714B · 34871a | 660.8 µs · 143168B · 478a | 1.23 ms · 61304B · 537a | 1.468 ms · 90712B · 9350a | — | 931.9 µs · 36613B · 6036a |
| n-body | 498.5 µs · 504B · 14a | 414.4 µs · 504B · 14a | 18.99 µs · 504B · 14a | 26.3× | — | 7.363 µs · 0B · 0a | 1.515 ms · 386897B · 35892a | 1.211 ms · 258913B · 2002a | 3.351 ms · 658435B · 81545a | 2.454 ms · 382714B · 34975a | — | 1.773 ms · 445468B · 20669a |
| n-queens | 274 µs · 120B · 6a | 315.6 µs · 120B · 6a | 31.7 µs · 120B · 6a | 8.65× | — | 6.025 µs · 0B · 0a | 970.7 µs · 234865B · 17784a | 569.9 µs · 14423B · 63a | 1.107 ms · 7424B · 35a | 1.44 ms · 410345B · 5147a | — | 2.049 ms · 766006B · 33371a |
| naive-checksum | 188.6 µs · 0B · 0a | 108.1 µs · 0B · 0a | 8.738 µs · 0B · 0a | 21.6× | — | 2.758 µs · 0B · 0a | 623.4 µs · 235753B · 18206a | 477.3 µs · 174768B · 682a | 883.2 µs · 155640B · 19402a | 790.3 µs · 163816B · 20409a | — | 313.2 µs · 8977B · 2071a |
| permutation-flips | 104 µs · 7680B · 128a | 103.6 µs · 7680B · 128a | 17.3 µs · 7680B · 128a | 6.01× | — | 1.877 ns · 0B · 0a | 578.1 µs · 292858B · 9856a | 236.4 µs · 78808B · 451a | 538.6 µs · 122504B · 765a | 497.3 µs · 111976B · 2368a | — | 1.051 µs · 528B · 13a |
| recursive-fib-20 | 573.3 µs · 0B · 0a | 581 µs · 0B · 0a | 47.21 µs · 0B · 0a | 12.1× | 42.74 µs · 8B · 1a | 21.45 µs · 0B · 0a | 1.972 ms · 319346B · 28655a | 2.157 ms · 704B · 2a | 2.997 ms · 4680B · 39a | 11.67 ms · 9807907B · 109494a | — | 10.98 ms · 8302689B · 192847a |
| recursive-fib-35 | 786.4 ms · 0B · 0a | 787.5 ms · 0B · 0a | 63.9 ms · 0B · 0a | 12.3× | 58.21 ms · 8B · 1a | 29.19 ms · 0B · 0a | 2.624 s · 312797392B · 39088167a | 2.948 s · 971008B · 3793a | 4.069 s · 375376B · 46373a | 16.11 s · 13378017008B · 149349980a | — | — |
| sieve | 15.15 µs · 1048B · 2a | 15.12 µs · 1048B · 2a | 967.1 ns · 1048B · 2a | 15.7× | 1.028 µs · 8B · 1a | 372 ns · 0B · 0a | 142.7 µs · 122504B · 1611a | 51.33 µs · 18416B · 44a | 84.79 µs · 1872B · 25a | 77.7 µs · 5704B · 30a | — | 82.01 µs · 4368B · 795a |
| sort-stress | 389.7 µs · 5136B · 512a | 374.3 µs · 5136B · 512a | 12.82 µs · 5136B · 512a | 30.4× | — | 5.348 µs · 1024B · 2a | 1.293 ms · 270945B · 19965a | 845.5 µs · 36568B · 365a | 1.794 ms · 49104B · 3621a | 1.77 ms · 23448B · 2034a | — | 918.5 µs · 17475B · 1708a |
| spectral-norm | 425.8 µs · 648B · 6a | 343.9 µs · 648B · 6a | 8.43 µs · 648B · 6a | 50.5× | — | 7.059 µs · 576B · 3a | 2.096 ms · 571371B · 54822a | 1.082 ms · 234784B · 925a | 2.468 ms · 275337B · 33729a | 4.838 ms · 2457135B · 52718a | — | 4.28 ms · 2448008B · 74233a |
| string-build | 608.3 µs · 85408B · 4107a | 602.1 µs · 85408B · 4107a | 547.5 µs · 85408B · 4107a | 1.11× | — | 391.7 µs · 855889B · 5001a | 2.563 ms · 2211273B · 36101a | 2.368 ms · 1078111B · 13859a | 3.258 ms · 1147381B · 26883a | 2.529 ms · 1326241B · 24469a | — | 3.177 ms · 2372789B · 41432a |
| string-compare | 1.004 ms · 21136B · 1284a | 1.001 ms · 21136B · 1284a | 219.1 µs · 21136B · 1284a | 4.58× | — | 65.64 µs · 9632B · 1585a | 1.696 ms · 296281B · 20528a | 1.146 ms · 59712B · 3431a | 2.328 ms · 50744B · 3848a | 1.817 ms · 209521B · 5520a | — | 2.363 ms · 503618B · 31846a |
| struct-tree-walk | 257.7 µs · 768B · 8a | 258.2 µs · 768B · 8a | 111 µs · 768B · 8a | 2.32× | — | 1.877 ns · 0B · 0a | 654.2 µs · 458380B · 5114a | 1.379 ms · 818512B · 11253a | 1.107 ms · 558960B · 6149a | 3.541 ms · 2570665B · 34797a | — | 1.229 µs · 600B · 17a |
| tail-ping-pong | 21.71 µs · 0B · 0a | 21.64 µs · 0B · 0a | 481.3 ns · 0B · 0a | 45.1× | — | 891.8 ns · 0B · 0a | 110.4 µs · 106112B · 2001a | 35.64 µs · 21856B · 85a | 114.8 µs · 13984B · 1726a | 118.2 µs · 14280B · 1731a | — | 571.8 µs · 348833B · 9016a |
| tail-sum | 21.59 µs · 0B · 0a | 21.77 µs · 0B · 0a | 682.6 ns · 0B · 0a | 31.6× | — | 302.5 ns · 0B · 0a | 110.9 µs · 106112B · 2001a | 35.6 µs · 21856B · 85a | 113.3 µs · 13984B · 1726a | 119.2 µs · 14280B · 1731a | — | 84.73 µs · 4608B · 1017a |
| typed-array-sum | 5.65 µs · 0B · 0a | 5.698 µs · 0B · 0a | 264.5 ns · 0B · 0a | 21.4× | 265.8 ns · 8B · 1a | 1.892 ns · 0B · 0a | 45.76 µs · 94208B · 513a | 8.316 µs · 4000B · 15a | 27.53 µs · 2080B · 238a | 17.41 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.1 µs · 18424B · 2046a | 106 µs · 18424B · 2046a | 1.382 µs · 18424B · 2046a | 76.8× | — | 356.3 ns · 0B · 0a | 106 µs · 107608B · 2188a | — | 1.013 ms · 447256B · 12736a | 437.8 µs · 199938B · 7772a | — | 101.5 µs · 13545B · 1317a |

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
