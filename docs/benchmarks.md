# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.8 µs · 0B · 0a | 6.779 µs · 0B · 0a | 3.923 µs · 0B · 0a | 1.73× | — | 1.852 µs · 1024B · 128a | 27.17 µs · 96288B · 388a | 13.44 µs · 14376B · 256a | 53.97 µs · 78016B · 770a | 10.54 µs · 5712B · 266a | — | 23.19 µs · 2308B · 276a |
| binary-trees | 1.355 ms · 768B · 8a | 1.35 ms · 768B · 8a | 430.9 µs · 768B · 8a | 3.14× | — | 222.4 µs · 201936B · 8414a | 2.929 ms · 1468186B · 62877a | 8.295 ms · 6995673B · 92703a | 6.798 ms · 5198695B · 69052a | 20.73 ms · 19457578B · 280714a | — | 22.29 ms · 15128210B · 446106a |
| branch-tree | 1.019 µs · 0B · 0a | 15.38 ns · 0B · 0a | 73.17 ns · 0B · 0a | 13.9× | 641.8 ns · 16B · 1a | 109.6 ns · 0B · 0a | 34.55 µs · 95384B · 660a | 11.1 µs · 2463B · 9a | 20.18 µs · 1992B · 196a | 17.15 µs · 2168B · 203a | — | 14.5 µs · 1640B · 219a |
| closure-counter | 4.644 µs · 64B · 2a | 4.659 µs · 64B · 2a | 668.6 ns · 64B · 2a | 6.95× | — | 42.97 ns · 0B · 0a | 30.31 µs · 92272B · 261a | 11.09 µs · 151B · 3a | 14.69 µs · 1264B · 13a | 56.09 µs · 58312B · 659a | — | 67.55 µs · 35628B · 922a |
| coroutine-gen | 58.67 µs · 128B · 2a | 58.75 µs · 128B · 2a | 58.71 µs · 128B · 2a | 0.999× | — | 43.3 µs · 208B · 7a | — | 234.6 µs · 149936B · 649a | 426.6 µs · 330649B · 6719a | 140.1 µs · 91800B · 3646a | — | — |
| fannkuch | 612.7 µs · 34608B · 1442a | 615.2 µs · 34608B · 1442a | 151.1 µs · 34608B · 1442a | 4.05× | — | 25.02 µs · 17280B · 720a | 1.546 ms · 456578B · 25621a | 1.183 ms · 443136B · 1460a | 14.43 ms · 14005332B · 164946a | 2.446 ms · 1367676B · 16944a | — | 3.363 ms · 2501442B · 88439a |
| fnv1a64 | 89.38 µs · 16400B · 2049a | 88.51 µs · 16400B · 2049a | 1.146 µs · 16400B · 2049a | 78× | — | 953.3 ns · 0B · 0a | 122.9 µs · 120808B · 3838a | — | 1.045 ms · 608259B · 18475a | 264.7 µs · 162921B · 7429a | — | 103.7 µs · 17282B · 2074a |
| host-call | 322 µs · 41752B · 3080a | 328.6 µs · 41752B · 3080a | 320.1 µs · 41752B · 3080a | 1.01× | — | 3.516 µs · 0B · 0a | 124.5 µs · 139264B · 3073a | 93.28 µs · 22536B · 1079a | 527 µs · 158049B · 14585a | 76.88 µs · 14920B · 1799a | — | 399.8 µs · 340634B · 9231a |
| i64-wide-fib | 18.88 ms · 2913440B · 364178a | 14.18 ms · 1942304B · 242785a | 456.6 µs · 16B · 1a | 41.4× | — | 249.9 µs · 0B · 0a | 18.14 µs · 90520B · 52a | — | 109.8 ms · 64193354B · 1942305a | 250.1 ms · 253472912B · 4248841a | — | 91.65 ms · 98686620B · 2138708a |
| indirect-recursive-fib | 879.4 µs · 0B · 0a | 880.8 µs · 0B · 0a | 42.68 µs · 0B · 0a | 20.6× | 80.34 µs · 8B · 1a | 29.27 µs · 0B · 0a | 1.479 ms · 319345B · 28655a | 1.597 ms · 704B · 2a | 1.903 ms · 4680B · 39a | 8.476 ms · 10158192B · 109494a | — | 17.43 ms · 13061328B · 394061a |
| iterative-fib | 868.5 ns · 0B · 0a | 817.2 ns · 0B · 0a | 71.44 ns · 0B · 0a | 12.2× | 77.81 ns · 8B · 1a | 12.22 ns · 0B · 0a | 18.45 µs · 90592B · 61a | 869.7 ns · 159B · 0a | 3.446 µs · 368B · 20a | 4.362 µs · 2448B · 88a | — | 4.242 µs · 944B · 81a |
| mandelbrot | 222.3 µs · 0B · 0a | 186.2 µs · 0B · 0a | 10.5 µs · 0B · 0a | 21.2× | — | 6.332 µs · 0B · 0a | 753.8 µs · 292345B · 25008a | 364.1 µs · 169408B · 661a | 5.941 ms · 5558655B · 104191a | 1.091 ms · 324978B · 23643a | — | 957.4 µs · 365397B · 22513a |
| map-ops | 54.55 µs · 8816B · 3a | 54.38 µs · 8816B · 3a | 9.965 µs · 8816B · 3a | 5.47× | — | 8.467 µs · 4904B · 3a | — | 210.3 µs · 114327B · 198a | 272.8 µs · 66728B · 4078a | — | — | 800 µs · 501521B · 15813a |
| mat-mul | 280.8 µs · 6216B · 6a | 280.3 µs · 6216B · 6a | 7.23 µs · 6216B · 6a | 38.8× | — | 4.143 µs · 6144B · 3a | 1.043 ms · 431715B · 34871a | 497 µs · 143168B · 478a | 857.3 µs · 61304B · 537a | 1.051 ms · 90712B · 9350a | — | 615.7 µs · 36612B · 6036a |
| n-body | 446.9 µs · 504B · 14a | 415.8 µs · 504B · 14a | 14.57 µs · 504B · 14a | 30.7× | — | 5.803 µs · 0B · 0a | 1.106 ms · 386898B · 35892a | 842.1 µs · 258913B · 2002a | 2.309 ms · 658436B · 81545a | 1.741 ms · 382714B · 34975a | — | 1.172 ms · 445460B · 20669a |
| n-queens | 349 µs · 120B · 6a | 338.6 µs · 120B · 6a | 22.84 µs · 120B · 6a | 15.3× | — | 4.335 µs · 0B · 0a | 745.7 µs · 234865B · 17784a | 431 µs · 14423B · 63a | 854.9 µs · 7424B · 35a | 1.044 ms · 410346B · 5147a | — | 1.384 ms · 765997B · 33371a |
| naive-checksum | 193.6 µs · 0B · 0a | 110.7 µs · 0B · 0a | 10.13 µs · 0B · 0a | 19.1× | — | 2.575 µs · 0B · 0a | 471.7 µs · 235753B · 18206a | 384.2 µs · 174768B · 682a | 633 µs · 155640B · 19402a | 564.2 µs · 163816B · 20409a | — | 228.8 µs · 8977B · 2071a |
| permutation-flips | 98.23 µs · 7680B · 128a | 98.41 µs · 7680B · 128a | 14.56 µs · 7680B · 128a | 6.75× | — | 2.049 ns · 0B · 0a | 423.8 µs · 292858B · 9856a | 176.4 µs · 78808B · 451a | 392.2 µs · 122504B · 765a | 367 µs · 111976B · 2368a | — | 745.1 ns · 528B · 13a |
| recursive-fib-20 | 521.9 µs · 0B · 0a | 523.7 µs · 0B · 0a | 30.96 µs · 0B · 0a | 16.9× | 43.17 µs · 8B · 1a | 22.8 µs · 0B · 0a | 1.426 ms · 319346B · 28655a | 1.598 ms · 704B · 2a | 1.965 ms · 4680B · 39a | 8.443 ms · 9807917B · 109494a | — | 7.69 ms · 8302676B · 192847a |
| recursive-fib-35 | 713.8 ms · 0B · 0a | 716.1 ms · 0B · 0a | 42.44 ms · 0B · 0a | 16.8× | 58.8 ms · 8B · 1a | 31.04 ms · 0B · 0a | 1.882 s · 312797312B · 39088167a | 2.175 s · 971008B · 3793a | 2.791 s · 375376B · 46373a | 11.42 s · 13378021488B · 149349984a | — | — |
| sieve | 16.52 µs · 1048B · 2a | 16.61 µs · 1048B · 2a | 747.2 ns · 1048B · 2a | 22.1× | 714 ns · 8B · 1a | 296 ns · 0B · 0a | 102.3 µs · 122504B · 1611a | 39.91 µs · 18416B · 44a | 64.3 µs · 1872B · 25a | 56.53 µs · 5704B · 30a | — | 56.59 µs · 4368B · 795a |
| sort-stress | 387.1 µs · 5136B · 512a | 399.9 µs · 5136B · 512a | 9.517 µs · 5136B · 512a | 40.7× | — | 4.194 µs · 1024B · 2a | 994.1 µs · 270945B · 19965a | 657.8 µs · 36568B · 365a | 1.303 ms · 49104B · 3621a | 1.309 ms · 23448B · 2034a | — | 667.3 µs · 17473B · 1708a |
| spectral-norm | 387.5 µs · 648B · 6a | 338.8 µs · 648B · 6a | 8.884 µs · 648B · 6a | 43.6× | — | 3.937 µs · 576B · 3a | 1.509 ms · 571371B · 54822a | 854.7 µs · 234784B · 925a | 1.874 ms · 275337B · 33729a | 3.373 ms · 2457136B · 52718a | — | 2.943 ms · 2447999B · 74233a |
| string-build | 532.5 µs · 85408B · 4107a | 526.1 µs · 85408B · 4107a | 363.5 µs · 85408B · 4107a | 1.47× | — | 297.6 µs · 855891B · 5001a | 1.768 ms · 2211272B · 36101a | 1.685 ms · 1078111B · 13859a | 2.318 ms · 1147383B · 26883a | 1.73 ms · 1326244B · 24469a | — | 2.1 ms · 2372774B · 41432a |
| string-compare | 832.1 µs · 21136B · 1284a | 839.8 µs · 21136B · 1284a | 163.9 µs · 21136B · 1284a | 5.08× | — | 53.82 µs · 9632B · 1585a | 1.277 ms · 296281B · 20528a | 868.3 µs · 59712B · 3431a | 1.753 ms · 50744B · 3848a | 1.331 ms · 209521B · 5520a | — | 1.585 ms · 503604B · 31846a |
| struct-tree-walk | 196.8 µs · 768B · 8a | 198.2 µs · 768B · 8a | 80.62 µs · 768B · 8a | 2.44× | — | 2.056 ns · 0B · 0a | 524.3 µs · 458379B · 5114a | 1.081 ms · 818512B · 11253a | 850.9 µs · 558961B · 6149a | 2.578 ms · 2570663B · 34797a | — | 864.6 ns · 600B · 17a |
| tail-ping-pong | 23.36 µs · 0B · 0a | 23.46 µs · 0B · 0a | 432.7 ns · 0B · 0a | 54× | — | 788.1 ns · 0B · 0a | 81.09 µs · 106112B · 2001a | 26.83 µs · 21856B · 85a | 86.12 µs · 13984B · 1726a | 90.54 µs · 14280B · 1731a | — | 388.8 µs · 348832B · 9016a |
| tail-sum | 23.68 µs · 0B · 0a | 23.54 µs · 0B · 0a | 589.6 ns · 0B · 0a | 40.2× | — | 323.8 ns · 0B · 0a | 81.56 µs · 106112B · 2001a | 26.44 µs · 21856B · 85a | 85.95 µs · 13984B · 1726a | 90.33 µs · 14280B · 1731a | — | 58.81 µs · 4608B · 1017a |
| typed-array-sum | 5.747 µs · 0B · 0a | 5.75 µs · 0B · 0a | 235.8 ns · 0B · 0a | 24.4× | 186.7 ns · 8B · 1a | 2.054 ns · 0B · 0a | 33.81 µs · 94208B · 513a | 6.097 µs · 4000B · 15a | 20.86 µs · 2080B · 238a | 13.15 µs · 2496B · 246a | — | — |
| xorshift-i64 | 80.28 µs · 18424B · 2046a | 81.61 µs · 18424B · 2046a | 1.121 µs · 18424B · 2046a | 71.6× | — | 357.1 ns · 0B · 0a | 76.94 µs · 107608B · 2188a | — | 687.2 µs · 447252B · 12735a | 287.8 µs · 199938B · 7772a | — | 67.91 µs · 13545B · 1317a |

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
