# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.231 µs · 0B · 0a | 8.212 µs · 0B · 0a | 5.306 µs · 0B · 0a | 1.55× | — | 2.21 µs · 1024B · 128a | 37.41 µs · 96289B · 388a | 17.52 µs · 14376B · 256a | 69.92 µs · 78016B · 770a | 14.51 µs · 5712B · 266a | — | 30.74 µs · 2308B · 276a |
| binary-trees | 1.639 ms · 768B · 8a | 1.64 ms · 768B · 8a | 557.7 µs · 768B · 8a | 2.94× | — | 293 µs · 201936B · 8414a | 3.799 ms · 1468184B · 62877a | 10.56 ms · 6995672B · 92703a | 10.36 ms · 5198741B · 69052a | 29.47 ms · 19457760B · 280715a | — | 29.41 ms · 15128182B · 446106a |
| branch-tree | 942.7 ns · 0B · 0a | 17.89 ns · 0B · 0a | 90.17 ns · 0B · 0a | 10.5× | 627.4 ns · 16B · 1a | 160.7 ns · 0B · 0a | 46.38 µs · 95384B · 660a | 15.19 µs · 2464B · 9a | 26.29 µs · 1992B · 196a | 23.9 µs · 2168B · 203a | — | 20.58 µs · 1640B · 219a |
| closure-counter | 5.185 µs · 64B · 2a | 5.212 µs · 64B · 2a | 909.3 ns · 64B · 2a | 5.7× | — | 40.1 ns · 0B · 0a | 41.82 µs · 92272B · 261a | 12.95 µs · 151B · 3a | 19 µs · 1264B · 13a | 79.5 µs · 58312B · 659a | — | 90.27 µs · 35629B · 922a |
| coroutine-gen | 57.88 µs · 128B · 2a | 58.1 µs · 128B · 2a | 58.03 µs · 128B · 2a | 0.997× | — | 41.76 µs · 208B · 7a | — | 324.9 µs · 149936B · 649a | 596.6 µs · 330650B · 6719a | 200.8 µs · 91800B · 3646a | — | — |
| fannkuch | 654.8 µs · 34608B · 1442a | 630.8 µs · 34608B · 1442a | 213.2 µs · 34608B · 1442a | 3.07× | — | 35.48 µs · 17280B · 720a | 2.003 ms · 456578B · 25621a | 1.534 ms · 443136B · 1460a | 19.54 ms · 14005350B · 164946a | 3.496 ms · 1367681B · 16944a | — | 4.764 ms · 2501445B · 88439a |
| fnv1a64 | 115 µs · 16400B · 2049a | 115.6 µs · 16400B · 2049a | 1.135 µs · 16400B · 2049a | 101× | — | 902.5 ns · 0B · 0a | 161.2 µs · 120808B · 3838a | — | 1.472 ms · 608249B · 18475a | 397 µs · 162921B · 7429a | — | 154.1 µs · 17282B · 2074a |
| host-call | 447.2 µs · 41752B · 3080a | 463.2 µs · 41752B · 3080a | 461.4 µs · 41752B · 3080a | 0.969× | — | 3.311 µs · 0B · 0a | 179.7 µs · 139264B · 3073a | 129 µs · 22536B · 1079a | 785.1 µs · 158048B · 14585a | 106.8 µs · 14920B · 1799a | — | 567 µs · 340640B · 9231a |
| i64-wide-fib | 26.69 ms · 2913456B · 364178a | 20.11 ms · 1942304B · 242785a | 681.8 µs · 16B · 1a | 39.2× | — | 240.3 µs · 0B · 0a | 23.43 µs · 90520B · 52a | — | 157.6 ms · 64193272B · 1942305a | 350.2 ms · 253472880B · 4248841a | — | 134.1 ms · 98686613B · 2138708a |
| indirect-recursive-fib | 973.6 µs · 0B · 0a | 981 µs · 0B · 0a | 60.49 µs · 0B · 0a | 16.1× | 100.4 µs · 8B · 1a | 35.08 µs · 0B · 0a | 2.065 ms · 319345B · 28655a | 1.966 ms · 704B · 2a | 2.463 ms · 4680B · 39a | 11.45 ms · 10158181B · 109494a | — | 24.33 ms · 13061320B · 394061a |
| iterative-fib | 885 ns · 0B · 0a | 880.5 ns · 0B · 0a | 82.15 ns · 0B · 0a | 10.8× | 86.41 ns · 8B · 1a | 11.89 ns · 0B · 0a | 23.99 µs · 90592B · 61a | 1.166 µs · 159B · 0a | 4.261 µs · 368B · 20a | 6.135 µs · 2448B · 88a | — | 6.212 µs · 944B · 81a |
| mandelbrot | 228.5 µs · 0B · 0a | 190.3 µs · 0B · 0a | 11.28 µs · 0B · 0a | 20.3× | — | 6.324 µs · 0B · 0a | 966.3 µs · 292346B · 25008a | 494.4 µs · 169408B · 661a | 8.13 ms · 5558646B · 104191a | 1.514 ms · 324978B · 23643a | — | 1.525 ms · 365403B · 22513a |
| map-churn | 2.464 ms · 786608B · 49a | 2.464 ms · 786608B · 49a | 661.3 µs · 786608B · 49a | 3.73× | — | 686.1 µs · 19024B · 5a | — | 11.59 ms · 7213821B · 6563a | 15.88 ms · 2369296B · 176707a | — | — | 51.55 ms · 24395133B · 725811a |
| map-iter | 3.073 ms · 249040B · 24645a | 3.071 ms · 249040B · 24645a | 3.011 ms · 249040B · 24645a | 1.02× | — | 533.9 µs · 19024B · 5a | — | 12.79 ms · 6177875B · 26325a | 22.94 ms · 13957104B · 201529a | — | — | 5.938 ms · 972943B · 93724a |
| map-ops | 61.11 µs · 12976B · 4a | 60.8 µs · 12976B · 4a | 11.67 µs · 12976B · 4a | 5.24× | — | 10.94 µs · 4904B · 3a | — | 282.8 µs · 114328B · 198a | 386.7 µs · 66728B · 4078a | — | — | 1.132 ms · 501516B · 15813a |
| map-string | 6.53 ms · 174184B · 9244a | 6.53 ms · 174184B · 9244a | 2.093 ms · 698104B · 14067a | 3.12× | — | 1.114 ms · 52632B · 2112a | 8.337 ms · 1463602B · 126292a | 9.51 ms · 967133B · 9917a | 16.02 ms · 590603B · 59508a | 8.886 ms · 1037333B · 80210a | — | 9.335 ms · 1281245B · 94104a |
| mat-mul | 311.7 µs · 6216B · 6a | 325.9 µs · 6216B · 6a | 8.618 µs · 6216B · 6a | 36.2× | — | 5.59 µs · 6144B · 3a | 1.375 ms · 431714B · 34871a | 693.1 µs · 143168B · 478a | 1.211 ms · 61304B · 537a | 1.47 ms · 90712B · 9350a | — | 922.5 µs · 36613B · 6036a |
| n-body | 497.6 µs · 504B · 14a | 412.6 µs · 504B · 14a | 18.9 µs · 504B · 14a | 26.3× | — | 7.346 µs · 0B · 0a | 1.496 ms · 386897B · 35892a | 1.225 ms · 258913B · 2002a | 3.274 ms · 658435B · 81545a | 2.42 ms · 382714B · 34975a | — | 1.753 ms · 445470B · 20669a |
| n-queens | 279.5 µs · 120B · 6a | 278.6 µs · 120B · 6a | 31.67 µs · 120B · 6a | 8.82× | — | 6.012 µs · 0B · 0a | 950.5 µs · 234865B · 17784a | 568.2 µs · 14423B · 63a | 1.092 ms · 7424B · 35a | 1.447 ms · 410345B · 5147a | — | 2.023 ms · 766004B · 33371a |
| naive-checksum | 187.7 µs · 0B · 0a | 107.7 µs · 0B · 0a | 8.679 µs · 0B · 0a | 21.6× | — | 2.758 µs · 0B · 0a | 618.8 µs · 235753B · 18206a | 478.3 µs · 174768B · 682a | 908.8 µs · 155640B · 19402a | 793.4 µs · 163816B · 20409a | — | 311.3 µs · 8977B · 2071a |
| permutation-flips | 103.5 µs · 7680B · 128a | 103.4 µs · 7680B · 128a | 17.09 µs · 7680B · 128a | 6.06× | — | 1.876 ns · 0B · 0a | 564.1 µs · 292858B · 9856a | 236.5 µs · 78808B · 451a | 529.2 µs · 122504B · 765a | 495.7 µs · 111976B · 2368a | — | 1.031 µs · 528B · 13a |
| recursive-fib-20 | 581.5 µs · 0B · 0a | 582.5 µs · 0B · 0a | 47.19 µs · 0B · 0a | 12.3× | 42.73 µs · 8B · 1a | 21.4 µs · 0B · 0a | 1.947 ms · 319345B · 28655a | 2.178 ms · 704B · 2a | 2.971 ms · 4680B · 39a | 11.55 ms · 9807909B · 109494a | — | 10.85 ms · 8302696B · 192848a |
| recursive-fib-35 | 793.8 ms · 0B · 0a | 809.1 ms · 0B · 0a | 63.92 ms · 0B · 0a | 12.4× | 58.21 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.564 s · 312797376B · 39088168a | 2.997 s · 971008B · 3793a | 4.041 s · 375360B · 46373a | 15.65 s · 13378020368B · 149349989a | — | — |
| sieve | 15.33 µs · 1048B · 2a | 15.27 µs · 1048B · 2a | 917.3 ns · 1048B · 2a | 16.7× | 1.03 µs · 8B · 1a | 350.8 ns · 0B · 0a | 137.8 µs · 122504B · 1611a | 50.94 µs · 18416B · 44a | 83.72 µs · 1872B · 25a | 77.46 µs · 5704B · 30a | — | 81 µs · 4368B · 795a |
| sort-stress | 386.4 µs · 5136B · 512a | 368.9 µs · 5136B · 512a | 12.75 µs · 5136B · 512a | 30.3× | — | 5.811 µs · 1024B · 2a | 1.273 ms · 270945B · 19965a | 843.8 µs · 36567B · 365a | 1.795 ms · 49104B · 3621a | 1.787 ms · 23448B · 2034a | — | 922.4 µs · 17473B · 1708a |
| spectral-norm | 432.3 µs · 648B · 6a | 344.5 µs · 648B · 6a | 8.285 µs · 648B · 6a | 52.2× | — | 7.034 µs · 576B · 3a | 2.039 ms · 571370B · 54822a | 1.08 ms · 234784B · 925a | 2.464 ms · 275337B · 33729a | 4.806 ms · 2457138B · 52718a | — | 4.246 ms · 2448016B · 74233a |
| string-build | 614.4 µs · 85408B · 4107a | 602.3 µs · 85408B · 4107a | 550.5 µs · 85408B · 4107a | 1.12× | — | 368.3 µs · 855891B · 5001a | 2.408 ms · 2211275B · 36101a | 2.332 ms · 1078111B · 13859a | 3.141 ms · 1147382B · 26883a | 2.454 ms · 1326242B · 24469a | — | 3.142 ms · 2372797B · 41432a |
| string-compare | 992.1 µs · 21136B · 1284a | 992.9 µs · 21136B · 1284a | 218 µs · 21136B · 1284a | 4.55× | — | 63.05 µs · 9632B · 1585a | 1.67 ms · 296281B · 20528a | 1.134 ms · 59712B · 3431a | 2.33 ms · 50744B · 3848a | 1.849 ms · 209522B · 5520a | — | 2.399 ms · 503609B · 31846a |
| struct-tree-walk | 247.1 µs · 768B · 8a | 246.4 µs · 768B · 8a | 101.4 µs · 768B · 8a | 2.44× | — | 1.876 ns · 0B · 0a | 647 µs · 458378B · 5114a | 1.354 ms · 818512B · 11253a | 1.076 ms · 558960B · 6149a | 3.499 ms · 2570666B · 34797a | — | 1.196 µs · 600B · 17a |
| tail-ping-pong | 21.71 µs · 0B · 0a | 21.71 µs · 0B · 0a | 473.5 ns · 0B · 0a | 45.9× | — | 891.2 ns · 0B · 0a | 107.9 µs · 106112B · 2001a | 36.41 µs · 21855B · 85a | 110.8 µs · 13984B · 1726a | 116.7 µs · 14280B · 1731a | — | 561.4 µs · 348834B · 9016a |
| tail-sum | 21.58 µs · 0B · 0a | 21.72 µs · 0B · 0a | 667.9 ns · 0B · 0a | 32.3× | — | 300.8 ns · 0B · 0a | 108.7 µs · 106112B · 2001a | 36.1 µs · 21856B · 85a | 111.2 µs · 13984B · 1726a | 116.8 µs · 14280B · 1731a | — | 84.36 µs · 4608B · 1017a |
| typed-array-sum | 5.65 µs · 0B · 0a | 5.667 µs · 0B · 0a | 264.3 ns · 0B · 0a | 21.4× | 265.4 ns · 8B · 1a | 1.898 ns · 0B · 0a | 45.37 µs · 94208B · 513a | 8.384 µs · 4000B · 15a | 27.18 µs · 2080B · 238a | 17.46 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.3 µs · 18424B · 2046a | 105.5 µs · 18424B · 2046a | 1.315 µs · 18424B · 2046a | 80.9× | — | 361.7 ns · 0B · 0a | 103.3 µs · 107608B · 2188a | — | 989.7 µs · 447254B · 12736a | 428.1 µs · 199938B · 7772a | — | 101.7 µs · 13545B · 1317a |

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
