# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.353 µs · 0B · 0a | 8.342 µs · 0B · 0a | 5.287 µs · 0B · 0a | 1.58× | — | 2.163 µs · 1024B · 128a | 38.15 µs · 96288B · 388a | 16.73 µs · 14376B · 256a | 70.05 µs · 78016B · 770a | 14.75 µs · 5712B · 266a | — | 31.26 µs · 2308B · 276a |
| any-add-fused | 6.199 ms · 0B · 0a | 6.161 ms · 0B · 0a | 435.2 µs · 0B · 0a | 14.2× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.56 ms · 1600942B · 200021a |
| any-add-split | 8.813 ms · 0B · 0a | 8.792 ms · 0B · 0a | 438.5 µs · 0B · 0a | 20.1× | — | 42.86 µs · 0B · 0a | — | — | — | — | — | 14.6 ms · 1600953B · 200021a |
| binary-trees | 1.739 ms · 768B · 8a | 1.744 ms · 768B · 8a | 625.4 µs · 768B · 8a | 2.78× | — | 284.1 µs · 201936B · 8414a | 3.833 ms · 1468184B · 62877a | 10.44 ms · 6995840B · 92703a | 9.345 ms · 5198704B · 69052a | 27.58 ms · 19457598B · 280714a | — | 28.29 ms · 15128166B · 446106a |
| branch-tree | 962 ns · 0B · 0a | 15.59 ns · 0B · 0a | 91.08 ns · 0B · 0a | 10.6× | 626.2 ns · 16B · 1a | 160.5 ns · 0B · 0a | 47.29 µs · 95384B · 660a | 15.06 µs · 2463B · 9a | 26.5 µs · 1992B · 196a | 24.19 µs · 2168B · 203a | — | 20.93 µs · 1640B · 219a |
| checked-sum | 5.089 ms · 0B · 0a | 4.713 ms · 0B · 0a | 238.7 µs · 0B · 0a | 21.3× | — | 87.95 µs · 0B · 0a | 15.23 ms · 4090060B · 499991a | — | 30.9 ms · 4780620B · 597520a | 17.25 ms · 3982820B · 497781a | — | 16.12 ms · 1601001B · 200022a |
| closure-counter | 5.191 µs · 64B · 2a | 5.236 µs · 64B · 2a | 907.5 ns · 64B · 2a | 5.72× | — | 40.14 ns · 0B · 0a | 42.24 µs · 92272B · 261a | 13 µs · 151B · 3a | 19.19 µs · 1264B · 13a | 79.65 µs · 58312B · 659a | — | 88.37 µs · 35628B · 922a |
| coroutine-gen | 57.84 µs · 128B · 2a | 58.05 µs · 128B · 2a | 57.8 µs · 128B · 2a | 1× | — | 42.45 µs · 208B · 7a | — | 329.6 µs · 149936B · 649a | 597 µs · 330649B · 6719a | 199.5 µs · 91800B · 3646a | — | — |
| fannkuch | 658 µs · 34608B · 1442a | 620.9 µs · 34608B · 1442a | 207.5 µs · 34608B · 1442a | 3.17× | — | 35.9 µs · 17280B · 720a | 1.988 ms · 456578B · 25621a | 1.553 ms · 443136B · 1460a | 19.66 ms · 14005350B · 164946a | 3.358 ms · 1367678B · 16944a | — | 4.694 ms · 2501428B · 88439a |
| fnv1a64 | 113.6 µs · 16400B · 2049a | 113.7 µs · 16400B · 2049a | 1.149 µs · 16400B · 2049a | 98.9× | — | 903 ns · 0B · 0a | 163.5 µs · 120808B · 3838a | — | 1.432 ms · 608257B · 18475a | 388.7 µs · 162921B · 7429a | — | 155.5 µs · 17282B · 2074a |
| host-call | 460 µs · 41752B · 3080a | 471.7 µs · 41752B · 3080a | 466.7 µs · 41752B · 3080a | 0.986× | — | 3.312 µs · 0B · 0a | 178.8 µs · 139264B · 3073a | 129.8 µs · 22536B · 1079a | 792.8 µs · 158049B · 14585a | 106.2 µs · 14920B · 1799a | — | 584.5 µs · 340637B · 9231a |
| i64-wide-fib | 26.87 ms · 2913456B · 364178a | 20.12 ms · 1942304B · 242785a | 679.5 µs · 16B · 1a | 39.6× | — | 238.8 µs · 0B · 0a | 22.78 µs · 90520B · 52a | — | 158.5 ms · 64193240B · 1942305a | 354.1 ms · 253472800B · 4248841a | — | 132.8 ms · 98686602B · 2138708a |
| indirect-recursive-fib | 971.6 µs · 0B · 0a | 971.3 µs · 0B · 0a | 60.49 µs · 0B · 0a | 16.1× | 99.02 µs · 8B · 1a | 35.03 µs · 0B · 0a | 2.098 ms · 319345B · 28655a | 1.948 ms · 703B · 2a | 2.541 ms · 4680B · 39a | 11.46 ms · 10158190B · 109494a | — | 24.25 ms · 13061316B · 394061a |
| iterative-fib | 888.8 ns · 0B · 0a | 879.3 ns · 0B · 0a | 82.16 ns · 0B · 0a | 10.8× | 84.95 ns · 8B · 1a | 11.89 ns · 0B · 0a | 23.02 µs · 90592B · 61a | 1.16 µs · 160B · 0a | 4.278 µs · 368B · 20a | 6.116 µs · 2448B · 88a | — | 6.195 µs · 944B · 81a |
| mandelbrot | 227.9 µs · 0B · 0a | 191.2 µs · 0B · 0a | 11.24 µs · 0B · 0a | 20.3× | — | 6.319 µs · 0B · 0a | 952.2 µs · 292345B · 25008a | 474.8 µs · 169408B · 661a | 8.017 ms · 5558662B · 104191a | 1.491 ms · 324978B · 23643a | — | 1.522 ms · 365402B · 22513a |
| map-churn | 2.429 ms · 786608B · 49a | 2.452 ms · 786608B · 49a | 643.1 µs · 786608B · 49a | 3.78× | — | 685 µs · 19024B · 5a | — | 11.52 ms · 7213819B · 6563a | 15.75 ms · 2369301B · 176707a | — | — | 51.42 ms · 24395149B · 725811a |
| map-iter | 3.064 ms · 249040B · 24645a | 3.057 ms · 249040B · 24645a | 3.01 ms · 249040B · 24645a | 1.02× | — | 534.1 µs · 19024B · 5a | — | 12.61 ms · 6177879B · 26325a | 23.15 ms · 13957116B · 201529a | — | — | 6.009 ms · 972972B · 93725a |
| map-ops | 61.78 µs · 12976B · 4a | 61.55 µs · 12976B · 4a | 11.87 µs · 12976B · 4a | 5.21× | — | 11.03 µs · 4904B · 3a | — | 277.3 µs · 114328B · 198a | 386.8 µs · 66728B · 4078a | — | — | 1.128 ms · 501516B · 15813a |
| map-string | 6.553 ms · 174184B · 9244a | 6.528 ms · 174184B · 9244a | 2.084 ms · 601704B · 12734a | 3.14× | — | 1.117 ms · 52632B · 2112a | 8.374 ms · 1463603B · 126292a | 9.535 ms · 967139B · 9917a | 16.22 ms · 590605B · 59508a | 8.793 ms · 1037297B · 80209a | — | 9.371 ms · 1281251B · 94104a |
| mat-mul | 312.5 µs · 6216B · 6a | 313.1 µs · 6216B · 6a | 8.787 µs · 6216B · 6a | 35.6× | — | 5.695 µs · 6144B · 3a | 1.386 ms · 431714B · 34871a | 662.6 µs · 143168B · 478a | 1.219 ms · 61304B · 537a | 1.439 ms · 90712B · 9350a | — | 928.9 µs · 36614B · 6036a |
| n-body | 499.4 µs · 504B · 14a | 413.7 µs · 504B · 14a | 18.97 µs · 504B · 14a | 26.3× | — | 7.349 µs · 0B · 0a | 1.535 ms · 386898B · 35892a | 1.229 ms · 258913B · 2002a | 3.36 ms · 658436B · 81545a | 2.444 ms · 382713B · 34975a | — | 1.748 ms · 445462B · 20669a |
| n-queens | 273.8 µs · 120B · 6a | 317.1 µs · 120B · 6a | 31.73 µs · 120B · 6a | 8.63× | — | 6.083 µs · 0B · 0a | 982.9 µs · 234865B · 17784a | 567.6 µs · 14423B · 63a | 1.096 ms · 7424B · 35a | 1.452 ms · 410346B · 5147a | — | 2.025 ms · 766012B · 33371a |
| naive-checksum | 188.9 µs · 0B · 0a | 107.7 µs · 0B · 0a | 8.755 µs · 0B · 0a | 21.6× | — | 2.76 µs · 0B · 0a | 620 µs · 235753B · 18206a | 479.9 µs · 174768B · 682a | 897.5 µs · 155640B · 19402a | 791.7 µs · 163817B · 20409a | — | 312.9 µs · 8977B · 2071a |
| permutation-flips | 104.1 µs · 7680B · 128a | 103.6 µs · 7680B · 128a | 17.11 µs · 7680B · 128a | 6.08× | — | 1.876 ns · 0B · 0a | 568.7 µs · 292858B · 9856a | 235.1 µs · 78808B · 451a | 530.6 µs · 122504B · 765a | 495.5 µs · 111976B · 2368a | — | 1.032 µs · 528B · 13a |
| recursive-fib-20 | 574.6 µs · 0B · 0a | 584.7 µs · 0B · 0a | 47.32 µs · 0B · 0a | 12.1× | 43.28 µs · 8B · 1a | 21.46 µs · 0B · 0a | 1.932 ms · 319345B · 28655a | 2.175 ms · 704B · 2a | 2.961 ms · 4680B · 39a | 11.69 ms · 9807916B · 109494a | — | 10.77 ms · 8302695B · 192848a |
| recursive-fib-35 | 785.5 ms · 0B · 0a | 793.5 ms · 0B · 0a | 63.88 ms · 0B · 0a | 12.3× | 58.22 ms · 8B · 1a | 29.13 ms · 0B · 0a | 2.593 s · 312797776B · 39088170a | 2.955 s · 971008B · 3793a | 4.031 s · 375360B · 46373a | 15.6 s · 13378018560B · 149349974a | — | — |
| sieve | 15.11 µs · 1048B · 2a | 15 µs · 1048B · 2a | 915.3 ns · 1048B · 2a | 16.5× | 1.034 µs · 8B · 1a | 351.4 ns · 0B · 0a | 136.3 µs · 122504B · 1611a | 50.31 µs · 18416B · 44a | 83.66 µs · 1872B · 25a | 76.22 µs · 5704B · 30a | — | 81.82 µs · 4368B · 795a |
| sort-stress | 389.1 µs · 5136B · 512a | 373.1 µs · 5136B · 512a | 12.7 µs · 5136B · 512a | 30.6× | — | 5.811 µs · 1024B · 2a | 1.287 ms · 270945B · 19965a | 850 µs · 36568B · 365a | 1.8 ms · 49104B · 3621a | 1.771 ms · 23448B · 2034a | — | 928.6 µs · 17474B · 1708a |
| spectral-norm | 432.3 µs · 648B · 6a | 345.5 µs · 648B · 6a | 8.331 µs · 648B · 6a | 51.9× | — | 7.033 µs · 576B · 3a | 2.059 ms · 571372B · 54822a | 1.074 ms · 234784B · 925a | 2.454 ms · 275338B · 33729a | 4.711 ms · 2457134B · 52718a | — | 4.164 ms · 2447992B · 74233a |
| string-build | 599.5 µs · 85408B · 4107a | 593 µs · 85408B · 4107a | 547.8 µs · 85408B · 4107a | 1.09× | — | 349.5 µs · 855889B · 5001a | 2.408 ms · 2211273B · 36101a | 2.293 ms · 1078111B · 13859a | 3.157 ms · 1147384B · 26883a | 2.447 ms · 1326245B · 24469a | — | 3.094 ms · 2372764B · 41432a |
| string-compare | 1.001 ms · 21136B · 1284a | 996.3 µs · 21136B · 1284a | 217 µs · 21136B · 1284a | 4.61× | — | 62.55 µs · 9632B · 1585a | 1.674 ms · 296281B · 20528a | 1.132 ms · 59712B · 3431a | 2.335 ms · 50744B · 3848a | 1.812 ms · 209521B · 5520a | — | 2.361 ms · 503614B · 31846a |
| struct-tree-walk | 258 µs · 768B · 8a | 257.7 µs · 768B · 8a | 112.4 µs · 768B · 8a | 2.3× | — | 1.875 ns · 0B · 0a | 648 µs · 458380B · 5114a | 1.339 ms · 818511B · 11253a | 1.07 ms · 558961B · 6149a | 3.455 ms · 2570666B · 34797a | — | 1.241 µs · 600B · 17a |
| tail-ping-pong | 21.65 µs · 0B · 0a | 21.74 µs · 0B · 0a | 472.4 ns · 0B · 0a | 45.8× | — | 891.1 ns · 0B · 0a | 108.7 µs · 106112B · 2001a | 35.68 µs · 21856B · 85a | 112.7 µs · 13984B · 1726a | 116.8 µs · 14280B · 1731a | — | 543.1 µs · 348834B · 9016a |
| tail-sum | 21.77 µs · 0B · 0a | 21.67 µs · 0B · 0a | 673.5 ns · 0B · 0a | 32.3× | — | 302.1 ns · 0B · 0a | 107.9 µs · 106112B · 2001a | 35.17 µs · 21856B · 85a | 111.3 µs · 13984B · 1726a | 116 µs · 14280B · 1731a | — | 84.88 µs · 4608B · 1017a |
| typed-array-sum | 5.704 µs · 0B · 0a | 5.683 µs · 0B · 0a | 259.2 ns · 0B · 0a | 22× | 265.8 ns · 8B · 1a | 1.879 ns · 0B · 0a | 44.84 µs · 94208B · 513a | 8.302 µs · 4000B · 15a | 27.21 µs · 2080B · 238a | 17.01 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.6 µs · 18424B · 2046a | 102.9 µs · 18424B · 2046a | 1.342 µs · 18424B · 2046a | 77.2× | — | 361.7 ns · 0B · 0a | 103.5 µs · 107608B · 2188a | — | 982.6 µs · 447252B · 12735a | 424.6 µs · 199937B · 7772a | — | 101.3 µs · 13545B · 1317a |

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
