# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.211 µs · 0B · 0a | 8.184 µs · 0B · 0a | 5.364 µs · 0B · 0a | 1.53× | — | 2.224 µs · 1024B · 128a | 37.27 µs · 96289B · 388a | 17.54 µs · 14376B · 256a | 70.59 µs · 78016B · 770a | 14.43 µs · 5712B · 266a | — | 31.26 µs · 2308B · 276a |
| binary-trees | 1.643 ms · 768B · 8a | 1.64 ms · 768B · 8a | 561.3 µs · 768B · 8a | 2.93× | — | 297.8 µs · 201936B · 8414a | 4.048 ms · 1468186B · 62877a | 10.56 ms · 6995675B · 92703a | 9.186 ms · 5198708B · 69052a | 29.64 ms · 19457709B · 280715a | — | 31.49 ms · 15128180B · 446106a |
| branch-tree | 956.4 ns · 0B · 0a | 17.93 ns · 0B · 0a | 87.51 ns · 0B · 0a | 10.9× | 626 ns · 16B · 1a | 160.9 ns · 0B · 0a | 46.2 µs · 95384B · 660a | 15.19 µs · 2464B · 9a | 26.59 µs · 1992B · 196a | 24.48 µs · 2168B · 203a | — | 20.75 µs · 1640B · 219a |
| checked-sum | 5.083 ms · 0B · 0a | 4.709 ms · 0B · 0a | 239.1 µs · 0B · 0a | 21.3× | — | 88.21 µs · 0B · 0a | 15.66 ms · 4090050B · 499991a | — | 32.42 ms · 4780625B · 597520a | 17.95 ms · 3982815B · 497781a | — | 16.13 ms · 1601024B · 200022a |
| closure-counter | 5.167 µs · 64B · 2a | 5.127 µs · 64B · 2a | 912 ns · 64B · 2a | 5.67× | — | 40.58 ns · 0B · 0a | 40.64 µs · 92272B · 261a | 13.15 µs · 151B · 3a | 19.24 µs · 1264B · 13a | 81.73 µs · 58312B · 659a | — | 92.22 µs · 35628B · 922a |
| coroutine-gen | 58.42 µs · 128B · 2a | 58.41 µs · 128B · 2a | 58.62 µs · 128B · 2a | 0.997× | — | 42.8 µs · 208B · 7a | — | 337.5 µs · 149936B · 649a | 609.4 µs · 330649B · 6719a | 203.1 µs · 91800B · 3646a | — | — |
| fannkuch | 659.9 µs · 34608B · 1442a | 631.4 µs · 34608B · 1442a | 211.4 µs · 34608B · 1442a | 3.12× | — | 35.82 µs · 17280B · 720a | 2.076 ms · 456578B · 25621a | 1.541 ms · 443136B · 1460a | 19.43 ms · 14005340B · 164946a | 3.41 ms · 1367677B · 16944a | — | 4.824 ms · 2501437B · 88439a |
| fnv1a64 | 115.3 µs · 16400B · 2049a | 115.6 µs · 16400B · 2049a | 1.159 µs · 16400B · 2049a | 99.5× | — | 903.7 ns · 0B · 0a | 163.5 µs · 120808B · 3838a | — | 1.467 ms · 608258B · 18475a | 400.2 µs · 162921B · 7429a | — | 155.2 µs · 17282B · 2074a |
| host-call | 458.2 µs · 41752B · 3080a | 478.3 µs · 41752B · 3080a | 472.9 µs · 41752B · 3080a | 0.969× | — | 3.316 µs · 0B · 0a | 182.4 µs · 139264B · 3073a | 133.7 µs · 22536B · 1079a | 814.3 µs · 158049B · 14585a | 106 µs · 14920B · 1799a | — | 589.1 µs · 340640B · 9231a |
| i64-wide-fib | 26.74 ms · 2913456B · 364178a | 20.02 ms · 1942304B · 242785a | 682.3 µs · 16B · 1a | 39.2× | — | 239.8 µs · 0B · 0a | 22.3 µs · 90520B · 52a | — | 161.1 ms · 64193384B · 1942306a | 345.6 ms · 253472640B · 4248839a | — | 132.3 ms · 98686618B · 2138708a |
| indirect-recursive-fib | 975.7 µs · 0B · 0a | 979.7 µs · 0B · 0a | 60.6 µs · 0B · 0a | 16.1× | 99.33 µs · 8B · 1a | 35.19 µs · 0B · 0a | 2.072 ms · 319346B · 28655a | 1.95 ms · 703B · 2a | 2.554 ms · 4680B · 39a | 11.57 ms · 10158192B · 109494a | — | 24.35 ms · 13061330B · 394061a |
| iterative-fib | 888.3 ns · 0B · 0a | 878.1 ns · 0B · 0a | 83.23 ns · 0B · 0a | 10.7× | 84.4 ns · 8B · 1a | 12.43 ns · 0B · 0a | 24.35 µs · 90592B · 61a | 1.162 µs · 159B · 0a | 4.252 µs · 368B · 20a | 6.158 µs · 2448B · 88a | — | 6.226 µs · 944B · 81a |
| mandelbrot | 233.2 µs · 0B · 0a | 190.7 µs · 0B · 0a | 11.28 µs · 0B · 0a | 20.7× | — | 6.337 µs · 0B · 0a | 980.4 µs · 292345B · 25008a | 485.5 µs · 169408B · 661a | 8.134 ms · 5558658B · 104191a | 1.492 ms · 324979B · 23643a | — | 1.532 ms · 365399B · 22513a |
| map-churn | 2.477 ms · 786608B · 49a | 2.485 ms · 786608B · 49a | 657.1 µs · 786608B · 49a | 3.77× | — | 688.6 µs · 19024B · 5a | — | 11.6 ms · 7213829B · 6564a | 15.88 ms · 2369298B · 176707a | — | — | 52.2 ms · 24395173B · 725811a |
| map-iter | 3.236 ms · 249040B · 24645a | 3.074 ms · 249040B · 24645a | 3.027 ms · 249040B · 24645a | 1.07× | — | 536.6 µs · 19024B · 5a | — | 12.72 ms · 6177877B · 26325a | 22.96 ms · 13957141B · 201529a | — | — | 6 ms · 972943B · 93724a |
| map-ops | 61.28 µs · 12976B · 4a | 61.34 µs · 12976B · 4a | 11.49 µs · 12976B · 4a | 5.33× | — | 10.95 µs · 4904B · 3a | — | 278.9 µs · 114328B · 198a | 384.3 µs · 66728B · 4078a | — | — | 1.137 ms · 501523B · 15813a |
| map-string | 6.539 ms · 174184B · 9244a | 6.561 ms · 174184B · 9244a | 2.096 ms · 808064B · 14657a | 3.12× | — | 1.116 ms · 52632B · 2112a | 8.279 ms · 1463605B · 126292a | 9.448 ms · 967145B · 9917a | 16.5 ms · 590601B · 59508a | 8.797 ms · 1037336B · 80210a | — | 9.393 ms · 1281227B · 94104a |
| mat-mul | 312.2 µs · 6216B · 6a | 321.5 µs · 6216B · 6a | 8.615 µs · 6216B · 6a | 36.2× | — | 5.505 µs · 6144B · 3a | 1.383 ms · 431715B · 34871a | 678.9 µs · 143168B · 478a | 1.203 ms · 61304B · 537a | 1.458 ms · 90713B · 9350a | — | 926.3 µs · 36613B · 6036a |
| n-body | 501.3 µs · 504B · 14a | 415.2 µs · 504B · 14a | 18.93 µs · 504B · 14a | 26.5× | — | 7.367 µs · 0B · 0a | 1.507 ms · 386897B · 35892a | 1.225 ms · 258913B · 2002a | 3.335 ms · 658435B · 81545a | 2.431 ms · 382714B · 34975a | — | 1.746 ms · 445464B · 20669a |
| n-queens | 279 µs · 120B · 6a | 278.7 µs · 120B · 6a | 31.77 µs · 120B · 6a | 8.78× | — | 6.031 µs · 0B · 0a | 995.4 µs · 234866B · 17784a | 565.6 µs · 14423B · 63a | 1.1 ms · 7424B · 35a | 1.442 ms · 410346B · 5147a | — | 2.018 ms · 766010B · 33371a |
| naive-checksum | 188.4 µs · 0B · 0a | 108.1 µs · 0B · 0a | 8.757 µs · 0B · 0a | 21.5× | — | 2.761 µs · 0B · 0a | 621.8 µs · 235753B · 18206a | 474.2 µs · 174768B · 682a | 890.2 µs · 155640B · 19402a | 784.2 µs · 163816B · 20409a | — | 311.4 µs · 8977B · 2071a |
| permutation-flips | 103.7 µs · 7680B · 128a | 103.4 µs · 7680B · 128a | 17.23 µs · 7680B · 128a | 6.02× | — | 1.891 ns · 0B · 0a | 568.8 µs · 292857B · 9856a | 235.2 µs · 78808B · 451a | 530.9 µs · 122504B · 765a | 498.5 µs · 111976B · 2368a | — | 1.032 µs · 528B · 13a |
| recursive-fib-20 | 580.8 µs · 0B · 0a | 582.1 µs · 0B · 0a | 47.49 µs · 0B · 0a | 12.2× | 42.82 µs · 8B · 1a | 21.57 µs · 0B · 0a | 1.95 ms · 319345B · 28655a | 2.161 ms · 704B · 2a | 3 ms · 4680B · 39a | 11.59 ms · 9807919B · 109494a | — | 10.83 ms · 8302667B · 192847a |
| recursive-fib-35 | 788.1 ms · 0B · 0a | 794.5 ms · 0B · 0a | 64.2 ms · 0B · 0a | 12.3× | 58.25 ms · 8B · 1a | 29.28 ms · 0B · 0a | 2.56 s · 312797392B · 39088168a | 2.947 s · 971008B · 3793a | 4.063 s · 375376B · 46373a | 15.88 s · 13378016240B · 149349952a | — | — |
| sieve | 15.24 µs · 1048B · 2a | 15.11 µs · 1048B · 2a | 954.2 ns · 1048B · 2a | 16× | 1.039 µs · 8B · 1a | 372.5 ns · 0B · 0a | 141.3 µs · 122504B · 1611a | 51.42 µs · 18416B · 44a | 83.76 µs · 1872B · 25a | 76.99 µs · 5704B · 30a | — | 81.66 µs · 4368B · 795a |
| sort-stress | 389.9 µs · 5136B · 512a | 372.5 µs · 5136B · 512a | 12.82 µs · 5136B · 512a | 30.4× | — | 5.371 µs · 1024B · 2a | 1.284 ms · 270945B · 19965a | 844.4 µs · 36568B · 365a | 1.809 ms · 49104B · 3621a | 1.783 ms · 23448B · 2034a | — | 933.7 µs · 17473B · 1708a |
| spectral-norm | 434.1 µs · 648B · 6a | 355.2 µs · 648B · 6a | 8.329 µs · 648B · 6a | 52.1× | — | 7.05 µs · 576B · 3a | 2.049 ms · 571371B · 54822a | 1.079 ms · 234784B · 925a | 2.464 ms · 275337B · 33729a | 4.678 ms · 2457135B · 52718a | — | 4.068 ms · 2448013B · 74233a |
| string-build | 599.7 µs · 85408B · 4107a | 591.3 µs · 85408B · 4107a | 538.3 µs · 85408B · 4107a | 1.11× | — | 365.7 µs · 855889B · 5001a | 2.457 ms · 2211274B · 36101a | 2.321 ms · 1078110B · 13859a | 3.186 ms · 1147381B · 26883a | 2.485 ms · 1326242B · 24469a | — | 3.113 ms · 2372773B · 41432a |
| string-compare | 1.006 ms · 21136B · 1284a | 1.004 ms · 21136B · 1284a | 217.7 µs · 21136B · 1284a | 4.62× | — | 63.7 µs · 9632B · 1585a | 1.667 ms · 296281B · 20528a | 1.121 ms · 59712B · 3431a | 2.344 ms · 50744B · 3848a | 1.825 ms · 209520B · 5520a | — | 2.367 ms · 503616B · 31846a |
| struct-tree-walk | 248.7 µs · 768B · 8a | 249.4 µs · 768B · 8a | 102.6 µs · 768B · 8a | 2.42× | — | 1.878 ns · 0B · 0a | 652.9 µs · 458379B · 5114a | 1.397 ms · 818512B · 11253a | 1.094 ms · 558960B · 6149a | 3.488 ms · 2570661B · 34797a | — | 1.17 µs · 600B · 17a |
| tail-ping-pong | 21.77 µs · 0B · 0a | 21.67 µs · 0B · 0a | 489.4 ns · 0B · 0a | 44.5× | — | 891.8 ns · 0B · 0a | 110.5 µs · 106112B · 2001a | 35.74 µs · 21856B · 85a | 109.6 µs · 13984B · 1726a | 116.8 µs · 14280B · 1731a | — | 544.8 µs · 348832B · 9016a |
| tail-sum | 21.59 µs · 0B · 0a | 21.68 µs · 0B · 0a | 673.6 ns · 0B · 0a | 32.1× | — | 303.1 ns · 0B · 0a | 109.8 µs · 106112B · 2001a | 35.96 µs · 21856B · 85a | 109.8 µs · 13984B · 1726a | 116.8 µs · 14280B · 1731a | — | 84.63 µs · 4608B · 1017a |
| typed-array-sum | 5.656 µs · 0B · 0a | 5.708 µs · 0B · 0a | 263.9 ns · 0B · 0a | 21.4× | 260.7 ns · 8B · 1a | 1.877 ns · 0B · 0a | 45.25 µs · 94208B · 513a | 8.282 µs · 4000B · 15a | 27.22 µs · 2080B · 238a | 17.02 µs · 2496B · 246a | — | — |
| xorshift-i64 | 104.9 µs · 18424B · 2046a | 105.1 µs · 18424B · 2046a | 1.341 µs · 18424B · 2046a | 78.2× | — | 357.2 ns · 0B · 0a | 109 µs · 107608B · 2188a | — | 1.005 ms · 447261B · 12736a | 422.7 µs · 199938B · 7772a | — | 101.9 µs · 13545B · 1317a |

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
