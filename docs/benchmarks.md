# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.155 µs · 0B · 0a | 8.132 µs · 0B · 0a | 5.351 µs · 0B · 0a | 1.52× | — | 2.212 µs · 1024B · 128a | 38.15 µs · 96288B · 388a | 19.71 µs · 14376B · 256a | 78.47 µs · 78016B · 770a | 14.4 µs · 5712B · 266a | — | 30.96 µs · 2308B · 276a |
| binary-trees | 1.635 ms · 768B · 8a | 1.635 ms · 768B · 8a | 557 µs · 768B · 8a | 2.93× | — | 295.6 µs · 201936B · 8414a | 3.855 ms · 1468183B · 62877a | 10.56 ms · 6995678B · 92703a | 9.03 ms · 5198695B · 69052a | 27.12 ms · 19457586B · 280714a | — | 30.57 ms · 15128214B · 446106a |
| branch-tree | 928.8 ns · 0B · 0a | 19.66 ns · 0B · 0a | 85 ns · 0B · 0a | 10.9× | 622.7 ns · 16B · 1a | 160.7 ns · 0B · 0a | 44 µs · 95384B · 660a | 14.98 µs · 2464B · 9a | 26.68 µs · 1992B · 196a | 24.63 µs · 2168B · 203a | — | 20.53 µs · 1640B · 219a |
| checked-sum | 5.079 ms · 0B · 0a | 4.713 ms · 0B · 0a | 238.8 µs · 0B · 0a | 21.3× | — | 87.98 µs · 0B · 0a | 15.73 ms · 4090060B · 499991a | — | 32.39 ms · 4780620B · 597520a | 18.31 ms · 3982817B · 497781a | — | 16.22 ms · 1600991B · 200022a |
| closure-counter | 5.099 µs · 64B · 2a | 5.127 µs · 64B · 2a | 930 ns · 64B · 2a | 5.48× | — | 40.46 ns · 0B · 0a | 38.74 µs · 92272B · 261a | 13.12 µs · 151B · 3a | 19.32 µs · 1264B · 13a | 76.14 µs · 58313B · 659a | — | 94.07 µs · 35628B · 922a |
| coroutine-gen | 57.99 µs · 128B · 2a | 58.09 µs · 128B · 2a | 57.85 µs · 128B · 2a | 1× | — | 42.36 µs · 208B · 7a | — | 324.7 µs · 149936B · 649a | 579.9 µs · 330649B · 6719a | 199.1 µs · 91800B · 3646a | — | — |
| fannkuch | 665 µs · 34608B · 1442a | 640.3 µs · 34608B · 1442a | 222.5 µs · 34608B · 1442a | 2.99× | — | 35.26 µs · 17280B · 720a | 2.039 ms · 456578B · 25621a | 1.51 ms · 443135B · 1460a | 18.81 ms · 14005356B · 164946a | 3.361 ms · 1367677B · 16944a | — | 4.789 ms · 2501445B · 88439a |
| fnv1a64 | 116.8 µs · 16400B · 2049a | 116.9 µs · 16400B · 2049a | 1.155 µs · 16400B · 2049a | 101× | — | 902.4 ns · 0B · 0a | 161.9 µs · 120808B · 3838a | — | 1.474 ms · 608259B · 18475a | 392.4 µs · 162921B · 7429a | — | 157 µs · 17282B · 2074a |
| host-call | 463.6 µs · 41752B · 3080a | 501.8 µs · 41752B · 3080a | 474 µs · 41752B · 3080a | 0.978× | — | 3.312 µs · 0B · 0a | 176.4 µs · 139264B · 3073a | 134.4 µs · 22536B · 1079a | 803.5 µs · 158048B · 14585a | 107.9 µs · 14920B · 1799a | — | 598 µs · 340638B · 9231a |
| i64-wide-fib | 27.32 ms · 2913440B · 364178a | 20.32 ms · 1942304B · 242785a | 680.4 µs · 16B · 1a | 40.2× | — | 239.2 µs · 0B · 0a | 22.37 µs · 90520B · 52a | — | 157.8 ms · 64193224B · 1942305a | 335.7 ms · 253472544B · 4248840a | — | 131.5 ms · 98686634B · 2138708a |
| indirect-recursive-fib | 973.2 µs · 0B · 0a | 971.7 µs · 0B · 0a | 60.47 µs · 0B · 0a | 16.1× | 98.72 µs · 8B · 1a | 34.93 µs · 0B · 0a | 2.089 ms · 319345B · 28655a | 1.96 ms · 704B · 2a | 2.545 ms · 4680B · 39a | 11.29 ms · 10158190B · 109494a | — | 25.93 ms · 13061323B · 394061a |
| iterative-fib | 888.8 ns · 0B · 0a | 874.3 ns · 0B · 0a | 85.18 ns · 0B · 0a | 10.4× | 86.22 ns · 8B · 1a | 12.41 ns · 0B · 0a | 22.57 µs · 90592B · 61a | 1.134 µs · 160B · 0a | 4.27 µs · 368B · 20a | 6.07 µs · 2448B · 88a | — | 6.286 µs · 944B · 81a |
| mandelbrot | 227.2 µs · 0B · 0a | 190.2 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.2× | — | 6.325 µs · 0B · 0a | 961.9 µs · 292345B · 25008a | 474.7 µs · 169408B · 661a | 7.86 ms · 5558649B · 104191a | 1.498 ms · 324978B · 23643a | — | 1.565 ms · 365402B · 22513a |
| map-churn | 2.44 ms · 786608B · 49a | 2.441 ms · 786608B · 49a | 632.8 µs · 786608B · 49a | 3.86× | — | 684.2 µs · 19024B · 5a | — | 11.42 ms · 7213801B · 6563a | 15.91 ms · 2369296B · 176707a | — | — | 54.99 ms · 24395160B · 725811a |
| map-iter | 3.06 ms · 249040B · 24645a | 3.045 ms · 249040B · 24645a | 3.018 ms · 249040B · 24645a | 1.01× | — | 534.5 µs · 19024B · 5a | — | 12.37 ms · 6177877B · 26325a | 22.06 ms · 13957112B · 201529a | — | — | 6.109 ms · 972939B · 93724a |
| map-ops | 60.34 µs · 12976B · 4a | 60.49 µs · 12976B · 4a | 11.11 µs · 12976B · 4a | 5.43× | — | 10.74 µs · 4904B · 3a | — | 272 µs · 114328B · 198a | 381.6 µs · 66728B · 4078a | — | — | 1.161 ms · 501523B · 15813a |
| map-string | 6.539 ms · 174184B · 9244a | 6.52 ms · 174184B · 9244a | 2.094 ms · 708688B · 12379a | 3.12× | — | 1.112 ms · 52632B · 2112a | 8.285 ms · 1463606B · 126292a | 9.443 ms · 967168B · 9917a | 16.47 ms · 590602B · 59508a | 8.85 ms · 1037317B · 80210a | — | 9.458 ms · 1281202B · 94103a |
| mat-mul | 311 µs · 6216B · 6a | 310.3 µs · 6216B · 6a | 8.413 µs · 6216B · 6a | 37× | — | 5.29 µs · 6144B · 3a | 1.372 ms · 431714B · 34871a | 651.3 µs · 143168B · 478a | 1.192 ms · 61304B · 537a | 1.468 ms · 90713B · 9350a | — | 919.2 µs · 36615B · 6036a |
| n-body | 501.8 µs · 504B · 14a | 414.1 µs · 504B · 14a | 18.77 µs · 504B · 14a | 26.7× | — | 7.359 µs · 0B · 0a | 1.517 ms · 386897B · 35892a | 1.198 ms · 258913B · 2002a | 3.416 ms · 658436B · 81545a | 2.463 ms · 382714B · 34975a | — | 1.777 ms · 445469B · 20669a |
| n-queens | 278.9 µs · 120B · 6a | 279.4 µs · 120B · 6a | 31.76 µs · 120B · 6a | 8.78× | — | 6.022 µs · 0B · 0a | 965.2 µs · 234864B · 17784a | 563.5 µs · 14423B · 63a | 1.106 ms · 7424B · 35a | 1.422 ms · 410346B · 5147a | — | 2.014 ms · 766006B · 33371a |
| naive-checksum | 188.7 µs · 0B · 0a | 107.5 µs · 0B · 0a | 8.713 µs · 0B · 0a | 21.7× | — | 2.758 µs · 0B · 0a | 617.2 µs · 235753B · 18206a | 468.9 µs · 174768B · 682a | 899.3 µs · 155641B · 19402a | 782.2 µs · 163817B · 20409a | — | 310.8 µs · 8977B · 2071a |
| permutation-flips | 104.6 µs · 7680B · 128a | 104.3 µs · 7680B · 128a | 16.96 µs · 7680B · 128a | 6.17× | — | 1.89 ns · 0B · 0a | 552.4 µs · 292857B · 9856a | 231.9 µs · 78808B · 451a | 528.8 µs · 122504B · 765a | 494.2 µs · 111976B · 2368a | — | 1.048 µs · 528B · 13a |
| recursive-fib-20 | 576.8 µs · 0B · 0a | 580.8 µs · 0B · 0a | 47.15 µs · 0B · 0a | 12.2× | 42.76 µs · 8B · 1a | 21.61 µs · 0B · 0a | 1.957 ms · 319345B · 28655a | 2.159 ms · 704B · 2a | 2.984 ms · 4680B · 39a | 11.05 ms · 9807911B · 109494a | — | 11.3 ms · 8302716B · 192848a |
| recursive-fib-35 | 782.2 ms · 0B · 0a | 789.6 ms · 0B · 0a | 63.92 ms · 0B · 0a | 12.2× | 58.2 ms · 8B · 1a | 29.21 ms · 0B · 0a | 2.66 s · 312797344B · 39088167a | 3.012 s · 971008B · 3793a | 4.057 s · 375360B · 46373a | 15.41 s · 13378015744B · 149349980a | — | — |
| sieve | 15.19 µs · 1048B · 2a | 15.34 µs · 1048B · 2a | 939.7 ns · 1048B · 2a | 16.2× | 1.031 µs · 8B · 1a | 372.1 ns · 0B · 0a | 140.6 µs · 122505B · 1611a | 50.31 µs · 18416B · 44a | 83.95 µs · 1872B · 25a | 76.86 µs · 5704B · 30a | — | 81.97 µs · 4368B · 795a |
| sort-stress | 390.8 µs · 5136B · 512a | 371 µs · 5136B · 512a | 12.75 µs · 5136B · 512a | 30.7× | — | 5.287 µs · 1024B · 2a | 1.307 ms · 270946B · 19965a | 843.2 µs · 36568B · 365a | 1.833 ms · 49104B · 3621a | 1.789 ms · 23448B · 2034a | — | 923.8 µs · 17473B · 1708a |
| spectral-norm | 429.8 µs · 648B · 6a | 353.3 µs · 648B · 6a | 8.34 µs · 648B · 6a | 51.5× | — | 7.047 µs · 576B · 3a | 2.115 ms · 571371B · 54822a | 1.065 ms · 234784B · 925a | 2.513 ms · 275337B · 33729a | 4.689 ms · 2457134B · 52718a | — | 4.286 ms · 2447998B · 74233a |
| string-build | 613.5 µs · 85408B · 4107a | 605.4 µs · 85408B · 4107a | 475.4 µs · 85408B · 4107a | 1.29× | — | 339.9 µs · 855890B · 5001a | 2.325 ms · 2211274B · 36101a | 2.258 ms · 1078113B · 13859a | 3.104 ms · 1147384B · 26883a | 2.411 ms · 1326241B · 24469a | — | 3.05 ms · 2372773B · 41432a |
| string-compare | 1.004 ms · 21136B · 1284a | 1.001 ms · 21136B · 1284a | 219.7 µs · 21136B · 1284a | 4.57× | — | 65.84 µs · 9632B · 1585a | 1.691 ms · 296281B · 20528a | 1.134 ms · 59712B · 3431a | 2.331 ms · 50744B · 3848a | 1.852 ms · 209521B · 5520a | — | 2.401 ms · 503608B · 31846a |
| struct-tree-walk | 245.9 µs · 768B · 8a | 246.6 µs · 768B · 8a | 101.4 µs · 768B · 8a | 2.43× | — | 1.877 ns · 0B · 0a | 633.7 µs · 458379B · 5114a | 1.344 ms · 818512B · 11253a | 1.061 ms · 558960B · 6149a | 3.368 ms · 2570665B · 34797a | — | 1.243 µs · 600B · 17a |
| tail-ping-pong | 21.56 µs · 0B · 0a | 21.69 µs · 0B · 0a | 475.7 ns · 0B · 0a | 45.3× | — | 890.9 ns · 0B · 0a | 106.4 µs · 106112B · 2001a | 34.53 µs · 21856B · 85a | 112.1 µs · 13984B · 1726a | 118.8 µs · 14280B · 1731a | — | 562.2 µs · 348834B · 9016a |
| tail-sum | 21.79 µs · 0B · 0a | 21.67 µs · 0B · 0a | 670.3 ns · 0B · 0a | 32.5× | — | 302.5 ns · 0B · 0a | 106.4 µs · 106112B · 2001a | 35.44 µs · 21856B · 85a | 112.3 µs · 13984B · 1726a | 119.2 µs · 14280B · 1731a | — | 84.71 µs · 4608B · 1017a |
| typed-array-sum | 5.589 µs · 0B · 0a | 5.625 µs · 0B · 0a | 259.8 ns · 0B · 0a | 21.5× | 260.7 ns · 8B · 1a | 1.875 ns · 0B · 0a | 42.79 µs · 94208B · 513a | 8.067 µs · 4000B · 15a | 27.72 µs · 2080B · 238a | 17.37 µs · 2496B · 246a | — | — |
| xorshift-i64 | 110 µs · 18424B · 2046a | 108 µs · 18424B · 2046a | 1.287 µs · 18424B · 2046a | 85.5× | — | 356.1 ns · 0B · 0a | 101.9 µs · 107608B · 2188a | — | 1.013 ms · 447257B · 12735a | 424.7 µs · 199937B · 7772a | — | 101.9 µs · 13545B · 1317a |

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
