# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.182 µs · 0B · 0a | 8.169 µs · 0B · 0a | 5.42 µs · 0B · 0a | 1.51× | — | 2.384 µs · 1024B · 128a | 42.59 µs · 96288B · 388a | 17.57 µs · 14376B · 256a | 73.67 µs · 78016B · 770a | 14.44 µs · 5712B · 266a | — | 30.8 µs · 2308B · 276a |
| any-add-fused | 5.78 ms · 0B · 0a | 5.735 ms · 0B · 0a | 146.1 µs · 0B · 0a | 39.6× | — | 42.91 µs · 0B · 0a | — | — | — | — | — | 14.6 ms · 1600965B · 200021a |
| any-add-split | 8.165 ms · 0B · 0a | 5.73 ms · 0B · 0a | 147.1 µs · 0B · 0a | 55.5× | — | 42.9 µs · 0B · 0a | — | — | — | — | — | 14.57 ms · 1600971B · 200021a |
| binary-trees | 1.696 ms · 768B · 8a | 1.696 ms · 768B · 8a | 614 µs · 768B · 8a | 2.76× | — | 298.6 µs · 201936B · 8414a | 3.824 ms · 1468183B · 62877a | 10.61 ms · 6995670B · 92703a | 9.326 ms · 5198696B · 69052a | 28.58 ms · 19457613B · 280714a | — | 28.66 ms · 15128165B · 446106a |
| branch-tree | 949.7 ns · 0B · 0a | 18.07 ns · 0B · 0a | 86.38 ns · 0B · 0a | 11× | 626.4 ns · 16B · 1a | 160.8 ns · 0B · 0a | 46.76 µs · 95384B · 660a | 15.24 µs · 2464B · 9a | 26.57 µs · 1992B · 196a | 24.53 µs · 2168B · 203a | — | 20.83 µs · 1640B · 219a |
| checked-sum | 5.095 ms · 0B · 0a | 4.715 ms · 0B · 0a | 239.1 µs · 0B · 0a | 21.3× | — | 88.16 µs · 0B · 0a | 15.15 ms · 4090053B · 499991a | — | 31.11 ms · 4780625B · 597520a | 17.48 ms · 3982815B · 497781a | — | 16.14 ms · 1600992B · 200022a |
| closure-counter | 5.165 µs · 64B · 2a | 5.196 µs · 64B · 2a | 927.4 ns · 64B · 2a | 5.57× | — | 40.54 ns · 0B · 0a | 41.16 µs · 92272B · 261a | 12.87 µs · 151B · 3a | 19.2 µs · 1264B · 13a | 79.67 µs · 58312B · 659a | — | 89.78 µs · 35628B · 922a |
| coroutine-gen | 55.97 µs · 128B · 2a | 56.19 µs · 128B · 2a | 55.85 µs · 128B · 2a | 1× | — | 42.12 µs · 208B · 7a | — | 337.5 µs · 149936B · 649a | 614.3 µs · 330650B · 6719a | 204 µs · 91800B · 3646a | — | — |
| fannkuch | 657.7 µs · 34608B · 1442a | 626.5 µs · 34608B · 1442a | 219.9 µs · 34608B · 1442a | 2.99× | — | 35.47 µs · 17280B · 720a | 2.063 ms · 456579B · 25621a | 1.534 ms · 443136B · 1460a | 19.41 ms · 14005333B · 164946a | 3.382 ms · 1367677B · 16944a | — | 4.896 ms · 2501450B · 88439a |
| fnv1a64 | 116.8 µs · 16400B · 2049a | 117.6 µs · 16400B · 2049a | 1.158 µs · 16400B · 2049a | 101× | — | 904.3 ns · 0B · 0a | 164.1 µs · 120808B · 3838a | — | 1.525 ms · 608254B · 18475a | 402 µs · 162921B · 7429a | — | 154.4 µs · 17282B · 2074a |
| host-call | 471.3 µs · 41752B · 3080a | 492.1 µs · 41752B · 3080a | 475.6 µs · 41752B · 3080a | 0.991× | — | 3.316 µs · 0B · 0a | 180.5 µs · 139264B · 3073a | 136.3 µs · 22536B · 1079a | 837.4 µs · 158049B · 14585a | 107.9 µs · 14920B · 1799a | — | 595.1 µs · 340639B · 9231a |
| i64-wide-fib | 26.8 ms · 2913456B · 364178a | 20.11 ms · 1942288B · 242785a | 681.4 µs · 16B · 1a | 39.3× | — | 239.3 µs · 0B · 0a | 23.5 µs · 90520B · 52a | — | 161.1 ms · 64193248B · 1942305a | 347.4 ms · 253472528B · 4248839a | — | 133.7 ms · 98686554B · 2138708a |
| indirect-recursive-fib | 978.3 µs · 0B · 0a | 975 µs · 0B · 0a | 60.6 µs · 0B · 0a | 16.1× | 99.34 µs · 8B · 1a | 34.84 µs · 0B · 0a | 2.123 ms · 319346B · 28655a | 1.948 ms · 703B · 2a | 2.585 ms · 4680B · 39a | 11.68 ms · 10158182B · 109494a | — | 25.66 ms · 13061290B · 394061a |
| iterative-fib | 892.3 ns · 0B · 0a | 883.4 ns · 0B · 0a | 81.09 ns · 0B · 0a | 11× | 85.55 ns · 8B · 1a | 12.5 ns · 0B · 0a | 23.52 µs · 90592B · 61a | 1.146 µs · 160B · 0a | 4.282 µs · 368B · 20a | 6.176 µs · 2448B · 88a | — | 6.228 µs · 944B · 81a |
| mandelbrot | 229.9 µs · 0B · 0a | 190.6 µs · 0B · 0a | 11.3 µs · 0B · 0a | 20.3× | — | 6.337 µs · 0B · 0a | 980.7 µs · 292345B · 25008a | 483.4 µs · 169408B · 661a | 8.199 ms · 5558647B · 104191a | 1.527 ms · 324978B · 23643a | — | 1.569 ms · 365400B · 22513a |
| map-churn | 2.455 ms · 786608B · 49a | 2.463 ms · 786608B · 49a | 654.8 µs · 786608B · 49a | 3.75× | — | 687.5 µs · 19024B · 5a | — | 11.87 ms · 7213829B · 6564a | 16.2 ms · 2369299B · 176707a | — | — | 56.84 ms · 24395133B · 725811a |
| map-iter | 3.02 ms · 249040B · 24645a | 3.016 ms · 249040B · 24645a | 2.973 ms · 249040B · 24645a | 1.02× | — | 536.4 µs · 19024B · 5a | — | 12.66 ms · 6177889B · 26325a | 22.75 ms · 13957136B · 201529a | — | — | 6.062 ms · 972934B · 93724a |
| map-ops | 61.66 µs · 12976B · 4a | 61.41 µs · 12976B · 4a | 11.71 µs · 12976B · 4a | 5.27× | — | 11.1 µs · 4904B · 3a | — | 282.3 µs · 114328B · 198a | 391.2 µs · 66728B · 4078a | — | — | 1.154 ms · 501522B · 15813a |
| map-string | 6.511 ms · 174184B · 9244a | 6.534 ms · 174184B · 9244a | 2.094 ms · 737424B · 14003a | 3.11× | — | 1.122 ms · 52632B · 2112a | 8.274 ms · 1463606B · 126292a | 9.533 ms · 967151B · 9917a | 16.44 ms · 590610B · 59508a | 8.824 ms · 1037312B · 80210a | — | 9.356 ms · 1281213B · 94103a |
| mat-mul | 312.1 µs · 6216B · 6a | 311.1 µs · 6216B · 6a | 8.811 µs · 6216B · 6a | 35.4× | — | 5.722 µs · 6144B · 3a | 1.383 ms · 431715B · 34871a | 673.5 µs · 143168B · 478a | 1.216 ms · 61304B · 537a | 1.478 ms · 90712B · 9350a | — | 929.8 µs · 36614B · 6036a |
| n-body | 500.6 µs · 504B · 14a | 415.5 µs · 504B · 14a | 18.96 µs · 504B · 14a | 26.4× | — | 7.37 µs · 0B · 0a | 1.521 ms · 386897B · 35892a | 1.225 ms · 258912B · 2002a | 3.322 ms · 658435B · 81545a | 2.462 ms · 382714B · 34975a | — | 1.746 ms · 445463B · 20669a |
| n-queens | 279.2 µs · 120B · 6a | 319.8 µs · 120B · 6a | 31.55 µs · 120B · 6a | 8.85× | — | 6.022 µs · 0B · 0a | 953.9 µs · 234865B · 17784a | 576.8 µs · 14423B · 63a | 1.108 ms · 7424B · 35a | 1.448 ms · 410346B · 5147a | — | 2.03 ms · 766008B · 33371a |
| naive-checksum | 188.8 µs · 0B · 0a | 108 µs · 0B · 0a | 8.76 µs · 0B · 0a | 21.6× | — | 2.762 µs · 0B · 0a | 614.8 µs · 235753B · 18206a | 481.1 µs · 174768B · 682a | 866.9 µs · 155640B · 19402a | 783.1 µs · 163817B · 20409a | — | 311.7 µs · 8977B · 2071a |
| permutation-flips | 104.4 µs · 7680B · 128a | 104.1 µs · 7680B · 128a | 16.68 µs · 7680B · 128a | 6.26× | — | 1.866 ns · 0B · 0a | 581.5 µs · 292857B · 9856a | 238.2 µs · 78808B · 451a | 543.3 µs · 122504B · 765a | 497.7 µs · 111976B · 2368a | — | 1.015 µs · 528B · 13a |
| recursive-fib-20 | 585.2 µs · 0B · 0a | 591.6 µs · 0B · 0a | 47.24 µs · 0B · 0a | 12.4× | 42.82 µs · 8B · 1a | 21.59 µs · 0B · 0a | 1.933 ms · 319346B · 28655a | 2.157 ms · 704B · 2a | 2.999 ms · 4680B · 39a | 11.94 ms · 9807917B · 109494a | — | 10.68 ms · 8302691B · 192847a |
| recursive-fib-35 | 814.9 ms · 0B · 0a | 796.5 ms · 0B · 0a | 64.06 ms · 0B · 0a | 12.7× | 58.27 ms · 8B · 1a | 29.16 ms · 0B · 0a | 2.651 s · 312797728B · 39088170a | 2.948 s · 971008B · 3793a | 4.075 s · 375360B · 46373a | 16.04 s · 13378016560B · 149349952a | — | — |
| sieve | 15.14 µs · 1048B · 2a | 15.06 µs · 1048B · 2a | 927.9 ns · 1048B · 2a | 16.3× | 1.035 µs · 8B · 1a | 372.5 ns · 0B · 0a | 141.9 µs · 122504B · 1611a | 51.27 µs · 18416B · 44a | 84.85 µs · 1872B · 25a | 76.59 µs · 5704B · 30a | — | 81.79 µs · 4368B · 795a |
| sort-stress | 390.5 µs · 5136B · 512a | 373.3 µs · 5136B · 512a | 12.93 µs · 5136B · 512a | 30.2× | — | 5.412 µs · 1024B · 2a | 1.27 ms · 270945B · 19965a | 870 µs · 36567B · 365a | 1.81 ms · 49104B · 3621a | 1.802 ms · 23448B · 2034a | — | 931.1 µs · 17473B · 1708a |
| spectral-norm | 428.8 µs · 648B · 6a | 354.5 µs · 648B · 6a | 8.378 µs · 648B · 6a | 51.2× | — | 7.056 µs · 576B · 3a | 2.052 ms · 571370B · 54822a | 1.086 ms · 234783B · 925a | 2.491 ms · 275338B · 33729a | 4.715 ms · 2457137B · 52718a | — | 4.139 ms · 2448003B · 74233a |
| string-build | 601.6 µs · 85408B · 4107a | 588.8 µs · 85408B · 4107a | 471 µs · 85408B · 4107a | 1.28× | — | 365.5 µs · 855889B · 5001a | 2.432 ms · 2211276B · 36101a | 2.344 ms · 1078110B · 13859a | 3.187 ms · 1147382B · 26883a | 2.498 ms · 1326242B · 24469a | — | 3.118 ms · 2372775B · 41432a |
| string-compare | 1.005 ms · 21136B · 1284a | 1.003 ms · 21136B · 1284a | 218.5 µs · 21136B · 1284a | 4.6× | — | 63.73 µs · 9632B · 1585a | 1.671 ms · 296281B · 20528a | 1.135 ms · 59712B · 3431a | 2.351 ms · 50744B · 3848a | 1.774 ms · 209521B · 5520a | — | 2.37 ms · 503617B · 31846a |
| struct-tree-walk | 259.2 µs · 768B · 8a | 257.9 µs · 768B · 8a | 111.1 µs · 768B · 8a | 2.33× | — | 1.872 ns · 0B · 0a | 652.6 µs · 458379B · 5114a | 1.373 ms · 818512B · 11253a | 1.078 ms · 558960B · 6149a | 3.537 ms · 2570665B · 34797a | — | 1.191 µs · 600B · 17a |
| tail-ping-pong | 21.57 µs · 0B · 0a | 21.63 µs · 0B · 0a | 483.5 ns · 0B · 0a | 44.6× | — | 892.3 ns · 0B · 0a | 109.6 µs · 106112B · 2001a | 35.75 µs · 21856B · 85a | 108.5 µs · 13984B · 1726a | 117.7 µs · 14280B · 1731a | — | 544.4 µs · 348835B · 9016a |
| tail-sum | 21.76 µs · 0B · 0a | 21.63 µs · 0B · 0a | 684.9 ns · 0B · 0a | 31.8× | — | 303.2 ns · 0B · 0a | 109.1 µs · 106112B · 2001a | 35.66 µs · 21856B · 85a | 109.1 µs · 13984B · 1726a | 118 µs · 14280B · 1731a | — | 84.93 µs · 4608B · 1017a |
| typed-array-sum | 5.682 µs · 0B · 0a | 5.702 µs · 0B · 0a | 262.2 ns · 0B · 0a | 21.7× | 261.5 ns · 8B · 1a | 1.867 ns · 0B · 0a | 43.05 µs · 94208B · 513a | 8.221 µs · 4000B · 15a | 27.73 µs · 2080B · 238a | 17.55 µs · 2496B · 246a | — | — |
| xorshift-i64 | 109.8 µs · 18424B · 2046a | 106.9 µs · 18424B · 2046a | 1.312 µs · 18424B · 2046a | 83.7× | — | 356.6 ns · 0B · 0a | 103.7 µs · 107608B · 2188a | — | 1.014 ms · 447252B · 12735a | 429.3 µs · 199938B · 7772a | — | 103.2 µs · 13545B · 1317a |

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
