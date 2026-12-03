# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.273 µs · 0B · 0a | 8.26 µs · 0B · 0a | 5.407 µs · 0B · 0a | 1.53× | — | 2.211 µs · 1024B · 128a | 35.73 µs · 96288B · 388a | 16.5 µs · 14375B · 256a | 68.05 µs · 78016B · 770a | 14.49 µs · 5712B · 266a | — | 31.27 µs · 2308B · 276a |
| any-add-fused | 5.809 ms · 0B · 0a | 5.726 ms · 0B · 0a | 145.7 µs · 0B · 0a | 39.9× | — | 42.83 µs · 0B · 0a | — | — | — | — | — | 14.69 ms · 1600953B · 200021a |
| any-add-split | 8.138 ms · 0B · 0a | 5.716 ms · 0B · 0a | 147.7 µs · 0B · 0a | 55.1× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.61 ms · 1601006B · 200021a |
| binary-trees | 1.729 ms · 768B · 8a | 1.721 ms · 768B · 8a | 614.8 µs · 768B · 8a | 2.81× | — | 288.9 µs · 201936B · 8414a | 3.767 ms · 1468183B · 62877a | 10.19 ms · 6995665B · 92703a | 8.774 ms · 5198704B · 69052a | 26.38 ms · 19457607B · 280714a | — | 29.8 ms · 15128178B · 446106a |
| branch-tree | 930.9 ns · 0B · 0a | 18.21 ns · 0B · 0a | 86.43 ns · 0B · 0a | 10.8× | 626 ns · 16B · 1a | 160.4 ns · 0B · 0a | 45.37 µs · 95384B · 660a | 15.44 µs · 2464B · 9a | 26.82 µs · 1992B · 196a | 24.33 µs · 2168B · 203a | — | 20.57 µs · 1640B · 219a |
| checked-sum | 5.066 ms · 0B · 0a | 4.725 ms · 0B · 0a | 238.7 µs · 0B · 0a | 21.2× | — | 88.07 µs · 0B · 0a | 16.09 ms · 4090054B · 499991a | — | 32.35 ms · 4780620B · 597520a | 18.52 ms · 3982816B · 497781a | — | 16.34 ms · 1601011B · 200022a |
| closure-counter | 5.202 µs · 64B · 2a | 5.19 µs · 64B · 2a | 934 ns · 64B · 2a | 5.57× | — | 40.19 ns · 0B · 0a | 39.96 µs · 92272B · 261a | 12.87 µs · 151B · 3a | 19.25 µs · 1264B · 13a | 78.64 µs · 58312B · 659a | — | 94.06 µs · 35629B · 922a |
| coroutine-gen | 56.14 µs · 128B · 2a | 56.09 µs · 128B · 2a | 56.26 µs · 128B · 2a | 0.998× | — | 42.11 µs · 208B · 7a | — | 323.3 µs · 149936B · 649a | 583.7 µs · 330650B · 6719a | 200 µs · 91800B · 3646a | — | — |
| fannkuch | 668.1 µs · 34608B · 1442a | 626.2 µs · 34608B · 1442a | 220.4 µs · 34608B · 1442a | 3.03× | — | 35.37 µs · 17280B · 720a | 2.047 ms · 456578B · 25621a | 1.521 ms · 443136B · 1460a | 18.61 ms · 14005337B · 164946a | 3.252 ms · 1367678B · 16944a | — | 4.877 ms · 2501446B · 88439a |
| fnv1a64 | 117.3 µs · 16400B · 2049a | 118 µs · 16400B · 2049a | 1.123 µs · 16400B · 2049a | 104× | — | 906 ns · 0B · 0a | 172.8 µs · 120808B · 3838a | — | 1.48 ms · 608259B · 18475a | 395.8 µs · 162921B · 7429a | — | 154.7 µs · 17282B · 2074a |
| host-call | 467.3 µs · 41752B · 3080a | 481.3 µs · 41752B · 3080a | 490.2 µs · 41752B · 3080a | 0.953× | — | 3.312 µs · 0B · 0a | 176.8 µs · 139264B · 3073a | 132 µs · 22536B · 1079a | 817.9 µs · 158048B · 14585a | 108.9 µs · 14920B · 1799a | — | 583.7 µs · 340638B · 9231a |
| i64-wide-fib | 27.5 ms · 2913456B · 364178a | 20.83 ms · 1942304B · 242785a | 680.7 µs · 16B · 1a | 40.4× | — | 239.1 µs · 0B · 0a | 22.22 µs · 90520B · 52a | — | 158.3 ms · 64193240B · 1942305a | 332.9 ms · 253472752B · 4248840a | — | 130.6 ms · 98686597B · 2138708a |
| indirect-recursive-fib | 968.9 µs · 0B · 0a | 969.3 µs · 0B · 0a | 60.48 µs · 0B · 0a | 16× | 99.17 µs · 8B · 1a | 34.79 µs · 0B · 0a | 2.092 ms · 319345B · 28655a | 1.95 ms · 703B · 2a | 2.556 ms · 4680B · 39a | 11.03 ms · 10158180B · 109494a | — | 26.33 ms · 13061355B · 394062a |
| iterative-fib | 886.5 ns · 0B · 0a | 880.4 ns · 0B · 0a | 84.4 ns · 0B · 0a | 10.5× | 86.47 ns · 8B · 1a | 11.89 ns · 0B · 0a | 23.46 µs · 90592B · 61a | 1.157 µs · 160B · 0a | 4.316 µs · 368B · 20a | 6.06 µs · 2448B · 88a | — | 6.206 µs · 944B · 81a |
| mandelbrot | 229.4 µs · 0B · 0a | 191.1 µs · 0B · 0a | 11.29 µs · 0B · 0a | 20.3× | — | 6.324 µs · 0B · 0a | 951.5 µs · 292346B · 25008a | 486.9 µs · 169408B · 661a | 7.814 ms · 5558649B · 104191a | 1.502 ms · 324978B · 23643a | — | 1.566 ms · 365405B · 22513a |
| map-churn | 2.452 ms · 786608B · 49a | 2.453 ms · 786608B · 49a | 673.7 µs · 786608B · 49a | 3.64× | — | 687.9 µs · 19024B · 5a | — | 11.32 ms · 7213826B · 6564a | 15.96 ms · 2369303B · 176707a | — | — | 56.5 ms · 24395130B · 725811a |
| map-iter | 3.03 ms · 249040B · 24645a | 3.016 ms · 249040B · 24645a | 2.985 ms · 249040B · 24645a | 1.02× | — | 538.2 µs · 19024B · 5a | — | 12.76 ms · 6177878B · 26325a | 21.99 ms · 13957122B · 201529a | — | — | 6.094 ms · 972973B · 93725a |
| map-ops | 61.51 µs · 12976B · 4a | 61.77 µs · 12976B · 4a | 11.71 µs · 12976B · 4a | 5.25× | — | 11.18 µs · 4904B · 3a | — | 276.7 µs · 114327B · 198a | 387.9 µs · 66728B · 4078a | — | — | 1.216 ms · 501522B · 15813a |
| map-string | 6.521 ms · 174184B · 9244a | 6.562 ms · 174184B · 9244a | 2.105 ms · 762896B · 14651a | 3.1× | — | 1.116 ms · 52632B · 2112a | 8.296 ms · 1463604B · 126292a | 9.453 ms · 967127B · 9917a | 16.35 ms · 590609B · 59508a | 8.818 ms · 1037322B · 80210a | — | 9.457 ms · 1281217B · 94103a |
| mat-mul | 312.3 µs · 6216B · 6a | 311.8 µs · 6216B · 6a | 8.698 µs · 6216B · 6a | 35.9× | — | 5.609 µs · 6144B · 3a | 1.395 ms · 431715B · 34871a | 711.7 µs · 143168B · 478a | 1.207 ms · 61304B · 537a | 1.476 ms · 90712B · 9350a | — | 917 µs · 36615B · 6036a |
| n-body | 499.7 µs · 504B · 14a | 412.6 µs · 504B · 14a | 18.73 µs · 504B · 14a | 26.7× | — | 7.348 µs · 0B · 0a | 1.522 ms · 386899B · 35892a | 1.235 ms · 258913B · 2002a | 3.38 ms · 658435B · 81545a | 2.484 ms · 382714B · 34975a | — | 1.813 ms · 445475B · 20669a |
| n-queens | 279.6 µs · 120B · 6a | 319 µs · 120B · 6a | 31.26 µs · 120B · 6a | 8.94× | — | 5.995 µs · 0B · 0a | 944.5 µs · 234865B · 17784a | 573.9 µs · 14423B · 63a | 1.098 ms · 7424B · 35a | 1.44 ms · 410346B · 5147a | — | 2.018 ms · 766006B · 33371a |
| naive-checksum | 190.2 µs · 0B · 0a | 108.3 µs · 0B · 0a | 8.722 µs · 0B · 0a | 21.8× | — | 2.758 µs · 0B · 0a | 609.9 µs · 235753B · 18206a | 475.1 µs · 174768B · 682a | 899 µs · 155640B · 19402a | 814.9 µs · 163816B · 20409a | — | 311.5 µs · 8977B · 2071a |
| permutation-flips | 104.5 µs · 7680B · 128a | 105.1 µs · 7680B · 128a | 16.78 µs · 7680B · 128a | 6.23× | — | 1.876 ns · 0B · 0a | 552 µs · 292857B · 9856a | 242.5 µs · 78808B · 451a | 526.5 µs · 122504B · 765a | 491.1 µs · 111976B · 2368a | — | 1.07 µs · 528B · 13a |
| recursive-fib-20 | 585.1 µs · 0B · 0a | 587.9 µs · 0B · 0a | 47.24 µs · 0B · 0a | 12.4× | 42.72 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.941 ms · 319345B · 28655a | 2.217 ms · 704B · 2a | 2.971 ms · 4680B · 39a | 11.15 ms · 9807920B · 109494a | — | 11.33 ms · 8302733B · 192848a |
| recursive-fib-35 | 783.8 ms · 0B · 0a | 784.7 ms · 0B · 0a | 64.03 ms · 0B · 0a | 12.2× | 58.18 ms · 8B · 1a | 29.17 ms · 0B · 0a | 2.623 s · 312797600B · 39088169a | 2.996 s · 971008B · 3793a | 4.043 s · 375360B · 46373a | 15.32 s · 13378017232B · 149349989a | — | — |
| sieve | 15.43 µs · 1048B · 2a | 15.34 µs · 1048B · 2a | 915.9 ns · 1048B · 2a | 16.8× | 1.032 µs · 8B · 1a | 350.9 ns · 0B · 0a | 138 µs · 122504B · 1611a | 50.77 µs · 18416B · 44a | 84.5 µs · 1872B · 25a | 77.67 µs · 5704B · 30a | — | 81.05 µs · 4368B · 795a |
| sort-stress | 387.5 µs · 5136B · 512a | 369.9 µs · 5136B · 512a | 12.88 µs · 5136B · 512a | 30.1× | — | 5.88 µs · 1024B · 2a | 1.289 ms · 270945B · 19965a | 855.5 µs · 36567B · 365a | 1.8 ms · 49104B · 3621a | 1.776 ms · 23448B · 2034a | — | 925.9 µs · 17475B · 1708a |
| spectral-norm | 435.4 µs · 648B · 6a | 343.9 µs · 648B · 6a | 8.591 µs · 648B · 6a | 50.7× | — | 7.086 µs · 576B · 3a | 2.077 ms · 571371B · 54822a | 1.093 ms · 234784B · 925a | 2.508 ms · 275338B · 33729a | 4.612 ms · 2457135B · 52718a | — | 4.263 ms · 2447996B · 74233a |
| string-build | 619.3 µs · 85408B · 4107a | 605.4 µs · 85408B · 4107a | 555.4 µs · 85408B · 4107a | 1.12× | — | 384.2 µs · 855889B · 5001a | 2.389 ms · 2211271B · 36101a | 2.31 ms · 1078111B · 13859a | 3.138 ms · 1147382B · 26883a | 2.463 ms · 1326242B · 24469a | — | 3.128 ms · 2372787B · 41432a |
| string-compare | 1.017 ms · 21136B · 1284a | 1.011 ms · 21136B · 1284a | 222 µs · 21136B · 1284a | 4.58× | — | 64.77 µs · 9632B · 1585a | 1.684 ms · 296281B · 20528a | 1.144 ms · 59712B · 3431a | 2.341 ms · 50744B · 3848a | 1.868 ms · 209521B · 5520a | — | 2.454 ms · 503612B · 31846a |
| struct-tree-walk | 257.9 µs · 768B · 8a | 263.2 µs · 768B · 8a | 111.8 µs · 768B · 8a | 2.31× | — | 1.877 ns · 0B · 0a | 635.3 µs · 458378B · 5114a | 1.336 ms · 818511B · 11253a | 1.068 ms · 558960B · 6149a | 3.363 ms · 2570664B · 34797a | — | 1.242 µs · 600B · 17a |
| tail-ping-pong | 21.57 µs · 0B · 0a | 21.6 µs · 0B · 0a | 480.6 ns · 0B · 0a | 44.9× | — | 891 ns · 0B · 0a | 107.9 µs · 106112B · 2001a | 35.9 µs · 21856B · 85a | 111.6 µs · 13984B · 1726a | 120 µs · 14280B · 1731a | — | 557.4 µs · 348833B · 9016a |
| tail-sum | 21.63 µs · 0B · 0a | 21.59 µs · 0B · 0a | 666.1 ns · 0B · 0a | 32.5× | — | 301.2 ns · 0B · 0a | 107.7 µs · 106112B · 2001a | 35.82 µs · 21856B · 85a | 112.1 µs · 13984B · 1726a | 120 µs · 14280B · 1731a | — | 84.65 µs · 4608B · 1017a |
| typed-array-sum | 5.634 µs · 0B · 0a | 5.659 µs · 0B · 0a | 261.8 ns · 0B · 0a | 21.5× | 266.6 ns · 8B · 1a | 1.878 ns · 0B · 0a | 43.63 µs · 94208B · 513a | 8.345 µs · 4000B · 15a | 27.76 µs · 2080B · 238a | 17.62 µs · 2496B · 246a | — | — |
| xorshift-i64 | 108.4 µs · 18424B · 2046a | 108.2 µs · 18424B · 2046a | 1.366 µs · 18424B · 2046a | 79.3× | — | 360.5 ns · 0B · 0a | 104.1 µs · 107608B · 2188a | — | 999.3 µs · 447254B · 12735a | 428.6 µs · 199938B · 7772a | — | 103 µs · 13546B · 1317a |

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
