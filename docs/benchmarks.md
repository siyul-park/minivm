# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.275 µs · 0B · 0a | 8.264 µs · 0B · 0a | 5.404 µs · 0B · 0a | 1.53× | — | 2.22 µs · 1024B · 128a | 43.6 µs · 96288B · 388a | 20.03 µs · 14376B · 256a | 69.6 µs · 78016B · 770a | 14.08 µs · 5712B · 266a | — | 31.1 µs · 2308B · 276a |
| any-add-fused | 6.196 ms · 0B · 0a | 6.151 ms · 0B · 0a | 434.9 µs · 0B · 0a | 14.2× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.49 ms · 1600923B · 200021a |
| any-add-split | 8.806 ms · 0B · 0a | 6.166 ms · 0B · 0a | 436.9 µs · 0B · 0a | 20.2× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.43 ms · 1600942B · 200021a |
| binary-trees | 1.733 ms · 768B · 8a | 1.734 ms · 768B · 8a | 616.9 µs · 768B · 8a | 2.81× | — | 286.6 µs · 201936B · 8414a | 3.876 ms · 1468183B · 62877a | 10.44 ms · 6995674B · 92703a | 8.874 ms · 5198701B · 69052a | 26.87 ms · 19457600B · 280714a | — | 27.99 ms · 15128176B · 446106a |
| branch-tree | 948.4 ns · 0B · 0a | 16.77 ns · 0B · 0a | 83.82 ns · 0B · 0a | 11.3× | 627.1 ns · 16B · 1a | 160.5 ns · 0B · 0a | 45.75 µs · 95385B · 660a | 15.27 µs · 2464B · 9a | 26.43 µs · 1992B · 196a | 23.8 µs · 2168B · 203a | — | 20.53 µs · 1640B · 219a |
| checked-sum | 5.08 ms · 0B · 0a | 4.713 ms · 0B · 0a | 238.8 µs · 0B · 0a | 21.3× | — | 87.94 µs · 0B · 0a | 15.02 ms · 4090056B · 499991a | — | 30.65 ms · 4780622B · 597520a | 17.26 ms · 3982816B · 497781a | — | 16.17 ms · 1601043B · 200022a |
| closure-counter | 5.18 µs · 64B · 2a | 5.19 µs · 64B · 2a | 924.2 ns · 64B · 2a | 5.6× | — | 40.12 ns · 0B · 0a | 41.17 µs · 92272B · 261a | 12.95 µs · 151B · 3a | 19.18 µs · 1264B · 13a | 80.61 µs · 58312B · 659a | — | 88.33 µs · 35629B · 922a |
| coroutine-gen | 57.67 µs · 128B · 2a | 57.78 µs · 128B · 2a | 57.59 µs · 128B · 2a | 1× | — | 41.72 µs · 208B · 7a | — | 334.2 µs · 149936B · 649a | 590.9 µs · 330650B · 6719a | 199.9 µs · 91800B · 3646a | — | — |
| fannkuch | 663.4 µs · 34608B · 1442a | 619.9 µs · 34608B · 1442a | 211.3 µs · 34608B · 1442a | 3.14× | — | 35.55 µs · 17280B · 720a | 1.967 ms · 456578B · 25621a | 1.565 ms · 443135B · 1460a | 19.35 ms · 14005355B · 164946a | 3.352 ms · 1367678B · 16944a | — | 4.68 ms · 2501432B · 88439a |
| fnv1a64 | 110.8 µs · 16400B · 2049a | 110.8 µs · 16400B · 2049a | 1.145 µs · 16400B · 2049a | 96.8× | — | 902.4 ns · 0B · 0a | 162.2 µs · 120808B · 3838a | — | 1.418 ms · 608262B · 18475a | 384.3 µs · 162921B · 7429a | — | 155.4 µs · 17282B · 2074a |
| host-call | 452.3 µs · 41752B · 3080a | 466.9 µs · 41752B · 3080a | 478.4 µs · 41752B · 3080a | 0.945× | — | 3.312 µs · 0B · 0a | 177.9 µs · 139264B · 3073a | 131.5 µs · 22536B · 1079a | 775.9 µs · 158048B · 14585a | 106 µs · 14920B · 1799a | — | 576.6 µs · 340637B · 9231a |
| i64-wide-fib | 26.15 ms · 2913456B · 364178a | 19.85 ms · 1942288B · 242785a | 679.9 µs · 16B · 1a | 38.5× | — | 243.5 µs · 0B · 0a | 24.15 µs · 90520B · 52a | — | 150.6 ms · 64193336B · 1942305a | 348.2 ms · 253473248B · 4248845a | — | 124.7 ms · 98686586B · 2138708a |
| indirect-recursive-fib | 973.6 µs · 0B · 0a | 971.7 µs · 0B · 0a | 60.46 µs · 0B · 0a | 16.1× | 98.92 µs · 8B · 1a | 34.81 µs · 0B · 0a | 2.05 ms · 319345B · 28655a | 1.946 ms · 704B · 2a | 2.543 ms · 4680B · 39a | 11.19 ms · 10158192B · 109494a | — | 24.18 ms · 13061308B · 394061a |
| iterative-fib | 884.5 ns · 0B · 0a | 881.8 ns · 0B · 0a | 82.85 ns · 0B · 0a | 10.7× | 85.64 ns · 8B · 1a | 11.91 ns · 0B · 0a | 23.96 µs · 90592B · 61a | 1.156 µs · 160B · 0a | 4.238 µs · 368B · 20a | 6.128 µs · 2448B · 88a | — | 6.191 µs · 944B · 81a |
| mandelbrot | 228.3 µs · 0B · 0a | 190.2 µs · 0B · 0a | 11.25 µs · 0B · 0a | 20.3× | — | 6.316 µs · 0B · 0a | 940.2 µs · 292345B · 25008a | 493.4 µs · 169408B · 661a | 8.081 ms · 5558662B · 104191a | 1.468 ms · 324978B · 23643a | — | 1.528 ms · 365399B · 22513a |
| map-churn | 2.453 ms · 786608B · 49a | 2.446 ms · 786608B · 49a | 648.7 µs · 786608B · 49a | 3.78× | — | 686.6 µs · 19024B · 5a | — | 11.6 ms · 7213788B · 6563a | 15.44 ms · 2369293B · 176707a | — | — | 51.4 ms · 24395117B · 725811a |
| map-iter | 3.033 ms · 249040B · 24645a | 3.027 ms · 249040B · 24645a | 2.985 ms · 249040B · 24645a | 1.02× | — | 535.7 µs · 19024B · 5a | — | 12.59 ms · 6177877B · 26325a | 22.52 ms · 13957129B · 201529a | — | — | 5.948 ms · 972938B · 93724a |
| map-ops | 61.01 µs · 12976B · 4a | 61.01 µs · 12976B · 4a | 11.46 µs · 12976B · 4a | 5.32× | — | 11.15 µs · 4904B · 3a | — | 284.1 µs · 114328B · 198a | 377.1 µs · 66728B · 4078a | — | — | 1.098 ms · 501520B · 15813a |
| map-string | 6.497 ms · 174184B · 9244a | 6.529 ms · 174184B · 9244a | 2.081 ms · 561168B · 11876a | 3.12× | — | 1.111 ms · 52632B · 2112a | 8.161 ms · 1463606B · 126292a | 9.397 ms · 967149B · 9917a | 16.25 ms · 590612B · 59508a | 8.711 ms · 1037350B · 80210a | — | 9.319 ms · 1281225B · 94104a |
| mat-mul | 310.7 µs · 6216B · 6a | 311.2 µs · 6216B · 6a | 8.738 µs · 6216B · 6a | 35.6× | — | 5.512 µs · 6144B · 3a | 1.353 ms · 431714B · 34871a | 669.6 µs · 143168B · 478a | 1.214 ms · 61304B · 537a | 1.44 ms · 90712B · 9350a | — | 924.2 µs · 36615B · 6036a |
| n-body | 499.4 µs · 504B · 14a | 413.9 µs · 504B · 14a | 18.87 µs · 504B · 14a | 26.5× | — | 7.347 µs · 0B · 0a | 1.467 ms · 386898B · 35892a | 1.218 ms · 258913B · 2002a | 3.22 ms · 658435B · 81545a | 2.374 ms · 382713B · 34975a | — | 1.751 ms · 445466B · 20669a |
| n-queens | 275 µs · 120B · 6a | 316.6 µs · 120B · 6a | 31.67 µs · 120B · 6a | 8.68× | — | 6.034 µs · 0B · 0a | 918.7 µs · 234865B · 17784a | 568.5 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.418 ms · 410346B · 5147a | — | 2.002 ms · 766005B · 33371a |
| naive-checksum | 188.8 µs · 0B · 0a | 108.2 µs · 0B · 0a | 8.728 µs · 0B · 0a | 21.6× | — | 2.759 µs · 0B · 0a | 606.4 µs · 235753B · 18206a | 475 µs · 174768B · 682a | 849.1 µs · 155640B · 19402a | 751.5 µs · 163817B · 20409a | — | 312.8 µs · 8976B · 2071a |
| permutation-flips | 103.2 µs · 7680B · 128a | 103.2 µs · 7680B · 128a | 16.75 µs · 7680B · 128a | 6.16× | — | 1.869 ns · 0B · 0a | 553.7 µs · 292858B · 9856a | 233.4 µs · 78808B · 451a | 534.1 µs · 122504B · 765a | 488.6 µs · 111976B · 2368a | — | 995.3 ns · 528B · 13a |
| recursive-fib-20 | 576.4 µs · 0B · 0a | 581.1 µs · 0B · 0a | 47.16 µs · 0B · 0a | 12.2× | 42.74 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.913 ms · 319346B · 28655a | 2.18 ms · 704B · 2a | 2.945 ms · 4680B · 39a | 11.37 ms · 9807910B · 109494a | — | 10.55 ms · 8302708B · 192848a |
| recursive-fib-35 | 787.4 ms · 0B · 0a | 792.7 ms · 0B · 0a | 63.89 ms · 0B · 0a | 12.3× | 58.2 ms · 8B · 1a | 29.14 ms · 0B · 0a | 2.565 s · 312797488B · 39088168a | 2.969 s · 971008B · 3793a | 4.007 s · 375360B · 46373a | 15.49 s · 13378018944B · 149349971a | — | — |
| sieve | 15.09 µs · 1048B · 2a | 15.04 µs · 1048B · 2a | 937.9 ns · 1048B · 2a | 16.1× | 1.025 µs · 8B · 1a | 350.7 ns · 0B · 0a | 138.1 µs · 122504B · 1611a | 50.85 µs · 18416B · 44a | 84.07 µs · 1872B · 25a | 77 µs · 5704B · 30a | — | 81.17 µs · 4368B · 795a |
| sort-stress | 389 µs · 5136B · 512a | 371.7 µs · 5136B · 512a | 12.75 µs · 5136B · 512a | 30.5× | — | 5.808 µs · 1024B · 2a | 1.279 ms · 270945B · 19965a | 844.3 µs · 36568B · 365a | 1.795 ms · 49104B · 3621a | 1.783 ms · 23448B · 2034a | — | 926 µs · 17473B · 1708a |
| spectral-norm | 428.9 µs · 648B · 6a | 344.2 µs · 648B · 6a | 8.506 µs · 648B · 6a | 50.4× | — | 7.029 µs · 576B · 3a | 2.003 ms · 571371B · 54822a | 1.074 ms · 234784B · 925a | 2.406 ms · 275338B · 33729a | 4.697 ms · 2457138B · 52718a | — | 4.071 ms · 2448003B · 74233a |
| string-build | 598 µs · 85408B · 4107a | 587 µs · 85408B · 4107a | 545 µs · 85408B · 4107a | 1.1× | — | 363.4 µs · 855888B · 5001a | 2.427 ms · 2211274B · 36101a | 2.331 ms · 1078111B · 13859a | 3.108 ms · 1147381B · 26883a | 2.449 ms · 1326242B · 24469a | — | 3.062 ms · 2372765B · 41432a |
| string-compare | 995.7 µs · 21136B · 1284a | 994.8 µs · 21136B · 1284a | 217 µs · 21136B · 1284a | 4.59× | — | 62.83 µs · 9632B · 1585a | 1.647 ms · 296281B · 20528a | 1.135 ms · 59712B · 3431a | 2.342 ms · 50744B · 3848a | 1.798 ms · 209521B · 5520a | — | 2.364 ms · 503619B · 31846a |
| struct-tree-walk | 257.1 µs · 768B · 8a | 257.6 µs · 768B · 8a | 111.7 µs · 768B · 8a | 2.3× | — | 1.894 ns · 0B · 0a | 640.9 µs · 458378B · 5114a | 1.348 ms · 818512B · 11253a | 1.081 ms · 558960B · 6149a | 3.451 ms · 2570666B · 34797a | — | 1.172 µs · 600B · 17a |
| tail-ping-pong | 21.7 µs · 0B · 0a | 21.65 µs · 0B · 0a | 480.8 ns · 0B · 0a | 45.1× | — | 891.3 ns · 0B · 0a | 107.6 µs · 106112B · 2001a | 35.72 µs · 21856B · 85a | 111.3 µs · 13984B · 1726a | 114.9 µs · 14280B · 1731a | — | 532.5 µs · 348833B · 9016a |
| tail-sum | 21.6 µs · 0B · 0a | 21.63 µs · 0B · 0a | 676.3 ns · 0B · 0a | 31.9× | — | 301 ns · 0B · 0a | 107.9 µs · 106112B · 2001a | 35.73 µs · 21855B · 85a | 110.6 µs · 13984B · 1726a | 115.6 µs · 14280B · 1731a | — | 84 µs · 4608B · 1017a |
| typed-array-sum | 5.642 µs · 0B · 0a | 5.613 µs · 0B · 0a | 259.9 ns · 0B · 0a | 21.7× | 266.5 ns · 8B · 1a | 1.865 ns · 0B · 0a | 44.42 µs · 94208B · 513a | 8.338 µs · 4000B · 15a | 27.36 µs · 2080B · 238a | 17.17 µs · 2496B · 246a | — | — |
| xorshift-i64 | 101 µs · 18424B · 2046a | 101.9 µs · 18424B · 2046a | 1.344 µs · 18424B · 2046a | 75.2× | — | 361.5 ns · 0B · 0a | 102.7 µs · 107608B · 2188a | — | 965.4 µs · 447254B · 12735a | 418.1 µs · 199937B · 7772a | — | 101.1 µs · 13545B · 1317a |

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
