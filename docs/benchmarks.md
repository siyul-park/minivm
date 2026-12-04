# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.417 µs · 0B · 0a | 8.392 µs · 0B · 0a | 5.284 µs · 0B · 0a | 1.59× | — | 2.251 µs · 1024B · 128a | 38.41 µs · 96289B · 388a | 17.66 µs · 14376B · 256a | 70.41 µs · 78016B · 770a | 14.51 µs · 5712B · 266a | — | 31.23 µs · 2308B · 276a |
| any-add-fused | 5.779 ms · 0B · 0a | 5.755 ms · 0B · 0a | 145.7 µs · 0B · 0a | 39.7× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.58 ms · 1600935B · 200021a |
| any-add-split | 8.215 ms · 0B · 0a | 5.774 ms · 0B · 0a | 146 µs · 0B · 0a | 56.3× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.53 ms · 1600943B · 200021a |
| binary-trees | 1.708 ms · 768B · 8a | 1.706 ms · 768B · 8a | 611.4 µs · 768B · 8a | 2.79× | — | 289.5 µs · 201936B · 8414a | 3.861 ms · 1468183B · 62877a | 10.29 ms · 6995683B · 92703a | 8.829 ms · 5198693B · 69052a | 26.94 ms · 19457597B · 280714a | — | 29.8 ms · 15128196B · 446106a |
| branch-tree | 969.9 ns · 0B · 0a | 18.71 ns · 0B · 0a | 97.23 ns · 0B · 0a | 9.98× | 627 ns · 16B · 1a | 160.5 ns · 0B · 0a | 45.44 µs · 95384B · 660a | 15.22 µs · 2463B · 9a | 26.73 µs · 1992B · 196a | 24.3 µs · 2168B · 203a | — | 20.6 µs · 1640B · 219a |
| checked-sum | 5.082 ms · 0B · 0a | 4.719 ms · 0B · 0a | 238.5 µs · 0B · 0a | 21.3× | — | 87.95 µs · 0B · 0a | 15.97 ms · 4090061B · 499991a | — | 32.39 ms · 4780617B · 597520a | 18.43 ms · 3982812B · 497781a | — | 16.12 ms · 1601013B · 200022a |
| closure-counter | 5.2 µs · 64B · 2a | 5.199 µs · 64B · 2a | 951.7 ns · 64B · 2a | 5.46× | — | 40.12 ns · 0B · 0a | 38.53 µs · 92272B · 261a | 13.07 µs · 151B · 3a | 19.13 µs · 1264B · 13a | 77.88 µs · 58312B · 659a | — | 92.32 µs · 35629B · 922a |
| coroutine-gen | 55.98 µs · 128B · 2a | 56.23 µs · 128B · 2a | 55.94 µs · 128B · 2a | 1× | — | 42.85 µs · 208B · 7a | — | 327.8 µs · 149936B · 649a | 591.3 µs · 330649B · 6719a | 202.8 µs · 91800B · 3646a | — | — |
| fannkuch | 658.7 µs · 34608B · 1442a | 626.1 µs · 34608B · 1442a | 190.6 µs · 34608B · 1442a | 3.46× | — | 35.28 µs · 17280B · 720a | 2.054 ms · 456578B · 25621a | 1.534 ms · 443136B · 1460a | 18.94 ms · 14005347B · 164946a | 3.36 ms · 1367679B · 16944a | — | 4.837 ms · 2501428B · 88439a |
| fnv1a64 | 121.1 µs · 16400B · 2049a | 120.9 µs · 16400B · 2049a | 1.152 µs · 16400B · 2049a | 105× | — | 902.8 ns · 0B · 0a | 161.2 µs · 120808B · 3838a | — | 1.508 ms · 608253B · 18475a | 399.6 µs · 162921B · 7429a | — | 154.7 µs · 17282B · 2074a |
| host-call | 77.26 µs · 0B · 0a | 77.47 µs · 0B · 0a | 77.31 µs · 0B · 0a | 0.999× | — | 3.312 µs · 0B · 0a | 177.4 µs · 139264B · 3073a | 132.2 µs · 22536B · 1079a | 838 µs · 158049B · 14585a | 107 µs · 14920B · 1799a | — | 596.6 µs · 340635B · 9231a |
| i64-wide-fib | 27.12 ms · 2913456B · 364178a | 20.49 ms · 1942304B · 242785a | 679.3 µs · 16B · 1a | 39.9× | — | 238.9 µs · 0B · 0a | 22.27 µs · 90520B · 52a | — | 159.7 ms · 64193448B · 1942306a | 352.3 ms · 253472912B · 4248842a | — | 132.3 ms · 98686650B · 2138708a |
| indirect-recursive-fib | 976.4 µs · 0B · 0a | 975.5 µs · 0B · 0a | 60.51 µs · 0B · 0a | 16.1× | 99.09 µs · 8B · 1a | 35.1 µs · 0B · 0a | 2.112 ms · 319345B · 28655a | 1.954 ms · 703B · 2a | 2.555 ms · 4680B · 39a | 11.14 ms · 10158194B · 109494a | — | 25.67 ms · 13061341B · 394061a |
| iterative-fib | 888.1 ns · 0B · 0a | 879.7 ns · 0B · 0a | 89.62 ns · 0B · 0a | 9.91× | 86.93 ns · 8B · 1a | 11.9 ns · 0B · 0a | 22.59 µs · 90592B · 61a | 1.145 µs · 159B · 0a | 4.26 µs · 368B · 20a | 6.124 µs · 2448B · 88a | — | 6.146 µs · 944B · 81a |
| mandelbrot | 228.6 µs · 0B · 0a | 191.3 µs · 0B · 0a | 11.26 µs · 0B · 0a | 20.3× | — | 6.319 µs · 0B · 0a | 958.8 µs · 292345B · 25008a | 491.1 µs · 169408B · 661a | 7.987 ms · 5558657B · 104191a | 1.511 ms · 324978B · 23643a | — | 1.518 ms · 365400B · 22513a |
| map-churn | 2.424 ms · 786608B · 49a | 2.423 ms · 786608B · 49a | 648.7 µs · 786608B · 49a | 3.74× | — | 685.2 µs · 19024B · 5a | — | 11.65 ms · 7213792B · 6563a | 15.93 ms · 2369298B · 176707a | — | — | 54.41 ms · 24395141B · 725811a |
| map-iter | 3.055 ms · 249040B · 24645a | 3.053 ms · 249040B · 24645a | 2.99 ms · 249040B · 24645a | 1.02× | — | 534.5 µs · 19024B · 5a | — | 12.29 ms · 6177856B · 26325a | 22.44 ms · 13957154B · 201529a | — | — | 6.079 ms · 972937B · 93724a |
| map-ops | 60.87 µs · 12976B · 4a | 60.79 µs · 12976B · 4a | 11.23 µs · 12976B · 4a | 5.42× | — | 10.8 µs · 4904B · 3a | — | 273.1 µs · 114327B · 198a | 392.7 µs · 66728B · 4078a | — | — | 1.182 ms · 501519B · 15813a |
| map-string | 6.56 ms · 174184B · 9244a | 6.579 ms · 174184B · 9244a | 2.024 ms · 571560B · 12725a | 3.24× | — | 1.114 ms · 52632B · 2112a | 8.372 ms · 1463600B · 126292a | 9.424 ms · 967114B · 9917a | 16.41 ms · 590608B · 59508a | 8.835 ms · 1037321B · 80210a | — | 9.387 ms · 1281196B · 94103a |
| mat-mul | 314.2 µs · 6216B · 6a | 311.8 µs · 6216B · 6a | 8.474 µs · 6216B · 6a | 37.1× | — | 5.307 µs · 6144B · 3a | 1.372 ms · 431714B · 34871a | 662.5 µs · 143168B · 478a | 1.201 ms · 61304B · 537a | 1.474 ms · 90712B · 9350a | — | 920.5 µs · 36613B · 6036a |
| n-body | 498.5 µs · 504B · 14a | 413.9 µs · 504B · 14a | 18.62 µs · 504B · 14a | 26.8× | — | 7.345 µs · 0B · 0a | 1.506 ms · 386897B · 35892a | 1.206 ms · 258913B · 2002a | 3.356 ms · 658437B · 81545a | 2.448 ms · 382714B · 34975a | — | 1.761 ms · 445460B · 20669a |
| n-queens | 277 µs · 120B · 6a | 320 µs · 120B · 6a | 31.27 µs · 120B · 6a | 8.86× | — | 6.01 µs · 0B · 0a | 961.3 µs · 234865B · 17784a | 571.7 µs · 14423B · 63a | 1.094 ms · 7424B · 35a | 1.438 ms · 410345B · 5147a | — | 2.033 ms · 766012B · 33371a |
| naive-checksum | 189.4 µs · 0B · 0a | 107.6 µs · 0B · 0a | 8.73 µs · 0B · 0a | 21.7× | — | 2.758 µs · 0B · 0a | 625.6 µs · 235753B · 18206a | 481.9 µs · 174768B · 682a | 904.5 µs · 155641B · 19402a | 809.4 µs · 163816B · 20409a | — | 310.9 µs · 8976B · 2071a |
| permutation-flips | 104.4 µs · 7680B · 128a | 104.1 µs · 7680B · 128a | 15.41 µs · 7680B · 128a | 6.77× | — | 1.877 ns · 0B · 0a | 554.5 µs · 292857B · 9856a | 232.5 µs · 78808B · 451a | 523.9 µs · 122504B · 765a | 497.4 µs · 111976B · 2368a | — | 1.037 µs · 528B · 13a |
| recursive-fib-20 | 584.8 µs · 0B · 0a | 586.1 µs · 0B · 0a | 47.13 µs · 0B · 0a | 12.4× | 42.73 µs · 8B · 1a | 21.41 µs · 0B · 0a | 1.957 ms · 319346B · 28655a | 2.198 ms · 703B · 2a | 2.956 ms · 4680B · 39a | 10.93 ms · 9807909B · 109494a | — | 11.56 ms · 8302742B · 192848a |
| recursive-fib-35 | 793.2 ms · 0B · 0a | 793 ms · 0B · 0a | 63.92 ms · 0B · 0a | 12.4× | 58.17 ms · 8B · 1a | 29.12 ms · 0B · 0a | 2.611 s · 312797408B · 39088167a | 3.011 s · 971008B · 3793a | 4.031 s · 375360B · 46373a | 15.28 s · 13378016320B · 149349949a | — | — |
| sieve | 15.26 µs · 1048B · 2a | 15.17 µs · 1048B · 2a | 890.1 ns · 1048B · 2a | 17.1× | 1.04 µs · 8B · 1a | 350.8 ns · 0B · 0a | 138 µs · 122504B · 1611a | 50.52 µs · 18416B · 44a | 83.51 µs · 1872B · 25a | 77.02 µs · 5704B · 30a | — | 80.78 µs · 4368B · 795a |
| sort-stress | 386.8 µs · 5136B · 512a | 368.8 µs · 5136B · 512a | 12.71 µs · 5136B · 512a | 30.4× | — | 5.786 µs · 1024B · 2a | 1.298 ms · 270945B · 19965a | 856.1 µs · 36568B · 365a | 1.786 ms · 49104B · 3621a | 1.772 ms · 23448B · 2034a | — | 923.6 µs · 17476B · 1708a |
| spectral-norm | 428 µs · 648B · 6a | 346.3 µs · 648B · 6a | 8.612 µs · 648B · 6a | 49.7× | — | 7.057 µs · 576B · 3a | 2.113 ms · 571371B · 54822a | 1.079 ms · 234784B · 925a | 2.486 ms · 275338B · 33729a | 4.691 ms · 2457131B · 52718a | — | 4.168 ms · 2447995B · 74233a |
| string-build | 620 µs · 85408B · 4107a | 599.1 µs · 85408B · 4107a | 416 µs · 85408B · 4107a | 1.49× | — | 349.4 µs · 855890B · 5001a | 2.386 ms · 2211270B · 36101a | 2.34 ms · 1078110B · 13859a | 3.142 ms · 1147382B · 26883a | 2.463 ms · 1326243B · 24469a | — | 3.131 ms · 2372797B · 41432a |
| string-compare | 1.001 ms · 21136B · 1284a | 1.001 ms · 21136B · 1284a | 205.8 µs · 21136B · 1284a | 4.86× | — | 64.61 µs · 9632B · 1585a | 1.694 ms · 296282B · 20528a | 1.145 ms · 59712B · 3431a | 2.332 ms · 50744B · 3848a | 1.878 ms · 209522B · 5520a | — | 2.392 ms · 503609B · 31846a |
| struct-tree-walk | 261.8 µs · 768B · 8a | 262.9 µs · 768B · 8a | 111 µs · 768B · 8a | 2.36× | — | 1.877 ns · 0B · 0a | 635.2 µs · 458378B · 5114a | 1.351 ms · 818512B · 11253a | 1.079 ms · 558961B · 6149a | 3.429 ms · 2570666B · 34797a | — | 1.24 µs · 600B · 17a |
| tail-ping-pong | 21.56 µs · 0B · 0a | 21.53 µs · 0B · 0a | 485.4 ns · 0B · 0a | 44.4× | — | 891.3 ns · 0B · 0a | 108.7 µs · 106112B · 2001a | 35.64 µs · 21856B · 85a | 113.3 µs · 13984B · 1726a | 121.1 µs · 14280B · 1731a | — | 558.7 µs · 348833B · 9016a |
| tail-sum | 21.66 µs · 0B · 0a | 21.86 µs · 0B · 0a | 678.1 ns · 0B · 0a | 31.9× | — | 301.1 ns · 0B · 0a | 109.1 µs · 106112B · 2001a | 35.88 µs · 21855B · 85a | 113.1 µs · 13984B · 1726a | 120.4 µs · 14280B · 1731a | — | 84.5 µs · 4608B · 1017a |
| typed-array-sum | 5.669 µs · 0B · 0a | 5.654 µs · 0B · 0a | 272 ns · 0B · 0a | 20.8× | 267.3 ns · 8B · 1a | 1.876 ns · 0B · 0a | 42.76 µs · 94208B · 513a | 8.251 µs · 4000B · 15a | 27.44 µs · 2080B · 238a | 17.45 µs · 2496B · 246a | — | — |
| xorshift-i64 | 107.8 µs · 18424B · 2046a | 107.1 µs · 18424B · 2046a | 1.271 µs · 18424B · 2046a | 84.8× | — | 361.6 ns · 0B · 0a | 103.2 µs · 107608B · 2188a | — | 997.3 µs · 447255B · 12735a | 427.4 µs · 199938B · 7772a | — | 102.7 µs · 13545B · 1317a |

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
