# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.546 µs · 0B · 0a | 8.534 µs · 0B · 0a | 5.26 µs · 0B · 0a | 1.62× | — | 2.166 µs · 1024B · 128a | 37.67 µs · 96289B · 388a | 17.42 µs · 14376B · 256a | 73.2 µs · 78016B · 770a | 14.36 µs · 5712B · 266a | — | 31.17 µs · 2308B · 276a |
| any-add-fused | 5.965 ms · 0B · 0a | 5.953 ms · 0B · 0a | 145.4 µs · 0B · 0a | 41× | — | 42.94 µs · 0B · 0a | — | — | — | — | — | 14.58 ms · 1600971B · 200021a |
| any-add-split | 8.332 ms · 0B · 0a | 5.952 ms · 0B · 0a | 146 µs · 0B · 0a | 57.1× | — | 42.9 µs · 0B · 0a | — | — | — | — | — | 14.58 ms · 1601011B · 200021a |
| async-gather | 210.3 µs · 97400B · 429a | 208.8 µs · 97400B · 429a | 217.6 µs · 104040B · 478a | 0.967× | — | 144.2 µs · 3373B · 66a | — | 2.393 ms · 7219468B · 3249a | 1.564 ms · 777248B · 9707a | 445.3 µs · 186106B · 4529a | — | 394.5 µs · 60320B · 2660a |
| binary-trees | 1.766 ms · 768B · 8a | 1.77 ms · 768B · 8a | 616 µs · 768B · 8a | 2.87× | — | 306.7 µs · 201936B · 8414a | 3.945 ms · 1468186B · 62877a | 10.72 ms · 6995672B · 92703a | 9.292 ms · 5198702B · 69052a | 28.21 ms · 19457581B · 280714a | — | 28.99 ms · 15128164B · 446106a |
| branch-tree | 994.6 ns · 0B · 0a | 21.85 ns · 0B · 0a | 109 ns · 0B · 0a | 9.12× | 631.8 ns · 16B · 1a | 160.6 ns · 0B · 0a | 48.03 µs · 95384B · 660a | 15.66 µs · 2464B · 9a | 26.5 µs · 1992B · 196a | 24.33 µs · 2168B · 203a | — | 20.7 µs · 1640B · 219a |
| channel-pingpong | 460.7 µs · 60600B · 2081a | 461.8 µs · 60600B · 2081a | 556.2 µs · 60600B · 2081a | 0.828× | — | 191.5 µs · 261B · 3a | — | — | — | — | — | 404.1 µs · 34961B · 3117a |
| checked-sum | 5.349 ms · 0B · 0a | 4.949 ms · 0B · 0a | 239.2 µs · 0B · 0a | 22.4× | — | 88.11 µs · 0B · 0a | 15.49 ms · 4090062B · 499991a | — | 31.11 ms · 4780627B · 597520a | 17.56 ms · 3982818B · 497781a | — | 16.2 ms · 1601012B · 200022a |
| closure-counter | 5.298 µs · 64B · 2a | 5.291 µs · 64B · 2a | 938.4 ns · 64B · 2a | 5.65× | — | 40.17 ns · 0B · 0a | 40.37 µs · 92272B · 261a | 13.03 µs · 151B · 3a | 19.01 µs · 1264B · 13a | 83.71 µs · 58312B · 659a | — | 88.66 µs · 35628B · 922a |
| coroutine-gen | 58.16 µs · 240B · 3a | 58.14 µs · 240B · 3a | 9.752 µs · 240B · 3a | 5.96× | — | 42.02 µs · 208B · 7a | — | 332 µs · 149936B · 649a | 627.6 µs · 330649B · 6719a | 204.7 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.8 µs · 672B · 6a | 156.5 µs · 688B · 6a | 48.74 µs · 672B · 6a | 3.16× | — | 90.29 µs · 400B · 13a | — | 764.8 µs · 299927B · 1300a | 3.116 ms · 1822979B · 27767a | 1.214 ms · 772901B · 14463a | — | — |
| fannkuch | 674.8 µs · 34608B · 1442a | 643.6 µs · 34608B · 1442a | 183.5 µs · 34608B · 1442a | 3.68× | — | 36.32 µs · 17280B · 720a | 2.006 ms · 456580B · 25621a | 1.561 ms · 443136B · 1460a | 20.51 ms · 14005346B · 164946a | 3.549 ms · 1367679B · 16944a | — | 4.703 ms · 2501437B · 88439a |
| fnv1a64 | 115 µs · 16400B · 2049a | 115.8 µs · 16400B · 2049a | 1.144 µs · 16400B · 2049a | 101× | — | 904 ns · 0B · 0a | 169 µs · 120808B · 3838a | — | 1.493 ms · 608277B · 18475a | 407.6 µs · 162921B · 7429a | — | 155.5 µs · 17282B · 2074a |
| host-call | 82.1 µs · 0B · 0a | 81.82 µs · 0B · 0a | 82.46 µs · 0B · 0a | 0.996× | — | 3.317 µs · 0B · 0a | 188.2 µs · 139264B · 3073a | 132.6 µs · 22536B · 1079a | 820.2 µs · 158049B · 14585a | 107.8 µs · 14920B · 1799a | — | 561.7 µs · 340632B · 9231a |
| i64-wide-fib | 26.94 ms · 2913456B · 364178a | 20.85 ms · 1942304B · 242785a | 681.5 µs · 16B · 1a | 39.5× | — | 239.6 µs · 0B · 0a | 23.34 µs · 90520B · 52a | — | 161.1 ms · 64193248B · 1942305a | 358.3 ms · 253473216B · 4248843a | — | 124.9 ms · 98686624B · 2138708a |
| indirect-recursive-fib | 1.009 ms · 0B · 0a | 1.012 ms · 0B · 0a | 60.6 µs · 0B · 0a | 16.7× | 98.99 µs · 8B · 1a | 34.86 µs · 0B · 0a | 2.069 ms · 319346B · 28655a | 1.956 ms · 703B · 2a | 2.466 ms · 4680B · 39a | 12.02 ms · 10158198B · 109494a | — | 24.2 ms · 13061331B · 394061a |
| iterative-fib | 938.3 ns · 0B · 0a | 934 ns · 0B · 0a | 97.56 ns · 0B · 0a | 9.62× | 86.88 ns · 8B · 1a | 11.92 ns · 0B · 0a | 25.76 µs · 90592B · 61a | 1.167 µs · 159B · 0a | 4.257 µs · 368B · 20a | 6.296 µs · 2448B · 88a | — | 6.238 µs · 944B · 81a |
| mandelbrot | 236.8 µs · 0B · 0a | 197.5 µs · 0B · 0a | 11.26 µs · 0B · 0a | 21× | — | 6.328 µs · 0B · 0a | 966.1 µs · 292345B · 25008a | 503.4 µs · 169408B · 661a | 8.515 ms · 5558662B · 104191a | 1.498 ms · 324978B · 23643a | — | 1.549 ms · 365396B · 22513a |
| map-churn | 2.617 ms · 786608B · 49a | 2.62 ms · 786608B · 49a | 723 µs · 786608B · 49a | 3.62× | — | 694.8 µs · 19024B · 5a | — | 11.86 ms · 7213779B · 6563a | 15.74 ms · 2369305B · 176707a | — | — | 52.47 ms · 24395168B · 725811a |
| map-items | 2.515 ms · 163232B · 4228a | 2.507 ms · 163232B · 4228a | 850.4 µs · 169984B · 4580a | 2.96× | — | 362.1 µs · 57584B · 929a | 6.645 ms · 4080458B · 69972a | — | 105.2 ms · 82247010B · 954373a | 7.425 ms · 3412855B · 134876a | — | 7.398 ms · 1747178B · 139270a |
| map-iter | 1.937 ms · 58320B · 101a | 1.937 ms · 58320B · 101a | 287.2 µs · 58320B · 101a | 6.74× | — | 551.2 µs · 19024B · 5a | — | 12.26 ms · 6177867B · 26325a | 23.79 ms · 13957114B · 201529a | — | — | 6.019 ms · 972941B · 93724a |
| map-ops | 64.45 µs · 12976B · 4a | 64.59 µs · 12976B · 4a | 12.54 µs · 12976B · 4a | 5.14× | — | 11.54 µs · 4904B · 3a | — | 284.1 µs · 114327B · 198a | 384.5 µs · 66728B · 4078a | — | — | 1.133 ms · 501525B · 15813a |
| map-string | 6.694 ms · 174184B · 9244a | 6.686 ms · 174184B · 9244a | 1.999 ms · 484544B · 11537a | 3.35× | — | 1.12 ms · 52632B · 2112a | 8.213 ms · 1463603B · 126292a | 9.505 ms · 967152B · 9917a | 16.26 ms · 590605B · 59508a | 8.877 ms · 1037376B · 80210a | — | 9.441 ms · 1281238B · 94104a |
| mat-mul | 325.9 µs · 6216B · 6a | 327.2 µs · 6216B · 6a | 9.2 µs · 6216B · 6a | 35.4× | — | 5.836 µs · 6144B · 3a | 1.373 ms · 431715B · 34871a | 685.2 µs · 143168B · 478a | 1.218 ms · 61304B · 537a | 1.473 ms · 90712B · 9350a | — | 932.7 µs · 36615B · 6036a |
| n-body | 513.1 µs · 504B · 14a | 428.8 µs · 504B · 14a | 18.98 µs · 504B · 14a | 27× | — | 7.371 µs · 0B · 0a | 1.467 ms · 386898B · 35892a | 1.237 ms · 258913B · 2002a | 3.315 ms · 658436B · 81545a | 2.416 ms · 382714B · 34975a | — | 1.758 ms · 445463B · 20669a |
| n-queens | 290.6 µs · 120B · 6a | 334.6 µs · 120B · 6a | 31.24 µs · 120B · 6a | 9.3× | — | 6.048 µs · 0B · 0a | 942.4 µs · 234865B · 17784a | 573.5 µs · 14423B · 63a | 1.099 ms · 7424B · 35a | 1.452 ms · 410346B · 5147a | — | 2.027 ms · 765999B · 33371a |
| naive-checksum | 195.3 µs · 0B · 0a | 111.8 µs · 0B · 0a | 8.725 µs · 0B · 0a | 22.4× | — | 2.763 µs · 0B · 0a | 618.8 µs · 235753B · 18206a | 490.4 µs · 174767B · 682a | 861 µs · 155640B · 19402a | 771.5 µs · 163817B · 20409a | — | 314 µs · 8977B · 2071a |
| parallel-fanout | 2.462 ms · 30280B · 461a | 2.452 ms · 30336B · 461a | 365.3 µs · 30280B · 461a | 6.74× | — | 264.9 µs · 432B · 10a | 39.47 ms · 10262782B · 1271576a | 30.38 ms · 12562176B · 49071a | 53.21 ms · 10460917B · 1307575a | 46.28 ms · 10461931B · 1307592a | — | 9.95 ms · 1056067B · 262412a |
| permutation-flips | 108.7 µs · 7680B · 128a | 107.5 µs · 7680B · 128a | 15.87 µs · 7680B · 128a | 6.85× | — | 1.883 ns · 0B · 0a | 571 µs · 292857B · 9856a | 240.3 µs · 78808B · 451a | 538 µs · 122504B · 765a | 493.9 µs · 111976B · 2368a | — | 1.024 µs · 528B · 13a |
| recursive-fib-20 | 616 µs · 0B · 0a | 620.5 µs · 0B · 0a | 47.18 µs · 0B · 0a | 13.1× | 42.82 µs · 8B · 1a | 21.41 µs · 0B · 0a | 1.943 ms · 319345B · 28655a | 2.172 ms · 704B · 2a | 2.973 ms · 4680B · 39a | 11.91 ms · 9807912B · 109494a | — | 10.64 ms · 8302722B · 192848a |
| recursive-fib-35 | 836.9 ms · 0B · 0a | 842.6 ms · 0B · 0a | 63.96 ms · 0B · 0a | 13.1× | 58.28 ms · 8B · 1a | 29.04 ms · 0B · 0a | 2.584 s · 312797328B · 39088167a | 2.949 s · 971008B · 3793a | 4.052 s · 375360B · 46373a | 16.19 s · 13378014816B · 149349946a | — | — |
| sieve | 15.76 µs · 1048B · 2a | 15.76 µs · 1048B · 2a | 989.5 ns · 1048B · 2a | 15.9× | 1.046 µs · 8B · 1a | 352.2 ns · 0B · 0a | 146 µs · 122504B · 1611a | 52 µs · 18416B · 44a | 85.27 µs · 1872B · 25a | 79.06 µs · 5704B · 30a | — | 81.67 µs · 4368B · 795a |
| sort-stress | 414.9 µs · 5136B · 512a | 380.7 µs · 5136B · 512a | 12.8 µs · 5136B · 512a | 32.4× | — | 5.896 µs · 1024B · 2a | 1.288 ms · 270945B · 19965a | 849.8 µs · 36568B · 365a | 1.802 ms · 49104B · 3621a | 1.793 ms · 23448B · 2034a | — | 928 µs · 17474B · 1708a |
| spectral-norm | 445 µs · 648B · 6a | 356.4 µs · 648B · 6a | 8.325 µs · 648B · 6a | 53.5× | — | 7.087 µs · 576B · 3a | 2.073 ms · 571371B · 54822a | 1.106 ms · 234784B · 925a | 2.467 ms · 275337B · 33729a | 4.782 ms · 2457137B · 52718a | — | 4.202 ms · 2448011B · 74233a |
| string-build | 631.3 µs · 85408B · 4107a | 620.8 µs · 85408B · 4107a | 522.8 µs · 85408B · 4107a | 1.21× | — | 461.4 µs · 855890B · 5001a | 2.451 ms · 2211271B · 36101a | 2.38 ms · 1078110B · 13859a | 3.333 ms · 1147384B · 26883a | 2.585 ms · 1326243B · 24469a | — | 3.234 ms · 2372792B · 41432a |
| string-compare | 1.035 ms · 21136B · 1284a | 1.029 ms · 21136B · 1284a | 204.1 µs · 21136B · 1284a | 5.07× | — | 63.87 µs · 9632B · 1585a | 1.704 ms · 296281B · 20528a | 1.139 ms · 59712B · 3431a | 2.355 ms · 50744B · 3848a | 1.865 ms · 209521B · 5520a | — | 2.437 ms · 503607B · 31846a |
| struct-tree-walk | 271.1 µs · 768B · 8a | 271.3 µs · 768B · 8a | 111.2 µs · 768B · 8a | 2.44× | — | 1.911 ns · 0B · 0a | 671 µs · 458379B · 5114a | 1.427 ms · 818511B · 11253a | 1.121 ms · 558961B · 6149a | 3.517 ms · 2570664B · 34797a | — | 1.233 µs · 600B · 17a |
| tail-ping-pong | 22.15 µs · 0B · 0a | 22.11 µs · 0B · 0a | 476.7 ns · 0B · 0a | 46.5× | — | 900.3 ns · 0B · 0a | 113.7 µs · 106112B · 2001a | 37.37 µs · 21856B · 85a | 112.2 µs · 13984B · 1726a | 117.8 µs · 14280B · 1731a | — | 558.8 µs · 348832B · 9016a |
| tail-sum | 22.05 µs · 0B · 0a | 22.13 µs · 0B · 0a | 678.9 ns · 0B · 0a | 32.5× | — | 301.5 ns · 0B · 0a | 112.2 µs · 106112B · 2001a | 36.89 µs · 21856B · 85a | 112.1 µs · 13984B · 1726a | 118.2 µs · 14280B · 1731a | — | 84.95 µs · 4608B · 1017a |
| typed-array-sum | 6.017 µs · 0B · 0a | 6 µs · 0B · 0a | 284.9 ns · 0B · 0a | 21.1× | 267.4 ns · 8B · 1a | 1.878 ns · 0B · 0a | 46.45 µs · 94208B · 513a | 8.479 µs · 4000B · 15a | 27.22 µs · 2080B · 238a | 17.82 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.5 µs · 18424B · 2046a | 106.3 µs · 18424B · 2046a | 1.443 µs · 18424B · 2046a | 74.5× | — | 362.2 ns · 0B · 0a | 106.9 µs · 107608B · 2188a | — | 1.023 ms · 447267B · 12736a | 440 µs · 199938B · 7772a | — | 103.3 µs · 13545B · 1317a |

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
