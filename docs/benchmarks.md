# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.218 µs · 0B · 0a | 8.2 µs · 0B · 0a | 5.308 µs · 0B · 0a | 1.55× | — | 2.235 µs · 1024B · 128a | 38.27 µs · 96288B · 388a | 17.85 µs · 14376B · 256a | 71.12 µs · 78016B · 770a | 14.44 µs · 5712B · 266a | — | 30.92 µs · 2308B · 276a |
| any-add-fused | 6.196 ms · 0B · 0a | 6.157 ms · 0B · 0a | 435.5 µs · 0B · 0a | 14.2× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.5 ms · 1600941B · 200021a |
| any-add-split | 8.972 ms · 0B · 0a | 8.931 ms · 0B · 0a | 440.9 µs · 0B · 0a | 20.4× | — | 42.89 µs · 0B · 0a | — | — | — | — | — | 14.49 ms · 1600973B · 200021a |
| binary-trees | 1.712 ms · 768B · 8a | 1.705 ms · 768B · 8a | 611.2 µs · 768B · 8a | 2.8× | — | 290.6 µs · 201936B · 8414a | 3.868 ms · 1468250B · 62877a | 10.34 ms · 6995678B · 92703a | 9.102 ms · 5198696B · 69052a | 29.31 ms · 19457736B · 280715a | — | 30.15 ms · 15128230B · 446106a |
| branch-tree | 952.6 ns · 0B · 0a | 17.8 ns · 0B · 0a | 85.93 ns · 0B · 0a | 11.1× | 627.2 ns · 16B · 1a | 160.9 ns · 0B · 0a | 46.38 µs · 95384B · 660a | 15.38 µs · 2463B · 9a | 26.76 µs · 1992B · 196a | 24.27 µs · 2168B · 203a | — | 20.7 µs · 1640B · 219a |
| checked-sum | 5.077 ms · 0B · 0a | 4.708 ms · 0B · 0a | 239.2 µs · 0B · 0a | 21.2× | — | 88.09 µs · 0B · 0a | 15.26 ms · 4090054B · 499991a | — | 30.87 ms · 4780616B · 597520a | 17.53 ms · 3982815B · 497781a | — | 16.15 ms · 1600970B · 200022a |
| closure-counter | 5.131 µs · 64B · 2a | 5.117 µs · 64B · 2a | 925.3 ns · 64B · 2a | 5.55× | — | 40.56 ns · 0B · 0a | 41.25 µs · 92272B · 261a | 12.91 µs · 151B · 3a | 19.2 µs · 1264B · 13a | 86.21 µs · 58312B · 659a | — | 95.13 µs · 35629B · 922a |
| coroutine-gen | 58.14 µs · 128B · 2a | 58.36 µs · 128B · 2a | 58.38 µs · 128B · 2a | 0.996× | — | 42.8 µs · 208B · 7a | — | 342.3 µs · 149936B · 649a | 607.9 µs · 330649B · 6719a | 203.1 µs · 91800B · 3646a | — | — |
| fannkuch | 659.3 µs · 34608B · 1442a | 622.7 µs · 34608B · 1442a | 209.7 µs · 34608B · 1442a | 3.14× | — | 35.78 µs · 17280B · 720a | 2.04 ms · 456579B · 25621a | 1.574 ms · 443135B · 1460a | 19.52 ms · 14005348B · 164946a | 3.399 ms · 1367679B · 16944a | — | 4.739 ms · 2501422B · 88439a |
| fnv1a64 | 114.2 µs · 16400B · 2049a | 114.5 µs · 16400B · 2049a | 1.155 µs · 16400B · 2049a | 98.9× | — | 903.8 ns · 0B · 0a | 162.5 µs · 120808B · 3838a | — | 1.463 ms · 608256B · 18475a | 392.1 µs · 162921B · 7429a | — | 153.9 µs · 17282B · 2074a |
| host-call | 453.9 µs · 41752B · 3080a | 466.3 µs · 41752B · 3080a | 465.6 µs · 41752B · 3080a | 0.975× | — | 3.318 µs · 0B · 0a | 181.4 µs · 139264B · 3073a | 132.6 µs · 22536B · 1079a | 793.7 µs · 158048B · 14585a | 105.8 µs · 14920B · 1799a | — | 573.9 µs · 340637B · 9231a |
| i64-wide-fib | 26.39 ms · 2913456B · 364178a | 19.85 ms · 1942304B · 242785a | 681.5 µs · 16B · 1a | 38.7× | — | 239.3 µs · 0B · 0a | 24.2 µs · 90520B · 52a | — | 161 ms · 64193352B · 1942306a | 349.9 ms · 253472784B · 4248839a | — | 132 ms · 98686650B · 2138708a |
| indirect-recursive-fib | 975.9 µs · 0B · 0a | 974.3 µs · 0B · 0a | 60.6 µs · 0B · 0a | 16.1× | 99.91 µs · 8B · 1a | 35.13 µs · 0B · 0a | 2.06 ms · 319345B · 28655a | 1.958 ms · 703B · 2a | 2.568 ms · 4680B · 39a | 11.67 ms · 10158191B · 109494a | — | 24.06 ms · 13061323B · 394061a |
| iterative-fib | 887 ns · 0B · 0a | 879.9 ns · 0B · 0a | 79.14 ns · 0B · 0a | 11.2× | 85.59 ns · 8B · 1a | 12.49 ns · 0B · 0a | 25.52 µs · 90592B · 61a | 1.166 µs · 160B · 0a | 4.296 µs · 368B · 20a | 6.149 µs · 2448B · 88a | — | 6.188 µs · 944B · 81a |
| mandelbrot | 228.6 µs · 0B · 0a | 190.9 µs · 0B · 0a | 11.32 µs · 0B · 0a | 20.2× | — | 6.337 µs · 0B · 0a | 958.4 µs · 292345B · 25008a | 494 µs · 169408B · 661a | 8.26 ms · 5558653B · 104191a | 1.499 ms · 324978B · 23643a | — | 1.542 ms · 365399B · 22513a |
| map-churn | 2.506 ms · 786608B · 49a | 2.507 ms · 786608B · 49a | 709.5 µs · 786608B · 49a | 3.53× | — | 690.9 µs · 19024B · 5a | — | 11.77 ms · 7213810B · 6563a | 15.8 ms · 2369291B · 176707a | — | — | 52.55 ms · 24395125B · 725811a |
| map-iter | 3.04 ms · 249040B · 24645a | 3.083 ms · 249040B · 24645a | 3.01 ms · 249040B · 24645a | 1.01× | — | 540 µs · 19024B · 5a | — | 12.8 ms · 6177869B · 26325a | 23.22 ms · 13957147B · 201529a | — | — | 5.993 ms · 972939B · 93724a |
| map-ops | 62.27 µs · 12976B · 4a | 62.29 µs · 12976B · 4a | 12.2 µs · 12976B · 4a | 5.11× | — | 11.35 µs · 4904B · 3a | — | 285.9 µs · 114328B · 198a | 379.7 µs · 66728B · 4078a | — | — | 1.154 ms · 501524B · 15813a |
| map-string | 6.579 ms · 174184B · 9244a | 6.531 ms · 174184B · 9244a | 2.095 ms · 562824B · 11621a | 3.14× | — | 1.119 ms · 52632B · 2112a | 8.263 ms · 1463606B · 126292a | 9.515 ms · 967140B · 9917a | 16.17 ms · 590600B · 59508a | 8.801 ms · 1037340B · 80210a | — | 9.419 ms · 1281232B · 94104a |
| mat-mul | 311.8 µs · 6216B · 6a | 310.8 µs · 6216B · 6a | 8.945 µs · 6216B · 6a | 34.9× | — | 5.734 µs · 6144B · 3a | 1.377 ms · 431715B · 34871a | 680.3 µs · 143169B · 478a | 1.219 ms · 61304B · 537a | 1.469 ms · 90712B · 9350a | — | 927.1 µs · 36612B · 6036a |
| n-body | 496.3 µs · 504B · 14a | 412.9 µs · 504B · 14a | 19.03 µs · 504B · 14a | 26.1× | — | 7.373 µs · 0B · 0a | 1.538 ms · 386898B · 35892a | 1.233 ms · 258914B · 2002a | 3.262 ms · 658436B · 81545a | 2.421 ms · 382714B · 34975a | — | 1.779 ms · 445472B · 20669a |
| n-queens | 275.6 µs · 120B · 6a | 317.7 µs · 120B · 6a | 31.73 µs · 120B · 6a | 8.69× | — | 6.038 µs · 0B · 0a | 943.3 µs · 234865B · 17784a | 574.2 µs · 14423B · 63a | 1.104 ms · 7424B · 35a | 1.442 ms · 410345B · 5147a | — | 2.041 ms · 766010B · 33371a |
| naive-checksum | 190.2 µs · 0B · 0a | 108 µs · 0B · 0a | 8.751 µs · 0B · 0a | 21.7× | — | 2.764 µs · 0B · 0a | 614.4 µs · 235753B · 18206a | 486.8 µs · 174768B · 682a | 873.8 µs · 155640B · 19402a | 781.6 µs · 163816B · 20409a | — | 311.9 µs · 8977B · 2071a |
| permutation-flips | 103.7 µs · 7680B · 128a | 103.8 µs · 7680B · 128a | 17.11 µs · 7680B · 128a | 6.06× | — | 1.866 ns · 0B · 0a | 573.5 µs · 292857B · 9856a | 238.6 µs · 78808B · 451a | 526.6 µs · 122504B · 765a | 493.9 µs · 111976B · 2368a | — | 1.035 µs · 528B · 13a |
| recursive-fib-20 | 591.8 µs · 0B · 0a | 584.3 µs · 0B · 0a | 47.34 µs · 0B · 0a | 12.5× | 42.8 µs · 8B · 1a | 21.54 µs · 0B · 0a | 1.935 ms · 319345B · 28655a | 2.165 ms · 704B · 2a | 2.982 ms · 4680B · 39a | 11.67 ms · 9807915B · 109494a | — | 10.6 ms · 8302719B · 192848a |
| recursive-fib-35 | 798.5 ms · 0B · 0a | 793.3 ms · 0B · 0a | 64.11 ms · 0B · 0a | 12.5× | 58.28 ms · 8B · 1a | 29.22 ms · 0B · 0a | 2.596 s · 312797296B · 39088169a | 2.954 s · 971008B · 3793a | 4.042 s · 375360B · 46373a | 15.99 s · 13378018112B · 149349979a | — | — |
| sieve | 15.33 µs · 1048B · 2a | 15.53 µs · 1048B · 2a | 1.01 µs · 1048B · 2a | 15.2× | 1.02 µs · 8B · 1a | 372.3 ns · 0B · 0a | 148.7 µs · 122504B · 1611a | 52.08 µs · 18416B · 44a | 84.45 µs · 1872B · 25a | 77.99 µs · 5704B · 30a | — | 81.09 µs · 4368B · 795a |
| sort-stress | 388.5 µs · 5136B · 512a | 370 µs · 5136B · 512a | 12.98 µs · 5136B · 512a | 29.9× | — | 5.439 µs · 1024B · 2a | 1.278 ms · 270945B · 19965a | 859.2 µs · 36568B · 365a | 1.796 ms · 49104B · 3621a | 1.787 ms · 23448B · 2034a | — | 932.3 µs · 17474B · 1708a |
| spectral-norm | 426.6 µs · 648B · 6a | 347.1 µs · 648B · 6a | 8.486 µs · 648B · 6a | 50.3× | — | 7.098 µs · 576B · 3a | 2.011 ms · 571370B · 54822a | 1.098 ms · 234784B · 925a | 2.459 ms · 275337B · 33729a | 4.705 ms · 2457134B · 52718a | — | 4.11 ms · 2447998B · 74233a |
| string-build | 605.4 µs · 85408B · 4107a | 592.5 µs · 85408B · 4107a | 476.4 µs · 85408B · 4107a | 1.27× | — | 413.9 µs · 855889B · 5001a | 2.529 ms · 2211271B · 36101a | 2.341 ms · 1078110B · 13859a | 3.18 ms · 1147382B · 26883a | 2.56 ms · 1326245B · 24469a | — | 3.15 ms · 2372780B · 41432a |
| string-compare | 1.005 ms · 21136B · 1284a | 1.006 ms · 21136B · 1284a | 217.1 µs · 21136B · 1284a | 4.63× | — | 63.41 µs · 9632B · 1585a | 1.671 ms · 296281B · 20528a | 1.141 ms · 59712B · 3431a | 2.347 ms · 50744B · 3848a | 1.784 ms · 209521B · 5520a | — | 2.396 ms · 503609B · 31846a |
| struct-tree-walk | 260 µs · 768B · 8a | 260.7 µs · 768B · 8a | 110.8 µs · 768B · 8a | 2.35× | — | 1.868 ns · 0B · 0a | 658.6 µs · 458379B · 5114a | 1.377 ms · 818513B · 11253a | 1.08 ms · 558960B · 6149a | 3.5 ms · 2570669B · 34797a | — | 1.206 µs · 600B · 17a |
| tail-ping-pong | 21.59 µs · 0B · 0a | 21.75 µs · 0B · 0a | 487.9 ns · 0B · 0a | 44.2× | — | 892.2 ns · 0B · 0a | 113 µs · 106112B · 2001a | 37.01 µs · 21855B · 85a | 109.6 µs · 13984B · 1726a | 118 µs · 14280B · 1731a | — | 545.1 µs · 348829B · 9016a |
| tail-sum | 21.64 µs · 0B · 0a | 21.76 µs · 0B · 0a | 685.5 ns · 0B · 0a | 31.6× | — | 303.2 ns · 0B · 0a | 112.8 µs · 106112B · 2001a | 36.91 µs · 21855B · 85a | 110.3 µs · 13984B · 1726a | 118 µs · 14280B · 1731a | — | 84.36 µs · 4608B · 1017a |
| typed-array-sum | 5.629 µs · 0B · 0a | 5.692 µs · 0B · 0a | 264.5 ns · 0B · 0a | 21.3× | 261.8 ns · 8B · 1a | 1.872 ns · 0B · 0a | 47.88 µs · 94208B · 513a | 9.141 µs · 4000B · 15a | 27.58 µs · 2080B · 238a | 17.25 µs · 2496B · 246a | — | — |
| xorshift-i64 | 103.9 µs · 18424B · 2046a | 104.3 µs · 18424B · 2046a | 1.473 µs · 18424B · 2046a | 70.5× | — | 356.7 ns · 0B · 0a | 107.8 µs · 107608B · 2188a | — | 976.4 µs · 447254B · 12735a | 421.2 µs · 199938B · 7772a | — | 102.7 µs · 13545B · 1317a |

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
