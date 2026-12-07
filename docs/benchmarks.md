# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.638 µs · 0B · 0a | 8.618 µs · 0B · 0a | 5.244 µs · 0B · 0a | 1.65× | — | 2.249 µs · 1024B · 128a | 36.64 µs · 96288B · 388a | 17.16 µs · 14376B · 256a | 70.98 µs · 78017B · 770a | 14.3 µs · 5712B · 266a | — | 31.03 µs · 2308B · 276a |
| any-add-fused | 5.967 ms · 0B · 0a | 5.91 ms · 0B · 0a | 144.9 µs · 0B · 0a | 41.2× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.47 ms · 1600952B · 200021a |
| any-add-split | 8.486 ms · 0B · 0a | 5.954 ms · 0B · 0a | 145 µs · 0B · 0a | 58.5× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.46 ms · 1601001B · 200021a |
| binary-trees | 1.762 ms · 768B · 8a | 1.755 ms · 768B · 8a | 607.5 µs · 768B · 8a | 2.9× | — | 294.1 µs · 201936B · 8414a | 3.895 ms · 1468187B · 62877a | 11.75 ms · 6995707B · 92703a | 10.04 ms · 5198745B · 69052a | 28.15 ms · 19457697B · 280715a | — | 29.49 ms · 15128181B · 446106a |
| branch-tree | 987.3 ns · 0B · 0a | 19.87 ns · 0B · 0a | 103 ns · 0B · 0a | 9.59× | 625.9 ns · 16B · 1a | 160.6 ns · 0B · 0a | 46.66 µs · 95384B · 660a | 15.39 µs · 2464B · 9a | 26.92 µs · 1992B · 196a | 24.62 µs · 2168B · 203a | — | 20.89 µs · 1640B · 219a |
| checked-sum | 5.42 ms · 0B · 0a | 5.008 ms · 0B · 0a | 238.7 µs · 0B · 0a | 22.7× | — | 88 µs · 0B · 0a | 15.63 ms · 4090056B · 499991a | — | 30.92 ms · 4780622B · 597520a | 17.54 ms · 3982813B · 497781a | — | 16.15 ms · 1601013B · 200022a |
| closure-counter | 5.319 µs · 64B · 2a | 5.323 µs · 64B · 2a | 932 ns · 64B · 2a | 5.71× | — | 40.42 ns · 0B · 0a | 41.86 µs · 92272B · 261a | 13.11 µs · 152B · 3a | 19.23 µs · 1264B · 13a | 80.43 µs · 58312B · 659a | — | 89.12 µs · 35628B · 922a |
| coroutine-gen | 55.54 µs · 240B · 3a | 55.39 µs · 240B · 3a | 9.564 µs · 240B · 3a | 5.81× | — | 43 µs · 208B · 7a | — | 335 µs · 149936B · 649a | 608.1 µs · 330650B · 6719a | 198.6 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 150.5 µs · 672B · 6a | 152.6 µs · 688B · 6a | 48.35 µs · 672B · 6a | 3.11× | — | 87.3 µs · 400B · 13a | — | 756.7 µs · 299928B · 1300a | 2.956 ms · 1822977B · 27767a | 1.174 ms · 772902B · 14463a | — | — |
| fannkuch | 673.9 µs · 34608B · 1442a | 638.6 µs · 34608B · 1442a | 185.3 µs · 34608B · 1442a | 3.64× | — | 35.88 µs · 17280B · 720a | 2.04 ms · 456578B · 25621a | 1.555 ms · 443136B · 1460a | 19.19 ms · 14005339B · 164946a | 3.31 ms · 1367679B · 16944a | — | 4.692 ms · 2501442B · 88439a |
| fnv1a64 | 115.8 µs · 16400B · 2049a | 116.4 µs · 16400B · 2049a | 1.155 µs · 16400B · 2049a | 100× | — | 902.4 ns · 0B · 0a | 165.6 µs · 120808B · 3838a | — | 1.472 ms · 608261B · 18475a | 397.2 µs · 162921B · 7429a | — | 153.8 µs · 17281B · 2074a |
| host-call | 79.69 µs · 0B · 0a | 79.93 µs · 0B · 0a | 79.9 µs · 0B · 0a | 0.997× | — | 3.313 µs · 0B · 0a | 182 µs · 139264B · 3073a | 127.8 µs · 22536B · 1079a | 782.3 µs · 158048B · 14585a | 104.4 µs · 14920B · 1799a | — | 609.5 µs · 340639B · 9231a |
| i64-wide-fib | 27.13 ms · 2913456B · 364178a | 20.63 ms · 1942304B · 242785a | 679.1 µs · 16B · 1a | 40× | — | 239.1 µs · 0B · 0a | 22.88 µs · 90520B · 52a | — | 162.1 ms · 64193280B · 1942305a | 348.2 ms · 253473104B · 4248843a | — | 130.8 ms · 98686634B · 2138708a |
| indirect-recursive-fib | 1.007 ms · 0B · 0a | 1.011 ms · 0B · 0a | 60.46 µs · 0B · 0a | 16.6× | 100.1 µs · 8B · 1a | 35.22 µs · 0B · 0a | 2.1 ms · 319346B · 28655a | 1.948 ms · 703B · 2a | 2.586 ms · 4680B · 39a | 11.39 ms · 10158190B · 109494a | — | 24.5 ms · 13061304B · 394061a |
| iterative-fib | 945.3 ns · 0B · 0a | 935.5 ns · 0B · 0a | 96.64 ns · 0B · 0a | 9.78× | 85.13 ns · 8B · 1a | 12.48 ns · 0B · 0a | 23.36 µs · 90592B · 61a | 1.149 µs · 160B · 0a | 4.253 µs · 368B · 20a | 6.142 µs · 2448B · 88a | — | 6.164 µs · 944B · 81a |
| mandelbrot | 235.8 µs · 0B · 0a | 197.1 µs · 0B · 0a | 11.23 µs · 0B · 0a | 21× | — | 6.376 µs · 0B · 0a | 965.5 µs · 292345B · 25008a | 478.5 µs · 169408B · 661a | 8.101 ms · 5558653B · 104191a | 1.479 ms · 324979B · 23643a | — | 1.524 ms · 365399B · 22513a |
| map-churn | 2.512 ms · 786608B · 49a | 2.522 ms · 786608B · 49a | 640.6 µs · 786608B · 49a | 3.92× | — | 684.5 µs · 19024B · 5a | — | 11.65 ms · 7213803B · 6563a | 15.93 ms · 2369293B · 176707a | — | — | 52.96 ms · 24395128B · 725811a |
| map-items | 2.505 ms · 163232B · 4228a | 2.497 ms · 163232B · 4228a | 836.5 µs · 169984B · 4580a | 2.99× | — | 350.9 µs · 57584B · 929a | 6.528 ms · 4080457B · 69972a | — | 100.2 ms · 82246936B · 954372a | 7.417 ms · 3412895B · 134877a | — | 7.327 ms · 1747195B · 139270a |
| map-iter | 1.869 ms · 58320B · 101a | 1.863 ms · 58320B · 101a | 277.3 µs · 58320B · 101a | 6.74× | — | 535.7 µs · 19024B · 5a | — | 12.63 ms · 6177890B · 26325a | 22.58 ms · 13957129B · 201529a | — | — | 6.165 ms · 972936B · 93724a |
| map-ops | 63.46 µs · 12976B · 4a | 63.7 µs · 12976B · 4a | 11.49 µs · 12976B · 4a | 5.52× | — | 10.87 µs · 4904B · 3a | — | 281.1 µs · 114328B · 198a | 387.5 µs · 66728B · 4078a | — | — | 1.121 ms · 501523B · 15813a |
| map-string | 6.676 ms · 174184B · 9244a | 6.684 ms · 174184B · 9244a | 1.998 ms · 547536B · 13577a | 3.34× | — | 1.115 ms · 52632B · 2112a | 8.224 ms · 1463603B · 126292a | 9.487 ms · 967111B · 9917a | 16.29 ms · 590607B · 59508a | 8.81 ms · 1037339B · 80210a | — | 9.359 ms · 1281255B · 94104a |
| mat-mul | 328.3 µs · 6216B · 6a | 326.5 µs · 6216B · 6a | 8.62 µs · 6216B · 6a | 38.1× | — | 5.587 µs · 6144B · 3a | 1.371 ms · 431715B · 34871a | 663.2 µs · 143168B · 478a | 1.205 ms · 61304B · 537a | 1.457 ms · 90712B · 9350a | — | 920.4 µs · 36613B · 6036a |
| n-body | 511.4 µs · 504B · 14a | 428 µs · 504B · 14a | 18.48 µs · 504B · 14a | 27.7× | — | 7.358 µs · 0B · 0a | 1.548 ms · 386899B · 35892a | 1.215 ms · 258913B · 2002a | 3.398 ms · 658435B · 81545a | 2.464 ms · 382714B · 34975a | — | 1.766 ms · 445471B · 20669a |
| n-queens | 288 µs · 120B · 6a | 333.1 µs · 120B · 6a | 31.19 µs · 120B · 6a | 9.24× | — | 6.036 µs · 0B · 0a | 933.3 µs · 234865B · 17784a | 570.6 µs · 14423B · 63a | 1.105 ms · 7424B · 35a | 1.404 ms · 410346B · 5147a | — | 2.01 ms · 766006B · 33371a |
| naive-checksum | 194.2 µs · 0B · 0a | 111 µs · 0B · 0a | 8.726 µs · 0B · 0a | 22.3× | — | 2.759 µs · 0B · 0a | 601.3 µs · 235753B · 18206a | 475.9 µs · 174768B · 682a | 853.6 µs · 155641B · 19402a | 764.9 µs · 163817B · 20409a | — | 313 µs · 8977B · 2071a |
| permutation-flips | 106.4 µs · 7680B · 128a | 106.4 µs · 7680B · 128a | 15.53 µs · 7680B · 128a | 6.85× | — | 1.865 ns · 0B · 0a | 565.8 µs · 292857B · 9856a | 236 µs · 78808B · 451a | 532 µs · 122504B · 765a | 488.9 µs · 111976B · 2368a | — | 998.3 ns · 528B · 13a |
| recursive-fib-20 | 609 µs · 0B · 0a | 615.2 µs · 0B · 0a | 47.46 µs · 0B · 0a | 12.8× | 42.74 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.906 ms · 319345B · 28655a | 2.172 ms · 704B · 2a | 3.015 ms · 4680B · 39a | 11.84 ms · 9807918B · 109494a | — | 10.71 ms · 8302732B · 192848a |
| recursive-fib-35 | 830.6 ms · 0B · 0a | 839.9 ms · 0B · 0a | 63.97 ms · 0B · 0a | 13× | 58.23 ms · 8B · 1a | 29.1 ms · 0B · 0a | 2.788 s · 312797136B · 39088167a | 2.97 s · 971008B · 3793a | 4.061 s · 375376B · 46373a | 15.89 s · 13378017632B · 149349955a | — | — |
| sieve | 15.6 µs · 1048B · 2a | 15.93 µs · 1048B · 2a | 923.6 ns · 1048B · 2a | 16.9× | 1.042 µs · 8B · 1a | 371.8 ns · 0B · 0a | 140.1 µs · 122504B · 1611a | 52.03 µs · 18415B · 44a | 84.26 µs · 1872B · 25a | 76.85 µs · 5704B · 30a | — | 81.52 µs · 4368B · 795a |
| sort-stress | 393.2 µs · 5136B · 512a | 377.8 µs · 5136B · 512a | 12.68 µs · 5136B · 512a | 31× | — | 5.409 µs · 1024B · 2a | 1.296 ms · 270945B · 19965a | 852.7 µs · 36568B · 365a | 1.789 ms · 49104B · 3621a | 1.78 ms · 23448B · 2034a | — | 925.6 µs · 17473B · 1708a |
| spectral-norm | 447.9 µs · 648B · 6a | 362.3 µs · 648B · 6a | 8.267 µs · 648B · 6a | 54.2× | — | 7.038 µs · 576B · 3a | 2.096 ms · 571371B · 54822a | 1.082 ms · 234784B · 925a | 2.479 ms · 275337B · 33729a | 4.713 ms · 2457132B · 52718a | — | 4.301 ms · 2448027B · 74233a |
| string-build | 621.2 µs · 85408B · 4107a | 610.9 µs · 85408B · 4107a | 524.7 µs · 85408B · 4107a | 1.18× | — | 378.4 µs · 855889B · 5001a | 2.454 ms · 2211273B · 36101a | 2.375 ms · 1078110B · 13859a | 3.184 ms · 1147382B · 26883a | 2.499 ms · 1326242B · 24469a | — | 3.096 ms · 2372780B · 41432a |
| string-compare | 1.045 ms · 21136B · 1284a | 1.033 ms · 21136B · 1284a | 203.8 µs · 21136B · 1284a | 5.13× | — | 63.65 µs · 9632B · 1585a | 1.667 ms · 296281B · 20528a | 1.133 ms · 59712B · 3431a | 2.324 ms · 50744B · 3848a | 1.795 ms · 209521B · 5520a | — | 2.364 ms · 503608B · 31846a |
| struct-tree-walk | 264.3 µs · 768B · 8a | 264.1 µs · 768B · 8a | 110.9 µs · 768B · 8a | 2.38× | — | 1.877 ns · 0B · 0a | 659.4 µs · 458379B · 5114a | 1.362 ms · 818511B · 11253a | 1.094 ms · 558960B · 6149a | 3.454 ms · 2570661B · 34797a | — | 1.191 µs · 600B · 17a |
| tail-ping-pong | 21.95 µs · 0B · 0a | 22.02 µs · 0B · 0a | 463.6 ns · 0B · 0a | 47.3× | — | 891 ns · 0B · 0a | 109.1 µs · 106112B · 2001a | 35.55 µs · 21856B · 85a | 111 µs · 13984B · 1726a | 115.9 µs · 14280B · 1731a | — | 550.1 µs · 348830B · 9016a |
| tail-sum | 22.11 µs · 0B · 0a | 21.98 µs · 0B · 0a | 682.7 ns · 0B · 0a | 32.4× | — | 302.6 ns · 0B · 0a | 108.2 µs · 106112B · 2001a | 35.93 µs · 21856B · 85a | 111.4 µs · 13984B · 1726a | 116.4 µs · 14280B · 1731a | — | 84.43 µs · 4608B · 1017a |
| typed-array-sum | 5.939 µs · 0B · 0a | 5.953 µs · 0B · 0a | 278.8 ns · 0B · 0a | 21.3× | 264.5 ns · 8B · 1a | 1.896 ns · 0B · 0a | 45.27 µs · 94208B · 513a | 8.288 µs · 4000B · 15a | 27.07 µs · 2080B · 238a | 17.11 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.4 µs · 18424B · 2046a | 104.7 µs · 18424B · 2046a | 1.35 µs · 18424B · 2046a | 77.3× | — | 356.8 ns · 0B · 0a | 105.2 µs · 107608B · 2188a | — | 975.7 µs · 447254B · 12735a | 429.2 µs · 199937B · 7772a | — | 101.3 µs · 13545B · 1317a |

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
