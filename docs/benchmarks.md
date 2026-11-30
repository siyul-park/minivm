# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.224 µs · 0B · 0a | 8.196 µs · 0B · 0a | 5.333 µs · 0B · 0a | 1.54× | — | 2.275 µs · 1024B · 128a | 35.69 µs · 96289B · 388a | 16.97 µs · 14376B · 256a | 67.71 µs · 78016B · 770a | 14.29 µs · 5712B · 266a | — | 31.11 µs · 2308B · 276a |
| binary-trees | 1.692 ms · 768B · 8a | 1.699 ms · 768B · 8a | 616.5 µs · 768B · 8a | 2.74× | — | 289.5 µs · 201936B · 8414a | 3.859 ms · 1468184B · 62877a | 10.31 ms · 6995671B · 92703a | 8.795 ms · 5198694B · 69052a | 26.74 ms · 19457600B · 280714a | — | 30.5 ms · 15128174B · 446106a |
| branch-tree | 978.9 ns · 0B · 0a | 19.52 ns · 0B · 0a | 91.35 ns · 0B · 0a | 10.7× | 625.8 ns · 16B · 1a | 160.5 ns · 0B · 0a | 53.58 µs · 95385B · 660a | 16 µs · 2464B · 9a | 27.35 µs · 1992B · 196a | 24.88 µs · 2168B · 203a | — | 20.6 µs · 1640B · 219a |
| checked-sum | 5.08 ms · 0B · 0a | 4.702 ms · 0B · 0a | 239.5 µs · 0B · 0a | 21.2× | — | 87.97 µs · 0B · 0a | 15.82 ms · 4090059B · 499991a | — | 32.92 ms · 4780617B · 597520a | 18.43 ms · 3982820B · 497781a | — | 16.5 ms · 1601033B · 200022a |
| closure-counter | 5.15 µs · 64B · 2a | 5.168 µs · 64B · 2a | 898.6 ns · 64B · 2a | 5.73× | — | 40.54 ns · 0B · 0a | 41.87 µs · 92272B · 261a | 13.04 µs · 151B · 3a | 19.53 µs · 1264B · 13a | 79.33 µs · 58312B · 659a | — | 94.07 µs · 35629B · 922a |
| coroutine-gen | 58.02 µs · 128B · 2a | 58.19 µs · 128B · 2a | 57.97 µs · 128B · 2a | 1× | — | 42.97 µs · 208B · 7a | — | 329.7 µs · 149936B · 649a | 600.3 µs · 330649B · 6719a | 198 µs · 91800B · 3646a | — | — |
| fannkuch | 663.5 µs · 34608B · 1442a | 629.2 µs · 34608B · 1442a | 223.5 µs · 34608B · 1442a | 2.97× | — | 36.05 µs · 17280B · 720a | 2.047 ms · 456578B · 25621a | 1.53 ms · 443136B · 1460a | 19.41 ms · 14005339B · 164946a | 3.386 ms · 1367677B · 16944a | — | 4.867 ms · 2501435B · 88439a |
| fnv1a64 | 117.2 µs · 16400B · 2049a | 118 µs · 16400B · 2049a | 1.145 µs · 16400B · 2049a | 102× | — | 902.5 ns · 0B · 0a | 164.1 µs · 120808B · 3838a | — | 1.468 ms · 608258B · 18475a | 393.3 µs · 162921B · 7429a | — | 157.2 µs · 17282B · 2074a |
| host-call | 467.6 µs · 41752B · 3080a | 486.3 µs · 41752B · 3080a | 497.5 µs · 41752B · 3080a | 0.94× | — | 3.313 µs · 0B · 0a | 179.7 µs · 139264B · 3073a | 135.4 µs · 22536B · 1079a | 790.9 µs · 158048B · 14585a | 107.1 µs · 14920B · 1799a | — | 595.5 µs · 340638B · 9231a |
| i64-wide-fib | 27.19 ms · 2913456B · 364178a | 20.33 ms · 1942304B · 242785a | 681 µs · 16B · 1a | 39.9× | — | 239.2 µs · 0B · 0a | 22.97 µs · 90520B · 52a | — | 159.5 ms · 64193496B · 1942307a | 340.4 ms · 253473104B · 4248843a | — | 132.9 ms · 98686618B · 2138708a |
| indirect-recursive-fib | 972.6 µs · 0B · 0a | 972.4 µs · 0B · 0a | 60.48 µs · 0B · 0a | 16.1× | 99.14 µs · 8B · 1a | 34.99 µs · 0B · 0a | 2.134 ms · 319345B · 28655a | 1.946 ms · 704B · 2a | 2.58 ms · 4680B · 39a | 11.28 ms · 10158186B · 109494a | — | 25.15 ms · 13061309B · 394061a |
| iterative-fib | 884.8 ns · 0B · 0a | 879.4 ns · 0B · 0a | 80.87 ns · 0B · 0a | 10.9× | 86.23 ns · 8B · 1a | 12.42 ns · 0B · 0a | 23.45 µs · 90592B · 61a | 1.141 µs · 160B · 0a | 4.31 µs · 368B · 20a | 6.165 µs · 2448B · 88a | — | 6.169 µs · 944B · 81a |
| mandelbrot | 228.5 µs · 0B · 0a | 190.8 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.3× | — | 6.324 µs · 0B · 0a | 961 µs · 292345B · 25008a | 476.5 µs · 169408B · 661a | 7.972 ms · 5558653B · 104191a | 1.507 ms · 324978B · 23643a | — | 1.534 ms · 365396B · 22513a |
| map-churn | 2.42 ms · 786608B · 49a | 2.413 ms · 786608B · 49a | 631.9 µs · 786608B · 49a | 3.83× | — | 684.1 µs · 19024B · 5a | — | 11.48 ms · 7213821B · 6563a | 15.92 ms · 2369301B · 176707a | — | — | 54.28 ms · 24395109B · 725811a |
| map-iter | 3.037 ms · 249040B · 24645a | 3.038 ms · 249040B · 24645a | 2.988 ms · 249040B · 24645a | 1.02× | — | 535.8 µs · 19024B · 5a | — | 12.47 ms · 6177859B · 26325a | 22.94 ms · 13957129B · 201529a | — | — | 6.098 ms · 972952B · 93724a |
| map-ops | 60.38 µs · 12976B · 4a | 60.47 µs · 12976B · 4a | 11.11 µs · 12976B · 4a | 5.43× | — | 10.76 µs · 4904B · 3a | — | 272.3 µs · 114328B · 198a | 386.3 µs · 66728B · 4078a | — | — | 1.197 ms · 501520B · 15813a |
| map-string | 6.543 ms · 174184B · 9244a | 6.514 ms · 174184B · 9244a | 2.099 ms · 635544B · 13153a | 3.12× | — | 1.112 ms · 52632B · 2112a | 8.362 ms · 1463603B · 126292a | 9.437 ms · 967160B · 9917a | 16.39 ms · 590609B · 59508a | 8.842 ms · 1037340B · 80210a | — | 9.455 ms · 1281207B · 94103a |
| mat-mul | 311.1 µs · 6216B · 6a | 309.6 µs · 6216B · 6a | 8.387 µs · 6216B · 6a | 37.1× | — | 5.296 µs · 6144B · 3a | 1.381 ms · 431714B · 34871a | 651.2 µs · 143168B · 478a | 1.216 ms · 61304B · 537a | 1.465 ms · 90712B · 9350a | — | 930.6 µs · 36615B · 6036a |
| n-body | 497.8 µs · 504B · 14a | 414 µs · 504B · 14a | 18.71 µs · 504B · 14a | 26.6× | — | 7.361 µs · 0B · 0a | 1.522 ms · 386898B · 35892a | 1.205 ms · 258913B · 2002a | 3.42 ms · 658435B · 81545a | 2.46 ms · 382714B · 34975a | — | 1.756 ms · 445467B · 20669a |
| n-queens | 274.1 µs · 120B · 6a | 315.8 µs · 120B · 6a | 31.63 µs · 120B · 6a | 8.66× | — | 6.013 µs · 0B · 0a | 959.3 µs · 234865B · 17784a | 567.7 µs · 14423B · 63a | 1.106 ms · 7424B · 35a | 1.43 ms · 410345B · 5147a | — | 2.022 ms · 766007B · 33371a |
| naive-checksum | 188.7 µs · 0B · 0a | 107.7 µs · 0B · 0a | 8.723 µs · 0B · 0a | 21.6× | — | 2.762 µs · 0B · 0a | 621.7 µs · 235753B · 18206a | 467.2 µs · 174768B · 682a | 906.1 µs · 155640B · 19402a | 806.3 µs · 163817B · 20409a | — | 312.8 µs · 8977B · 2071a |
| permutation-flips | 104.8 µs · 7680B · 128a | 104.7 µs · 7680B · 128a | 17.05 µs · 7680B · 128a | 6.15× | — | 1.876 ns · 0B · 0a | 558.3 µs · 292857B · 9856a | 231.5 µs · 78808B · 451a | 525.3 µs · 122504B · 765a | 491.7 µs · 111976B · 2368a | — | 1.044 µs · 528B · 13a |
| recursive-fib-20 | 576.6 µs · 0B · 0a | 583.8 µs · 0B · 0a | 47.45 µs · 0B · 0a | 12.2× | 42.73 µs · 8B · 1a | 21.5 µs · 0B · 0a | 1.976 ms · 319346B · 28655a | 2.22 ms · 704B · 2a | 2.989 ms · 4680B · 39a | 11.37 ms · 9807915B · 109494a | — | 11.56 ms · 8302705B · 192848a |
| recursive-fib-35 | 782.6 ms · 0B · 0a | 792 ms · 0B · 0a | 64.01 ms · 0B · 0a | 12.2× | 58.2 ms · 8B · 1a | 29.18 ms · 0B · 0a | 2.647 s · 312797648B · 39088169a | 2.953 s · 971008B · 3793a | 4.074 s · 375360B · 46373a | 15.46 s · 13378019296B · 149349978a | — | — |
| sieve | 14.99 µs · 1048B · 2a | 15.07 µs · 1048B · 2a | 909.5 ns · 1048B · 2a | 16.5× | 1.038 µs · 8B · 1a | 371.8 ns · 0B · 0a | 137 µs · 122504B · 1611a | 50.13 µs · 18416B · 44a | 84.53 µs · 1872B · 25a | 76.39 µs · 5704B · 30a | — | 81.94 µs · 4368B · 795a |
| sort-stress | 389.8 µs · 5136B · 512a | 373 µs · 5136B · 512a | 12.83 µs · 5136B · 512a | 30.4× | — | 5.34 µs · 1024B · 2a | 1.307 ms · 270945B · 19965a | 842.8 µs · 36568B · 365a | 1.801 ms · 49104B · 3621a | 1.781 ms · 23448B · 2034a | — | 918.7 µs · 17474B · 1708a |
| spectral-norm | 425.5 µs · 648B · 6a | 341.9 µs · 648B · 6a | 8.441 µs · 648B · 6a | 50.4× | — | 7.073 µs · 576B · 3a | 2.065 ms · 571370B · 54822a | 1.075 ms · 234784B · 925a | 2.517 ms · 275338B · 33729a | 4.671 ms · 2457137B · 52718a | — | 4.291 ms · 2448010B · 74233a |
| string-build | 614.5 µs · 85408B · 4107a | 612.7 µs · 85408B · 4107a | 475.5 µs · 85408B · 4107a | 1.29× | — | 354.8 µs · 855890B · 5001a | 2.404 ms · 2211270B · 36101a | 2.314 ms · 1078111B · 13859a | 3.12 ms · 1147381B · 26883a | 2.479 ms · 1326243B · 24469a | — | 3.11 ms · 2372792B · 41432a |
| string-compare | 1.01 ms · 21136B · 1284a | 1.001 ms · 21136B · 1284a | 220.9 µs · 21136B · 1284a | 4.57× | — | 65.15 µs · 9632B · 1585a | 1.69 ms · 296281B · 20528a | 1.13 ms · 59712B · 3431a | 2.331 ms · 50744B · 3848a | 1.816 ms · 209521B · 5520a | — | 2.39 ms · 503616B · 31846a |
| struct-tree-walk | 257.6 µs · 768B · 8a | 257.6 µs · 768B · 8a | 110.6 µs · 768B · 8a | 2.33× | — | 1.877 ns · 0B · 0a | 643.6 µs · 458378B · 5114a | 1.336 ms · 818512B · 11253a | 1.077 ms · 558960B · 6149a | 3.425 ms · 2570668B · 34797a | — | 1.218 µs · 600B · 17a |
| tail-ping-pong | 21.73 µs · 0B · 0a | 21.72 µs · 0B · 0a | 479.8 ns · 0B · 0a | 45.3× | — | 890.9 ns · 0B · 0a | 107.1 µs · 106112B · 2001a | 35.25 µs · 21855B · 85a | 114.4 µs · 13984B · 1726a | 117 µs · 14280B · 1731a | — | 560.3 µs · 348833B · 9016a |
| tail-sum | 21.72 µs · 0B · 0a | 21.71 µs · 0B · 0a | 676.8 ns · 0B · 0a | 32.1× | — | 302.6 ns · 0B · 0a | 108.3 µs · 106112B · 2001a | 35.43 µs · 21855B · 85a | 114.4 µs · 13984B · 1726a | 116.8 µs · 14280B · 1731a | — | 84.66 µs · 4608B · 1017a |
| typed-array-sum | 5.661 µs · 0B · 0a | 5.691 µs · 0B · 0a | 261.4 ns · 0B · 0a | 21.7× | 264.3 ns · 8B · 1a | 1.889 ns · 0B · 0a | 44.53 µs · 94208B · 513a | 8.205 µs · 4000B · 15a | 27.54 µs · 2080B · 238a | 17.48 µs · 2496B · 246a | — | — |
| xorshift-i64 | 109.1 µs · 18424B · 2046a | 106.7 µs · 18424B · 2046a | 1.338 µs · 18424B · 2046a | 81.5× | — | 356.3 ns · 0B · 0a | 102.8 µs · 107608B · 2188a | — | 995 µs · 447257B · 12736a | 424.7 µs · 199937B · 7772a | — | 101.9 µs · 13545B · 1317a |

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
