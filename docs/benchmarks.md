# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.223 µs · 0B · 0a | 8.226 µs · 0B · 0a | 5.346 µs · 0B · 0a | 1.54× | — | 2.256 µs · 1024B · 128a | 36.22 µs · 96289B · 388a | 16.71 µs · 14376B · 256a | 68.65 µs · 78016B · 770a | 14.29 µs · 5712B · 266a | — | 30.94 µs · 2308B · 276a |
| binary-trees | 1.697 ms · 768B · 8a | 1.699 ms · 768B · 8a | 612.5 µs · 768B · 8a | 2.77× | — | 288.5 µs · 201936B · 8414a | 3.933 ms · 1468185B · 62877a | 11.11 ms · 6995694B · 92703a | 10.67 ms · 5198736B · 69052a | 28.47 ms · 19457700B · 280715a | — | 29.55 ms · 15128181B · 446106a |
| branch-tree | 951.6 ns · 0B · 0a | 18.4 ns · 0B · 0a | 94.56 ns · 0B · 0a | 10.1× | 625.6 ns · 16B · 1a | 160.5 ns · 0B · 0a | 45.39 µs · 95384B · 660a | 15.16 µs · 2464B · 9a | 26.95 µs · 1992B · 196a | 24.65 µs · 2168B · 203a | — | 20.86 µs · 1640B · 219a |
| closure-counter | 5.157 µs · 64B · 2a | 5.181 µs · 64B · 2a | 917.4 ns · 64B · 2a | 5.62× | — | 40.14 ns · 0B · 0a | 40.02 µs · 92272B · 261a | 13.16 µs · 151B · 3a | 19.35 µs · 1264B · 13a | 77.45 µs · 58312B · 659a | — | 91.41 µs · 35629B · 922a |
| coroutine-gen | 57.75 µs · 128B · 2a | 58 µs · 128B · 2a | 58.06 µs · 128B · 2a | 0.995× | — | 42.52 µs · 208B · 7a | — | 329.4 µs · 149936B · 649a | 597.2 µs · 330649B · 6719a | 200.8 µs · 91800B · 3646a | — | — |
| fannkuch | 659.5 µs · 34608B · 1442a | 636.7 µs · 34608B · 1442a | 218.8 µs · 34608B · 1442a | 3.01× | — | 35.68 µs · 17280B · 720a | 2.023 ms · 456578B · 25621a | 1.527 ms · 443136B · 1460a | 19.01 ms · 14005352B · 164946a | 3.379 ms · 1367677B · 16944a | — | 4.816 ms · 2501437B · 88439a |
| fnv1a64 | 117.4 µs · 16400B · 2049a | 117 µs · 16400B · 2049a | 1.157 µs · 16400B · 2049a | 101× | — | 903.2 ns · 0B · 0a | 160.2 µs · 120808B · 3838a | — | 1.476 ms · 608259B · 18475a | 386 µs · 162921B · 7429a | — | 153.4 µs · 17282B · 2074a |
| host-call | 460.9 µs · 41752B · 3080a | 479.2 µs · 41752B · 3080a | 469.9 µs · 41752B · 3080a | 0.981× | — | 3.311 µs · 0B · 0a | 180.8 µs · 139264B · 3073a | 130.9 µs · 22536B · 1079a | 810.2 µs · 158048B · 14585a | 106.3 µs · 14920B · 1799a | — | 596.6 µs · 340635B · 9231a |
| i64-wide-fib | 27.26 ms · 2913440B · 364178a | 20.47 ms · 1942304B · 242785a | 680.8 µs · 16B · 1a | 40× | — | 238.9 µs · 0B · 0a | 23.98 µs · 90520B · 52a | — | 159.8 ms · 64193320B · 1942306a | 342.8 ms · 253473056B · 4248843a | — | 131 ms · 98686640B · 2138708a |
| indirect-recursive-fib | 975.3 µs · 0B · 0a | 974.4 µs · 0B · 0a | 60.48 µs · 0B · 0a | 16.1× | 99.22 µs · 8B · 1a | 35.19 µs · 0B · 0a | 2.1 ms · 319345B · 28655a | 1.936 ms · 704B · 2a | 2.575 ms · 4680B · 39a | 11.08 ms · 10158199B · 109494a | — | 26.03 ms · 13061321B · 394061a |
| iterative-fib | 888.5 ns · 0B · 0a | 875.2 ns · 0B · 0a | 80.78 ns · 0B · 0a | 11× | 85.49 ns · 8B · 1a | 11.9 ns · 0B · 0a | 23.59 µs · 90592B · 61a | 1.156 µs · 160B · 0a | 4.268 µs · 368B · 20a | 6.084 µs · 2448B · 88a | — | 6.238 µs · 944B · 81a |
| mandelbrot | 229.8 µs · 0B · 0a | 191 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.4× | — | 6.368 µs · 0B · 0a | 971.3 µs · 292346B · 25008a | 486.6 µs · 169408B · 661a | 8.151 ms · 5558645B · 104191a | 1.5 ms · 324978B · 23643a | — | 1.538 ms · 365400B · 22513a |
| map-churn | 2.509 ms · 786608B · 49a | 2.495 ms · 786608B · 49a | 688.1 µs · 786608B · 49a | 3.65× | — | 687.2 µs · 19024B · 5a | — | 11.67 ms · 7213799B · 6563a | 16.12 ms · 2369299B · 176707a | — | — | 53.94 ms · 24395117B · 725811a |
| map-iter | 3.034 ms · 249040B · 24645a | 3.023 ms · 249040B · 24645a | 2.951 ms · 249040B · 24645a | 1.03× | — | 536.2 µs · 19024B · 5a | — | 12.58 ms · 6177882B · 26325a | 22.24 ms · 13957128B · 201529a | — | — | 6.111 ms · 972933B · 93724a |
| map-ops | 62 µs · 12976B · 4a | 61.79 µs · 12976B · 4a | 11.52 µs · 12976B · 4a | 5.38× | — | 11.04 µs · 4904B · 3a | — | 278.1 µs · 114328B · 198a | 385.2 µs · 66728B · 4078a | — | — | 1.177 ms · 501522B · 15813a |
| map-string | 6.559 ms · 174184B · 9244a | 6.579 ms · 174184B · 9244a | 2.095 ms · 748960B · 14300a | 3.13× | — | 1.116 ms · 52632B · 2112a | 8.366 ms · 1463604B · 126292a | 9.624 ms · 967136B · 9917a | 16.06 ms · 590597B · 59508a | 8.862 ms · 1037343B · 80210a | — | 9.396 ms · 1281224B · 94104a |
| mat-mul | 311.1 µs · 6216B · 6a | 311.7 µs · 6216B · 6a | 8.526 µs · 6216B · 6a | 36.5× | — | 5.627 µs · 6144B · 3a | 1.367 ms · 431715B · 34871a | 663.7 µs · 143168B · 478a | 1.205 ms · 61304B · 537a | 1.472 ms · 90712B · 9350a | — | 921.7 µs · 36613B · 6036a |
| n-body | 497.9 µs · 504B · 14a | 417.3 µs · 504B · 14a | 18.77 µs · 504B · 14a | 26.5× | — | 7.347 µs · 0B · 0a | 1.507 ms · 386898B · 35892a | 1.224 ms · 258913B · 2002a | 3.412 ms · 658436B · 81545a | 2.455 ms · 382715B · 34975a | — | 1.788 ms · 445472B · 20669a |
| n-queens | 276.3 µs · 120B · 6a | 276.4 µs · 120B · 6a | 31.7 µs · 120B · 6a | 8.72× | — | 5.992 µs · 0B · 0a | 962 µs · 234865B · 17784a | 566.4 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.434 ms · 410345B · 5147a | — | 2.029 ms · 766006B · 33371a |
| naive-checksum | 188.5 µs · 0B · 0a | 107.8 µs · 0B · 0a | 8.74 µs · 0B · 0a | 21.6× | — | 2.759 µs · 0B · 0a | 617.2 µs · 235754B · 18206a | 495.9 µs · 174768B · 682a | 895.5 µs · 155640B · 19402a | 794.5 µs · 163817B · 20409a | — | 313.9 µs · 8977B · 2071a |
| permutation-flips | 104.8 µs · 7680B · 128a | 104 µs · 7680B · 128a | 17.07 µs · 7680B · 128a | 6.14× | — | 1.876 ns · 0B · 0a | 566.7 µs · 292857B · 9856a | 236 µs · 78808B · 451a | 531.2 µs · 122504B · 765a | 494.5 µs · 111976B · 2368a | — | 1.053 µs · 528B · 13a |
| recursive-fib-20 | 575 µs · 0B · 0a | 581.5 µs · 0B · 0a | 47.16 µs · 0B · 0a | 12.2× | 42.75 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.959 ms · 319346B · 28655a | 2.152 ms · 704B · 2a | 3.005 ms · 4680B · 39a | 11.19 ms · 9807918B · 109494a | — | 11.33 ms · 8302714B · 192848a |
| recursive-fib-35 | 787.4 ms · 0B · 0a | 788.8 ms · 0B · 0a | 64.08 ms · 0B · 0a | 12.3× | 58.2 ms · 8B · 1a | 29.12 ms · 0B · 0a | 2.633 s · 312797584B · 39088170a | 2.939 s · 971008B · 3793a | 4.086 s · 375376B · 46373a | 15.56 s · 13378023072B · 149350020a | — | — |
| sieve | 15.13 µs · 1048B · 2a | 15.06 µs · 1048B · 2a | 924.1 ns · 1048B · 2a | 16.4× | 1.035 µs · 8B · 1a | 353.2 ns · 0B · 0a | 137.7 µs · 122504B · 1611a | 49.92 µs · 18416B · 44a | 84.66 µs · 1872B · 25a | 76.49 µs · 5704B · 30a | — | 81.79 µs · 4368B · 795a |
| sort-stress | 388.9 µs · 5136B · 512a | 373.1 µs · 5136B · 512a | 12.78 µs · 5136B · 512a | 30.4× | — | 5.817 µs · 1024B · 2a | 1.306 ms · 270945B · 19965a | 848 µs · 36568B · 365a | 1.792 ms · 49104B · 3621a | 1.774 ms · 23448B · 2034a | — | 923 µs · 17473B · 1708a |
| spectral-norm | 428.4 µs · 648B · 6a | 343.1 µs · 648B · 6a | 8.682 µs · 648B · 6a | 49.3× | — | 7.04 µs · 576B · 3a | 2.092 ms · 571371B · 54822a | 1.069 ms · 234784B · 925a | 2.544 ms · 275337B · 33729a | 4.672 ms · 2457135B · 52718a | — | 4.317 ms · 2448017B · 74233a |
| string-build | 611.7 µs · 85408B · 4107a | 601 µs · 85408B · 4107a | 476.8 µs · 85408B · 4107a | 1.28× | — | 353.2 µs · 855888B · 5001a | 2.421 ms · 2211275B · 36101a | 2.293 ms · 1078109B · 13859a | 3.141 ms · 1147382B · 26883a | 2.444 ms · 1326243B · 24469a | — | 3.087 ms · 2372795B · 41432a |
| string-compare | 1.004 ms · 21136B · 1284a | 998.2 µs · 21136B · 1284a | 221.4 µs · 21136B · 1284a | 4.53× | — | 63.5 µs · 9632B · 1585a | 1.684 ms · 296281B · 20528a | 1.122 ms · 59711B · 3431a | 2.324 ms · 50744B · 3848a | 1.812 ms · 209521B · 5520a | — | 2.397 ms · 503610B · 31846a |
| struct-tree-walk | 257.8 µs · 768B · 8a | 257.1 µs · 768B · 8a | 110.9 µs · 768B · 8a | 2.33× | — | 1.876 ns · 0B · 0a | 657.5 µs · 458379B · 5114a | 1.356 ms · 818512B · 11253a | 1.072 ms · 558961B · 6149a | 3.415 ms · 2570663B · 34797a | — | 1.219 µs · 600B · 17a |
| tail-ping-pong | 21.7 µs · 0B · 0a | 21.72 µs · 0B · 0a | 471.1 ns · 0B · 0a | 46.1× | — | 891 ns · 0B · 0a | 107.5 µs · 106112B · 2001a | 35.22 µs · 21856B · 85a | 112.3 µs · 13984B · 1726a | 116.9 µs · 14280B · 1731a | — | 552.2 µs · 348834B · 9016a |
| tail-sum | 21.7 µs · 0B · 0a | 21.68 µs · 0B · 0a | 670 ns · 0B · 0a | 32.4× | — | 301.2 ns · 0B · 0a | 107.4 µs · 106112B · 2001a | 36.15 µs · 21856B · 85a | 111.5 µs · 13984B · 1726a | 116.8 µs · 14280B · 1731a | — | 84.67 µs · 4608B · 1017a |
| typed-array-sum | 5.546 µs · 0B · 0a | 5.598 µs · 0B · 0a | 265.6 ns · 0B · 0a | 20.9× | 265.1 ns · 8B · 1a | 1.898 ns · 0B · 0a | 44.72 µs · 94208B · 513a | 8.345 µs · 3999B · 15a | 27.21 µs · 2080B · 238a | 17.2 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.2 µs · 18424B · 2046a | 106.3 µs · 18424B · 2046a | 1.318 µs · 18424B · 2046a | 80.6× | — | 360.2 ns · 0B · 0a | 103.6 µs · 107608B · 2188a | — | 1.029 ms · 447252B · 12735a | 433.3 µs · 199937B · 7772a | — | 101.1 µs · 13545B · 1317a |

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
