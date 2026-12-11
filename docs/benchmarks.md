# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.581 µs · 0B · 0a | 8.515 µs · 0B · 0a | 5.358 µs · 0B · 0a | 1.6× | — | 2.453 µs · 1024B · 128a | 38.94 µs · 96289B · 388a | 16.8 µs · 14376B · 256a | 70.04 µs · 78016B · 770a | 14.1 µs · 5712B · 266a | — | 31.07 µs · 2308B · 276a |
| any-add-fused | 5.915 ms · 0B · 0a | 5.925 ms · 0B · 0a | 144.6 µs · 0B · 0a | 40.9× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.58 ms · 1600980B · 200021a |
| any-add-split | 8.387 ms · 0B · 0a | 5.895 ms · 0B · 0a | 145.5 µs · 0B · 0a | 57.7× | — | 42.82 µs · 0B · 0a | — | — | — | — | — | 14.6 ms · 1600961B · 200021a |
| async-gather | 199.8 µs · 97400B · 429a | 199.9 µs · 97400B · 429a | 205.1 µs · 102312B · 435a | 0.974× | — | 166.6 µs · 3377B · 66a | — | 1.665 ms · 7219450B · 3249a | 1.36 ms · 777240B · 9707a | 427.1 µs · 186105B · 4529a | — | 333 µs · 60319B · 2660a |
| binary-trees | 1.761 ms · 768B · 8a | 1.76 ms · 768B · 8a | 610.3 µs · 768B · 8a | 2.88× | — | 296.2 µs · 201936B · 8414a | 3.903 ms · 1468185B · 62877a | 10.14 ms · 6995672B · 92703a | 8.986 ms · 5198703B · 69052a | 26.68 ms · 19457646B · 280714a | — | 29.85 ms · 15128182B · 446106a |
| branch-tree | 1.02 µs · 0B · 0a | 23.81 ns · 0B · 0a | 105.9 ns · 0B · 0a | 9.63× | 625.6 ns · 16B · 1a | 160.4 ns · 0B · 0a | 43.56 µs · 95384B · 660a | 15.08 µs · 2464B · 9a | 26.57 µs · 1992B · 196a | 24.41 µs · 2168B · 203a | — | 20.73 µs · 1640B · 219a |
| channel-pingpong | 462.9 µs · 60600B · 2081a | 463 µs · 60600B · 2081a | 556.2 µs · 60600B · 2081a | 0.832× | — | 186.9 µs · 260B · 3a | — | — | — | — | — | 396.5 µs · 34963B · 3117a |
| checked-sum | 5.337 ms · 0B · 0a | 4.944 ms · 0B · 0a | 238.7 µs · 0B · 0a | 22.4× | — | 88 µs · 0B · 0a | 16.11 ms · 4090057B · 499991a | — | 32.7 ms · 4780622B · 597520a | 18.15 ms · 3982818B · 497781a | — | 16.44 ms · 1600992B · 200022a |
| closure-counter | 5.236 µs · 64B · 2a | 5.254 µs · 64B · 2a | 927 ns · 64B · 2a | 5.65× | — | 40.13 ns · 0B · 0a | 37.36 µs · 92272B · 261a | 13.12 µs · 151B · 3a | 19.08 µs · 1264B · 13a | 80.63 µs · 58312B · 659a | — | 93.02 µs · 35628B · 922a |
| coroutine-gen | 57.47 µs · 240B · 3a | 57.51 µs · 240B · 3a | 9.595 µs · 240B · 3a | 5.99× | — | 41.87 µs · 208B · 7a | — | 331.8 µs · 149936B · 649a | 604.7 µs · 330649B · 6719a | 198.5 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.5 µs · 672B · 6a | 155.1 µs · 688B · 6a | 48.62 µs · 672B · 6a | 3.16× | — | 88.53 µs · 400B · 13a | — | 741 µs · 299928B · 1300a | 3.028 ms · 1822977B · 27767a | 1.182 ms · 772901B · 14463a | — | — |
| fannkuch | 677 µs · 34608B · 1442a | 649.7 µs · 34608B · 1442a | 188.1 µs · 34608B · 1442a | 3.6× | — | 35.41 µs · 17280B · 720a | 2.05 ms · 456578B · 25621a | 1.51 ms · 443135B · 1460a | 19.14 ms · 14005351B · 164946a | 3.387 ms · 1367677B · 16944a | — | 4.787 ms · 2501424B · 88439a |
| fnv1a64 | 117 µs · 16400B · 2049a | 116.9 µs · 16400B · 2049a | 1.139 µs · 16400B · 2049a | 103× | — | 902.4 ns · 0B · 0a | 160.8 µs · 120808B · 3838a | — | 1.488 ms · 608270B · 18475a | 403.3 µs · 162921B · 7429a | — | 156.7 µs · 17281B · 2074a |
| host-call | 82.02 µs · 0B · 0a | 82.01 µs · 0B · 0a | 82.06 µs · 0B · 0a | 1× | — | 3.311 µs · 0B · 0a | 179.7 µs · 139264B · 3073a | 133.9 µs · 22536B · 1079a | 820.1 µs · 158048B · 14585a | 107.9 µs · 14920B · 1799a | — | 600.8 µs · 340635B · 9231a |
| i64-wide-fib | 27.72 ms · 2913456B · 364178a | 20.99 ms · 1942304B · 242785a | 679.1 µs · 16B · 1a | 40.8× | — | 239.2 µs · 0B · 0a | 20.57 µs · 90520B · 52a | — | 159.9 ms · 64193312B · 1942305a | 342.5 ms · 253473168B · 4248842a | — | 128.9 ms · 98686629B · 2138708a |
| indirect-recursive-fib | 1.007 ms · 0B · 0a | 1.009 ms · 0B · 0a | 60.46 µs · 0B · 0a | 16.6× | 99.05 µs · 8B · 1a | 34.78 µs · 0B · 0a | 2.124 ms · 319345B · 28655a | 1.948 ms · 703B · 2a | 2.471 ms · 4680B · 39a | 11.22 ms · 10158196B · 109494a | — | 26.08 ms · 13061320B · 394061a |
| iterative-fib | 936.1 ns · 0B · 0a | 926.1 ns · 0B · 0a | 92.86 ns · 0B · 0a | 10.1× | 86.48 ns · 8B · 1a | 11.91 ns · 0B · 0a | 21.8 µs · 90592B · 61a | 1.142 µs · 160B · 0a | 4.275 µs · 368B · 20a | 6.115 µs · 2448B · 88a | — | 6.245 µs · 944B · 81a |
| mandelbrot | 235.3 µs · 0B · 0a | 195.3 µs · 0B · 0a | 11.22 µs · 0B · 0a | 21× | — | 6.316 µs · 0B · 0a | 966.9 µs · 292345B · 25008a | 492.4 µs · 169408B · 661a | 8.107 ms · 5558651B · 104191a | 1.506 ms · 324978B · 23643a | — | 1.568 ms · 365400B · 22513a |
| map-churn | 2.54 ms · 786608B · 49a | 2.545 ms · 786608B · 49a | 675.9 µs · 786608B · 49a | 3.76× | — | 690 µs · 19024B · 5a | — | 11.38 ms · 7213826B · 6564a | 15.74 ms · 2369297B · 176707a | — | — | 54.68 ms · 24395144B · 725811a |
| map-items | 2.516 ms · 163232B · 4228a | 2.519 ms · 163232B · 4228a | 839.1 µs · 169984B · 4580a | 3× | — | 354 µs · 57584B · 929a | 6.52 ms · 4080461B · 69972a | — | 98.49 ms · 82246984B · 954372a | 7.157 ms · 3412839B · 134876a | — | 7.436 ms · 1747190B · 139270a |
| map-iter | 1.931 ms · 58320B · 101a | 1.926 ms · 58320B · 101a | 278.3 µs · 58320B · 101a | 6.94× | — | 537.4 µs · 19024B · 5a | — | 12.35 ms · 6177863B · 26325a | 22.48 ms · 13957126B · 201529a | — | — | 6.181 ms · 972942B · 93724a |
| map-ops | 63.23 µs · 12976B · 4a | 63.13 µs · 12976B · 4a | 11.51 µs · 12976B · 4a | 5.49× | — | 11.03 µs · 4904B · 3a | — | 274.6 µs · 114328B · 198a | 390 µs · 66728B · 4078a | — | — | 1.183 ms · 501519B · 15813a |
| map-string | 6.715 ms · 174184B · 9244a | 6.708 ms · 174184B · 9244a | 1.995 ms · 663968B · 12088a | 3.37× | — | 1.119 ms · 52632B · 2112a | 8.255 ms · 1463604B · 126292a | 9.433 ms · 967172B · 9917a | 16.33 ms · 590603B · 59508a | 8.848 ms · 1037380B · 80210a | — | 9.465 ms · 1281232B · 94104a |
| mat-mul | 324.9 µs · 6216B · 6a | 326.6 µs · 6216B · 6a | 8.55 µs · 6216B · 6a | 38× | — | 5.351 µs · 6144B · 3a | 1.366 ms · 431714B · 34871a | 694.7 µs · 143169B · 478a | 1.215 ms · 61304B · 537a | 1.464 ms · 90712B · 9350a | — | 928.4 µs · 36614B · 6036a |
| n-body | 512.8 µs · 504B · 14a | 428.9 µs · 504B · 14a | 18.4 µs · 504B · 14a | 27.9× | — | 7.365 µs · 0B · 0a | 1.546 ms · 386898B · 35892a | 1.207 ms · 258913B · 2002a | 3.379 ms · 658435B · 81545a | 2.455 ms · 382714B · 34975a | — | 1.775 ms · 445460B · 20669a |
| n-queens | 289.3 µs · 120B · 6a | 332.7 µs · 120B · 6a | 31.23 µs · 120B · 6a | 9.26× | — | 6.007 µs · 0B · 0a | 971.2 µs · 234865B · 17784a | 566.8 µs · 14423B · 63a | 1.101 ms · 7424B · 35a | 1.439 ms · 410345B · 5147a | — | 2.016 ms · 766000B · 33371a |
| naive-checksum | 195.8 µs · 0B · 0a | 112.1 µs · 0B · 0a | 8.707 µs · 0B · 0a | 22.5× | — | 2.758 µs · 0B · 0a | 620.7 µs · 235753B · 18206a | 474.2 µs · 174768B · 682a | 901.3 µs · 155640B · 19402a | 788.7 µs · 163817B · 20409a | — | 313.2 µs · 8977B · 2071a |
| parallel-fanout | 2.508 ms · 30280B · 461a | 2.434 ms · 30280B · 461a | 362.6 µs · 30280B · 461a | 6.92× | — | 256.6 µs · 432B · 10a | 41.22 ms · 10262768B · 1271576a | 29.45 ms · 12562176B · 49071a | 55.4 ms · 10460917B · 1307575a | 46.94 ms · 10461940B · 1307592a | — | 9.72 ms · 1056101B · 262412a |
| permutation-flips | 107.5 µs · 7680B · 128a | 108.6 µs · 7680B · 128a | 15.46 µs · 7680B · 128a | 6.96× | — | 1.875 ns · 0B · 0a | 568.1 µs · 292858B · 9856a | 231.4 µs · 78807B · 451a | 532.7 µs · 122504B · 765a | 494.1 µs · 111976B · 2368a | — | 1.037 µs · 528B · 13a |
| recursive-fib-20 | 615 µs · 0B · 0a | 619.4 µs · 0B · 0a | 47.28 µs · 0B · 0a | 13× | 42.73 µs · 8B · 1a | 21.57 µs · 0B · 0a | 1.982 ms · 319345B · 28655a | 2.157 ms · 704B · 2a | 2.975 ms · 4680B · 39a | 11.2 ms · 9807912B · 109494a | — | 11.43 ms · 8302721B · 192848a |
| recursive-fib-35 | 833.8 ms · 0B · 0a | 845.4 ms · 0B · 0a | 63.94 ms · 0B · 0a | 13× | 58.23 ms · 8B · 1a | 29.16 ms · 0B · 0a | 2.657 s · 312797328B · 39088167a | 3.022 s · 971008B · 3793a | 4.053 s · 375360B · 46373a | 15.5 s · 13378017872B · 149349964a | — | — |
| sieve | 15.6 µs · 1048B · 2a | 15.47 µs · 1048B · 2a | 915.9 ns · 1048B · 2a | 17× | 1.016 µs · 8B · 1a | 350.8 ns · 0B · 0a | 138.9 µs · 122504B · 1611a | 50.31 µs · 18416B · 44a | 83.98 µs · 1872B · 25a | 76.78 µs · 5704B · 30a | — | 81.67 µs · 4368B · 795a |
| sort-stress | 397 µs · 5136B · 512a | 384.6 µs · 5136B · 512a | 12.62 µs · 5136B · 512a | 31.5× | — | 5.817 µs · 1024B · 2a | 1.298 ms · 270945B · 19965a | 841.1 µs · 36567B · 365a | 1.799 ms · 49104B · 3621a | 1.781 ms · 23448B · 2034a | — | 929.2 µs · 17473B · 1708a |
| spectral-norm | 442.1 µs · 648B · 6a | 354.7 µs · 648B · 6a | 8.232 µs · 648B · 6a | 53.7× | — | 7.043 µs · 576B · 3a | 2.119 ms · 571371B · 54822a | 1.075 ms · 234784B · 925a | 2.504 ms · 275337B · 33729a | 4.632 ms · 2457134B · 52718a | — | 4.305 ms · 2448012B · 74233a |
| string-build | 630.8 µs · 85408B · 4107a | 621.8 µs · 85408B · 4107a | 525.1 µs · 85408B · 4107a | 1.2× | — | 359.1 µs · 855889B · 5001a | 2.421 ms · 2211275B · 36101a | 2.259 ms · 1078110B · 13859a | 3.204 ms · 1147384B · 26883a | 2.497 ms · 1326242B · 24469a | — | 3.117 ms · 2372796B · 41432a |
| string-compare | 1.032 ms · 21136B · 1284a | 1.034 ms · 21136B · 1284a | 205.8 µs · 21136B · 1284a | 5.01× | — | 64.88 µs · 9632B · 1585a | 1.685 ms · 296281B · 20528a | 1.13 ms · 59712B · 3431a | 2.343 ms · 50744B · 3848a | 1.854 ms · 209521B · 5520a | — | 2.434 ms · 503607B · 31846a |
| struct-tree-walk | 267.8 µs · 768B · 8a | 268.6 µs · 768B · 8a | 110.8 µs · 768B · 8a | 2.42× | — | 1.902 ns · 0B · 0a | 631.4 µs · 458379B · 5114a | 1.319 ms · 818512B · 11253a | 1.069 ms · 558962B · 6149a | 3.353 ms · 2570665B · 34797a | — | 1.238 µs · 600B · 17a |
| tail-ping-pong | 22.19 µs · 0B · 0a | 22.11 µs · 0B · 0a | 476.5 ns · 0B · 0a | 46.6× | — | 891 ns · 0B · 0a | 107.6 µs · 106112B · 2001a | 34.51 µs · 21855B · 85a | 111.3 µs · 13984B · 1726a | 118.5 µs · 14280B · 1731a | — | 546.9 µs · 348833B · 9016a |
| tail-sum | 22.11 µs · 0B · 0a | 22.1 µs · 0B · 0a | 663.3 ns · 0B · 0a | 33.3× | — | 302.2 ns · 0B · 0a | 107 µs · 106112B · 2001a | 34.76 µs · 21856B · 85a | 112 µs · 13984B · 1726a | 118.4 µs · 14280B · 1731a | — | 85.3 µs · 4608B · 1017a |
| typed-array-sum | 5.907 µs · 0B · 0a | 5.976 µs · 0B · 0a | 275.7 ns · 0B · 0a | 21.4× | 265.7 ns · 8B · 1a | 1.866 ns · 0B · 0a | 42.64 µs · 94208B · 513a | 8.131 µs · 4000B · 15a | 27.29 µs · 2080B · 238a | 17.39 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.6 µs · 18424B · 2046a | 107.2 µs · 18424B · 2046a | 1.301 µs · 18424B · 2046a | 82.7× | — | 360.8 ns · 0B · 0a | 103.8 µs · 107608B · 2188a | — | 1.013 ms · 447261B · 12735a | 422.3 µs · 199937B · 7772a | — | 104.4 µs · 13546B · 1317a |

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
