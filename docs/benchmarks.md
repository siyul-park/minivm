# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.292 µs · 0B · 0a | 6.307 µs · 0B · 0a | 3.894 µs · 0B · 0a | 1.62× | — | 1.909 µs · 1024B · 128a | 26.43 µs · 96288B · 388a | 13.54 µs · 14376B · 256a | 54.63 µs · 78016B · 770a | 10.64 µs · 5712B · 266a | — | 23.16 µs · 2308B · 276a |
| any-add-fused | 4.512 ms · 0B · 0a | 4.461 ms · 0B · 0a | 118.4 µs · 0B · 0a | 38.1× | — | 31.43 µs · 0B · 0a | — | — | — | — | — | 9.855 ms · 1600920B · 200021a |
| any-add-split | 6.188 ms · 0B · 0a | 4.459 ms · 0B · 0a | 116.1 µs · 0B · 0a | 53.3× | — | 31.45 µs · 0B · 0a | — | — | — | — | — | 9.874 ms · 1600923B · 200021a |
| binary-trees | 1.197 ms · 768B · 8a | 1.19 ms · 768B · 8a | 446.1 µs · 768B · 8a | 2.68× | — | 230.4 µs · 201936B · 8414a | 2.951 ms · 1468184B · 62877a | 8.305 ms · 6995672B · 92703a | 8.076 ms · 5198722B · 69052a | 21.93 ms · 19457721B · 280715a | — | 21.91 ms · 15128161B · 446106a |
| branch-tree | 820.7 ns · 0B · 0a | 11.87 ns · 0B · 0a | 71.58 ns · 0B · 0a | 11.5× | 641.6 ns · 16B · 1a | 109.8 ns · 0B · 0a | 34.96 µs · 95384B · 660a | 11.18 µs · 2464B · 9a | 19.13 µs · 1992B · 196a | 17.07 µs · 2168B · 203a | — | 14.55 µs · 1640B · 219a |
| checked-sum | 3.941 ms · 0B · 0a | 3.674 ms · 0B · 0a | 255.3 µs · 0B · 0a | 15.4× | — | 70.34 µs · 0B · 0a | 12.58 ms · 4090062B · 499991a | — | 22.99 ms · 4780613B · 597520a | 13.16 ms · 3982825B · 497781a | — | 10.91 ms · 1600972B · 200022a |
| closure-counter | 4.435 µs · 64B · 2a | 4.436 µs · 64B · 2a | 675.2 ns · 64B · 2a | 6.57× | — | 54.06 ns · 0B · 0a | 30.79 µs · 92272B · 261a | 11.17 µs · 151B · 3a | 14.04 µs · 1264B · 13a | 56.6 µs · 58312B · 659a | — | 68.55 µs · 35628B · 922a |
| coroutine-gen | 43.2 µs · 128B · 2a | 43.38 µs · 128B · 2a | 43.18 µs · 128B · 2a | 1× | — | 43.22 µs · 208B · 7a | — | 237.7 µs · 149936B · 649a | 435.5 µs · 330649B · 6719a | 142.6 µs · 91800B · 3646a | — | — |
| fannkuch | 528.6 µs · 34608B · 1442a | 484.4 µs · 34608B · 1442a | 145.5 µs · 34608B · 1442a | 3.63× | — | 25.52 µs · 17280B · 720a | 1.562 ms · 456578B · 25621a | 1.206 ms · 443136B · 1460a | 14.43 ms · 14005345B · 164946a | 2.465 ms · 1367678B · 16944a | — | 3.421 ms · 2501441B · 88439a |
| fnv1a64 | 85.92 µs · 16400B · 2049a | 85.89 µs · 16400B · 2049a | 1.123 µs · 16400B · 2049a | 76.5× | — | 953.5 ns · 0B · 0a | 123.8 µs · 120808B · 3838a | — | 1.098 ms · 608259B · 18475a | 277 µs · 162921B · 7429a | — | 104.8 µs · 17282B · 2074a |
| host-call | 59.67 µs · 0B · 0a | 59.88 µs · 0B · 0a | 59.7 µs · 0B · 0a | 0.999× | — | 3.516 µs · 0B · 0a | 134.9 µs · 139264B · 3073a | 96.2 µs · 22536B · 1079a | 559.4 µs · 158049B · 14585a | 77.94 µs · 14920B · 1799a | — | 406.4 µs · 340635B · 9231a |
| i64-wide-fib | 18.11 ms · 2913440B · 364178a | 13.58 ms · 1942304B · 242785a | 473.1 µs · 16B · 1a | 38.3× | — | 246.1 µs · 0B · 0a | 18.18 µs · 90520B · 52a | — | 114.8 ms · 64193360B · 1942305a | 259.9 ms · 253472832B · 4248841a | — | 93.47 ms · 98686588B · 2138708a |
| indirect-recursive-fib | 745.9 µs · 0B · 0a | 738 µs · 0B · 0a | 42.69 µs · 0B · 0a | 17.5× | 80.55 µs · 8B · 1a | 29.23 µs · 0B · 0a | 1.454 ms · 319346B · 28655a | 1.596 ms · 704B · 2a | 1.795 ms · 4680B · 39a | 8.65 ms · 10158190B · 109494a | — | 17.9 ms · 13061334B · 394061a |
| iterative-fib | 705.6 ns · 0B · 0a | 702.2 ns · 0B · 0a | 59.64 ns · 0B · 0a | 11.8× | 78.24 ns · 8B · 1a | 12.22 ns · 0B · 0a | 19.03 µs · 90592B · 61a | 865.5 ns · 160B · 0a | 3.226 µs · 368B · 20a | 4.401 µs · 2448B · 88a | — | 4.272 µs · 944B · 81a |
| mandelbrot | 183.7 µs · 0B · 0a | 152.5 µs · 0B · 0a | 10.51 µs · 0B · 0a | 17.5× | — | 6.344 µs · 0B · 0a | 749.7 µs · 292345B · 25008a | 370.8 µs · 169408B · 661a | 6.082 ms · 5558652B · 104191a | 1.103 ms · 324978B · 23643a | — | 952.6 µs · 365397B · 22513a |
| map-churn | 1.934 ms · 786608B · 49a | 1.937 ms · 786608B · 49a | 553.6 µs · 786608B · 49a | 3.49× | — | 535.8 µs · 19024B · 5a | — | 8.996 ms · 7213800B · 6563a | 11.4 ms · 2369292B · 176707a | — | — | 40.14 ms · 24395140B · 725811a |
| map-iter | 2.229 ms · 249040B · 24645a | 2.225 ms · 249040B · 24645a | 2.192 ms · 249040B · 24645a | 1.02× | — | 390.7 µs · 19024B · 5a | — | 9.198 ms · 6177856B · 26325a | 16.4 ms · 13957117B · 201529a | — | — | 4.389 ms · 972921B · 93724a |
| map-ops | 50.37 µs · 12976B · 4a | 50.29 µs · 12976B · 4a | 10.25 µs · 12976B · 4a | 4.91× | — | 8.516 µs · 4904B · 3a | — | 210.4 µs · 114328B · 198a | 276.4 µs · 66728B · 4078a | — | — | 828.6 µs · 501513B · 15813a |
| map-string | 5.015 ms · 174184B · 9244a | 5.007 ms · 174184B · 9244a | 1.436 ms · 429136B · 10358a | 3.49× | — | 839.7 µs · 52632B · 2112a | 6.414 ms · 1463612B · 126292a | 7.42 ms · 967098B · 9916a | 11.96 ms · 590596B · 59508a | 6.294 ms · 1037294B · 80209a | — | 6.621 ms · 1281206B · 94103a |
| mat-mul | 243.9 µs · 6216B · 6a | 243.9 µs · 6216B · 6a | 7.166 µs · 6216B · 6a | 34× | — | 4.218 µs · 6144B · 3a | 1.05 ms · 431714B · 34871a | 494.7 µs · 143168B · 478a | 865.6 µs · 61304B · 537a | 1.048 ms · 90713B · 9350a | — | 618.8 µs · 36614B · 6036a |
| n-body | 388.5 µs · 504B · 14a | 324.2 µs · 504B · 14a | 14.44 µs · 504B · 14a | 26.9× | — | 5.805 µs · 0B · 0a | 1.115 ms · 386898B · 35892a | 841.8 µs · 258913B · 2002a | 2.346 ms · 658436B · 81545a | 1.866 ms · 382714B · 34975a | — | 1.175 ms · 445462B · 20669a |
| n-queens | 221.9 µs · 120B · 6a | 253 µs · 120B · 6a | 22.69 µs · 120B · 6a | 9.78× | — | 4.296 µs · 0B · 0a | 740.7 µs · 234865B · 17784a | 431.1 µs · 14423B · 63a | 827.9 µs · 7424B · 35a | 1.051 ms · 410346B · 5147a | — | 1.393 ms · 766006B · 33371a |
| naive-checksum | 153.4 µs · 0B · 0a | 90.05 µs · 0B · 0a | 10.16 µs · 0B · 0a | 15.1× | — | 2.576 µs · 0B · 0a | 477.1 µs · 235753B · 18206a | 384.3 µs · 174768B · 682a | 632.7 µs · 155640B · 19402a | 582.7 µs · 163817B · 20409a | — | 229.2 µs · 8976B · 2071a |
| permutation-flips | 84.85 µs · 7680B · 128a | 85.56 µs · 7680B · 128a | 14.07 µs · 7680B · 128a | 6.03× | — | 2.058 ns · 0B · 0a | 426.7 µs · 292857B · 9856a | 179.2 µs · 78808B · 451a | 384.9 µs · 122504B · 765a | 368 µs · 111976B · 2368a | — | 747.2 ns · 528B · 13a |
| recursive-fib-20 | 421.2 µs · 0B · 0a | 437.1 µs · 0B · 0a | 31.1 µs · 0B · 0a | 13.5× | 43.16 µs · 8B · 1a | 22.58 µs · 0B · 0a | 1.404 ms · 319345B · 28655a | 1.597 ms · 704B · 2a | 1.963 ms · 4680B · 39a | 8.53 ms · 9807923B · 109494a | — | 7.967 ms · 8302711B · 192848a |
| recursive-fib-35 | 576.5 ms · 0B · 0a | 592.2 ms · 0B · 0a | 42.77 ms · 0B · 0a | 13.5× | 58.81 ms · 8B · 1a | 30.84 ms · 0B · 0a | 1.935 s · 312797296B · 39088167a | 2.214 s · 971008B · 3793a | 2.677 s · 375360B · 46373a | 11.63 s · 13378019280B · 149349964a | — | — |
| sieve | 13.02 µs · 1048B · 2a | 12.07 µs · 1048B · 2a | 705.1 ns · 1048B · 2a | 18.5× | 708.1 ns · 8B · 1a | 288.2 ns · 0B · 0a | 103.6 µs · 122504B · 1611a | 39.45 µs · 18416B · 44a | 61.44 µs · 1872B · 25a | 56.48 µs · 5704B · 30a | — | 56.02 µs · 4368B · 795a |
| sort-stress | 311.5 µs · 5136B · 512a | 292.8 µs · 5136B · 512a | 9.374 µs · 5136B · 512a | 33.2× | — | 4.194 µs · 1024B · 2a | 1.007 ms · 270945B · 19965a | 658.5 µs · 36567B · 365a | 1.256 ms · 49104B · 3621a | 1.305 ms · 23448B · 2034a | — | 663.4 µs · 17474B · 1708a |
| spectral-norm | 330.3 µs · 648B · 6a | 275.4 µs · 648B · 6a | 8.976 µs · 648B · 6a | 36.8× | — | 3.92 µs · 576B · 3a | 1.537 ms · 571371B · 54822a | 833.5 µs · 234784B · 925a | 1.851 ms · 275337B · 33729a | 3.439 ms · 2457136B · 52718a | — | 2.935 ms · 2447998B · 74233a |
| string-build | 458.4 µs · 85408B · 4107a | 443.8 µs · 85408B · 4107a | 370.8 µs · 85408B · 4107a | 1.24× | — | 290.9 µs · 855891B · 5001a | 1.754 ms · 2211276B · 36101a | 1.764 ms · 1078111B · 13859a | 2.332 ms · 1147382B · 26883a | 1.738 ms · 1326243B · 24469a | — | 2.129 ms · 2372775B · 41432a |
| string-compare | 780.3 µs · 21136B · 1284a | 784.3 µs · 21136B · 1284a | 154.8 µs · 21136B · 1284a | 5.04× | — | 53.79 µs · 9632B · 1585a | 1.296 ms · 296281B · 20528a | 865.8 µs · 59711B · 3431a | 1.709 ms · 50744B · 3848a | 1.34 ms · 209521B · 5520a | — | 1.606 ms · 503605B · 31846a |
| struct-tree-walk | 176.9 µs · 768B · 8a | 176.9 µs · 768B · 8a | 82.2 µs · 768B · 8a | 2.15× | — | 2.068 ns · 0B · 0a | 527.3 µs · 458378B · 5114a | 1.086 ms · 818512B · 11253a | 836.4 µs · 558960B · 6149a | 2.646 ms · 2570666B · 34797a | — | 850.5 ns · 600B · 17a |
| tail-ping-pong | 16.14 µs · 0B · 0a | 16.3 µs · 0B · 0a | 428.3 ns · 0B · 0a | 37.7× | — | 788.2 ns · 0B · 0a | 81.77 µs · 106112B · 2001a | 26.62 µs · 21856B · 85a | 84.43 µs · 13984B · 1726a | 90.45 µs · 14280B · 1731a | — | 382.3 µs · 348832B · 9016a |
| tail-sum | 16.21 µs · 0B · 0a | 16.27 µs · 0B · 0a | 594.9 ns · 0B · 0a | 27.2× | — | 323.8 ns · 0B · 0a | 82.86 µs · 106112B · 2001a | 26.79 µs · 21856B · 85a | 82.89 µs · 13984B · 1726a | 91.5 µs · 14280B · 1731a | — | 58.68 µs · 4608B · 1017a |
| typed-array-sum | 4.404 µs · 0B · 0a | 4.432 µs · 0B · 0a | 224.4 ns · 0B · 0a | 19.6× | 185.2 ns · 8B · 1a | 2.065 ns · 0B · 0a | 34.24 µs · 94208B · 513a | 6.152 µs · 4000B · 15a | 19.66 µs · 2080B · 238a | 13.08 µs · 2496B · 246a | — | — |
| xorshift-i64 | 77.13 µs · 18424B · 2046a | 75.48 µs · 18424B · 2046a | 1.116 µs · 18424B · 2046a | 69.1× | — | 350 ns · 0B · 0a | 78.16 µs · 107608B · 2188a | — | 722.7 µs · 447256B · 12735a | 302 µs · 199937B · 7772a | — | 67.13 µs · 13545B · 1317a |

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
