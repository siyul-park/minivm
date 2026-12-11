# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.481 µs · 0B · 0a | 8.596 µs · 0B · 0a | 5.262 µs · 0B · 0a | 1.61× | — | 2.249 µs · 1024B · 128a | 38.12 µs · 96288B · 388a | 17.93 µs · 14376B · 256a | 75.59 µs · 78016B · 770a | 14.61 µs · 5712B · 266a | — | 31.17 µs · 2308B · 276a |
| any-add-fused | 5.954 ms · 0B · 0a | 5.938 ms · 0B · 0a | 145.3 µs · 0B · 0a | 41× | — | 43.01 µs · 0B · 0a | — | — | — | — | — | 14.67 ms · 1600940B · 200021a |
| any-add-split | 8.329 ms · 0B · 0a | 5.951 ms · 0B · 0a | 145.4 µs · 0B · 0a | 57.3× | — | 42.85 µs · 0B · 0a | — | — | — | — | — | 14.49 ms · 1600920B · 200021a |
| async-gather | 207.7 µs · 97400B · 429a | 211.5 µs · 97400B · 429a | 217.6 µs · 175256B · 1502a | 0.955× | — | 208.3 µs · 3384B · 66a | — | 1.879 ms · 7219450B · 3249a | 1.453 ms · 777237B · 9707a | 459 µs · 186106B · 4529a | — | 373.2 µs · 60320B · 2660a |
| binary-trees | 1.769 ms · 768B · 8a | 1.763 ms · 768B · 8a | 610.6 µs · 768B · 8a | 2.9× | — | 312.2 µs · 201936B · 8414a | 3.945 ms · 1468184B · 62877a | 10.54 ms · 6995682B · 92703a | 9.234 ms · 5198709B · 69052a | 27.55 ms · 19457602B · 280714a | — | 28.39 ms · 15128182B · 446106a |
| branch-tree | 1.021 µs · 0B · 0a | 24.01 ns · 0B · 0a | 100.9 ns · 0B · 0a | 10.1× | 634.4 ns · 16B · 1a | 160.7 ns · 0B · 0a | 46.97 µs · 95384B · 660a | 15.48 µs · 2464B · 9a | 26.53 µs · 1992B · 196a | 24.24 µs · 2168B · 203a | — | 20.71 µs · 1640B · 219a |
| channel-pingpong | 466.7 µs · 60600B · 2081a | 467.5 µs · 60600B · 2081a | 550.5 µs · 60600B · 2081a | 0.848× | — | 190.6 µs · 264B · 3a | — | — | — | — | — | 404.3 µs · 34960B · 3117a |
| checked-sum | 5.355 ms · 0B · 0a | 4.955 ms · 0B · 0a | 239.4 µs · 0B · 0a | 22.4× | — | 88.01 µs · 0B · 0a | 15.95 ms · 4090057B · 499991a | — | 31.16 ms · 4780617B · 597520a | 17.95 ms · 3982822B · 497781a | — | 16.26 ms · 1601003B · 200022a |
| closure-counter | 5.273 µs · 64B · 2a | 5.288 µs · 64B · 2a | 933.7 ns · 64B · 2a | 5.65× | — | 40.12 ns · 0B · 0a | 42.38 µs · 92272B · 261a | 12.95 µs · 151B · 3a | 19.08 µs · 1264B · 13a | 84.18 µs · 58312B · 659a | — | 88.3 µs · 35629B · 922a |
| coroutine-gen | 57.92 µs · 240B · 3a | 57.98 µs · 240B · 3a | 9.732 µs · 240B · 3a | 5.95× | — | 43.04 µs · 208B · 7a | — | 338.7 µs · 149936B · 649a | 645.7 µs · 330649B · 6719a | 211 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 153.7 µs · 672B · 6a | 156.5 µs · 688B · 6a | 48.86 µs · 672B · 6a | 3.14× | — | 87.58 µs · 400B · 13a | — | 763.2 µs · 299928B · 1300a | 3.226 ms · 1822979B · 27767a | 1.259 ms · 772900B · 14463a | — | — |
| fannkuch | 675 µs · 34608B · 1442a | 644.2 µs · 34608B · 1442a | 190.6 µs · 34608B · 1442a | 3.54× | — | 37.09 µs · 17280B · 720a | 2.059 ms · 456578B · 25621a | 1.549 ms · 443136B · 1460a | 20.8 ms · 14005343B · 164946a | 3.5 ms · 1367678B · 16944a | — | 4.982 ms · 2501442B · 88439a |
| fnv1a64 | 117.3 µs · 16400B · 2049a | 116.6 µs · 16400B · 2049a | 1.147 µs · 16400B · 2049a | 102× | — | 903.1 ns · 0B · 0a | 173.5 µs · 120808B · 3838a | — | 1.432 ms · 608274B · 18475a | 392.9 µs · 162921B · 7429a | — | 156.3 µs · 17282B · 2074a |
| host-call | 81.78 µs · 0B · 0a | 81.82 µs · 0B · 0a | 81.59 µs · 0B · 0a | 1× | — | 3.329 µs · 0B · 0a | 186.4 µs · 139264B · 3073a | 137.5 µs · 22536B · 1079a | 826.6 µs · 158048B · 14585a | 108.8 µs · 14920B · 1799a | — | 593.9 µs · 340636B · 9231a |
| i64-wide-fib | 26.97 ms · 2913440B · 364178a | 20.41 ms · 1942304B · 242785a | 680.5 µs · 16B · 1a | 39.6× | — | 238.6 µs · 0B · 0a | 23.7 µs · 90520B · 52a | — | 166.2 ms · 64193344B · 1942305a | 362 ms · 253472640B · 4248839a | — | 134.8 ms · 98686570B · 2138708a |
| indirect-recursive-fib | 1.008 ms · 0B · 0a | 1.017 ms · 0B · 0a | 60.5 µs · 0B · 0a | 16.7× | 98.86 µs · 8B · 1a | 34.87 µs · 0B · 0a | 2.065 ms · 319346B · 28655a | 1.954 ms · 703B · 2a | 2.458 ms · 4680B · 39a | 11.81 ms · 10158184B · 109494a | — | 24.38 ms · 13061350B · 394062a |
| iterative-fib | 932.2 ns · 0B · 0a | 924.5 ns · 0B · 0a | 97.51 ns · 0B · 0a | 9.56× | 87.83 ns · 8B · 1a | 11.9 ns · 0B · 0a | 24.64 µs · 90592B · 61a | 1.174 µs · 160B · 0a | 4.28 µs · 368B · 20a | 6.405 µs · 2448B · 88a | — | 6.253 µs · 944B · 81a |
| mandelbrot | 235.2 µs · 0B · 0a | 196.8 µs · 0B · 0a | 11.29 µs · 0B · 0a | 20.8× | — | 6.32 µs · 0B · 0a | 976.4 µs · 292346B · 25008a | 491.9 µs · 169408B · 661a | 8.567 ms · 5558658B · 104191a | 1.539 ms · 324978B · 23643a | — | 1.551 ms · 365399B · 22513a |
| map-churn | 2.549 ms · 786608B · 49a | 2.56 ms · 786608B · 49a | 689.6 µs · 786608B · 49a | 3.7× | — | 689.1 µs · 19024B · 5a | — | 11.53 ms · 7213795B · 6563a | 15.85 ms · 2369294B · 176707a | — | — | 51.85 ms · 24395128B · 725811a |
| map-items | 2.5 ms · 163232B · 4228a | 2.507 ms · 163232B · 4228a | 839.8 µs · 169984B · 4580a | 2.98× | — | 355.8 µs · 57584B · 929a | 6.658 ms · 4080460B · 69972a | — | 101.8 ms · 82247133B · 954374a | 7.468 ms · 3412828B · 134876a | — | 7.357 ms · 1747186B · 139270a |
| map-iter | 1.925 ms · 58320B · 101a | 1.922 ms · 58320B · 101a | 281.8 µs · 58320B · 101a | 6.83× | — | 542.4 µs · 19024B · 5a | — | 12.67 ms · 6177865B · 26325a | 23.92 ms · 13957146B · 201529a | — | — | 5.954 ms · 972927B · 93724a |
| map-ops | 63.81 µs · 12976B · 4a | 63.85 µs · 12976B · 4a | 12.59 µs · 12976B · 4a | 5.07× | — | 11.4 µs · 4904B · 3a | — | 280.2 µs · 114328B · 198a | 381.8 µs · 66728B · 4078a | — | — | 1.132 ms · 501516B · 15813a |
| map-string | 6.648 ms · 174184B · 9244a | 6.649 ms · 174184B · 9244a | 2.025 ms · 433344B · 12514a | 3.28× | — | 1.144 ms · 52632B · 2112a | 8.389 ms · 1463605B · 126292a | 9.552 ms · 967140B · 9917a | 16.25 ms · 590603B · 59508a | 9.05 ms · 1037316B · 80210a | — | 9.421 ms · 1281227B · 94104a |
| mat-mul | 324.4 µs · 6216B · 6a | 324.7 µs · 6216B · 6a | 8.676 µs · 6216B · 6a | 37.4× | — | 5.619 µs · 6144B · 3a | 1.397 ms · 431714B · 34871a | 677.8 µs · 143168B · 478a | 1.216 ms · 61304B · 537a | 1.478 ms · 90712B · 9350a | — | 927.8 µs · 36613B · 6036a |
| n-body | 512.3 µs · 504B · 14a | 428.6 µs · 504B · 14a | 18.62 µs · 504B · 14a | 27.5× | — | 7.363 µs · 0B · 0a | 1.565 ms · 386898B · 35892a | 1.245 ms · 258914B · 2002a | 3.33 ms · 658435B · 81545a | 2.452 ms · 382714B · 34975a | — | 1.775 ms · 445461B · 20669a |
| n-queens | 289.7 µs · 120B · 6a | 334.2 µs · 120B · 6a | 31.3 µs · 120B · 6a | 9.25× | — | 6.007 µs · 0B · 0a | 967.5 µs · 234865B · 17784a | 571.5 µs · 14423B · 63a | 1.098 ms · 7424B · 35a | 1.463 ms · 410346B · 5147a | — | 2.028 ms · 766000B · 33371a |
| naive-checksum | 195.4 µs · 0B · 0a | 112.1 µs · 0B · 0a | 8.73 µs · 0B · 0a | 22.4× | — | 2.759 µs · 0B · 0a | 641.2 µs · 235753B · 18206a | 494.3 µs · 174768B · 682a | 913.8 µs · 155640B · 19402a | 819.3 µs · 163817B · 20409a | — | 312.7 µs · 8977B · 2071a |
| parallel-fanout | 2.483 ms · 30280B · 461a | 2.454 ms · 30280B · 461a | 375.7 µs · 30224B · 459a | 6.61× | — | 259.2 µs · 432B · 10a | 42.04 ms · 10262762B · 1271576a | 30.17 ms · 12562176B · 49071a | 55.87 ms · 10460909B · 1307575a | 47.87 ms · 10461942B · 1307592a | — | 10.57 ms · 1056097B · 262412a |
| permutation-flips | 107.6 µs · 7680B · 128a | 107.9 µs · 7680B · 128a | 16.2 µs · 7680B · 128a | 6.64× | — | 1.88 ns · 0B · 0a | 575.2 µs · 292857B · 9856a | 237.1 µs · 78808B · 451a | 543.7 µs · 122504B · 765a | 509.3 µs · 111976B · 2368a | — | 1.041 µs · 528B · 13a |
| recursive-fib-20 | 615 µs · 0B · 0a | 619.2 µs · 0B · 0a | 47.56 µs · 0B · 0a | 12.9× | 42.77 µs · 8B · 1a | 21.52 µs · 0B · 0a | 1.953 ms · 319346B · 28655a | 2.157 ms · 704B · 2a | 2.994 ms · 4680B · 39a | 11.85 ms · 9807909B · 109494a | — | 10.85 ms · 8302721B · 192848a |
| recursive-fib-35 | 834 ms · 0B · 0a | 840.8 ms · 0B · 0a | 64.02 ms · 0B · 0a | 13× | 58.19 ms · 8B · 1a | 29.18 ms · 0B · 0a | 2.638 s · 312797344B · 39088167a | 2.943 s · 971008B · 3793a | 4.037 s · 375360B · 46373a | 16.27 s · 13378020624B · 149350007a | — | — |
| sieve | 15.7 µs · 1048B · 2a | 15.67 µs · 1048B · 2a | 931.8 ns · 1048B · 2a | 16.9× | 1.044 µs · 8B · 1a | 351.4 ns · 0B · 0a | 140.3 µs · 122504B · 1611a | 50.85 µs · 18416B · 44a | 84.23 µs · 1872B · 25a | 78.02 µs · 5704B · 30a | — | 81.81 µs · 4368B · 795a |
| sort-stress | 394.3 µs · 5136B · 512a | 378.5 µs · 5136B · 512a | 12.69 µs · 5136B · 512a | 31.1× | — | 5.878 µs · 1024B · 2a | 1.313 ms · 270945B · 19965a | 846.7 µs · 36568B · 365a | 1.795 ms · 49104B · 3621a | 1.79 ms · 23448B · 2034a | — | 930.2 µs · 17473B · 1708a |
| spectral-norm | 444.5 µs · 648B · 6a | 359.4 µs · 648B · 6a | 8.271 µs · 648B · 6a | 53.7× | — | 7.061 µs · 576B · 3a | 2.093 ms · 571370B · 54822a | 1.095 ms · 234784B · 925a | 2.463 ms · 275337B · 33729a | 4.871 ms · 2457135B · 52718a | — | 4.299 ms · 2448017B · 74233a |
| string-build | 636 µs · 85408B · 4107a | 611.3 µs · 85408B · 4107a | 417.2 µs · 85408B · 4107a | 1.52× | — | 361.5 µs · 855887B · 5001a | 2.431 ms · 2211270B · 36101a | 2.332 ms · 1078112B · 13859a | 3.242 ms · 1147383B · 26883a | 2.556 ms · 1326242B · 24469a | — | 3.118 ms · 2372773B · 41432a |
| string-compare | 1.029 ms · 21136B · 1284a | 1.032 ms · 21136B · 1284a | 204.8 µs · 21136B · 1284a | 5.02× | — | 64.79 µs · 9632B · 1585a | 1.693 ms · 296281B · 20528a | 1.132 ms · 59712B · 3431a | 2.327 ms · 50744B · 3848a | 1.875 ms · 209521B · 5520a | — | 2.399 ms · 503614B · 31846a |
| struct-tree-walk | 269.7 µs · 768B · 8a | 270.8 µs · 768B · 8a | 110.5 µs · 768B · 8a | 2.44× | — | 1.899 ns · 0B · 0a | 660.3 µs · 458379B · 5114a | 1.411 ms · 818512B · 11253a | 1.12 ms · 558961B · 6149a | 3.647 ms · 2570663B · 34797a | — | 1.203 µs · 600B · 17a |
| tail-ping-pong | 22.08 µs · 0B · 0a | 22.1 µs · 0B · 0a | 471.7 ns · 0B · 0a | 46.8× | — | 891.4 ns · 0B · 0a | 109.9 µs · 106112B · 2001a | 37.46 µs · 21856B · 85a | 112.2 µs · 13984B · 1726a | 117.8 µs · 14280B · 1731a | — | 569.2 µs · 348834B · 9016a |
| tail-sum | 22.03 µs · 0B · 0a | 22.06 µs · 0B · 0a | 679.9 ns · 0B · 0a | 32.4× | — | 301.1 ns · 0B · 0a | 112.1 µs · 106112B · 2001a | 36.1 µs · 21856B · 85a | 112.2 µs · 13984B · 1726a | 117.1 µs · 14280B · 1731a | — | 84.6 µs · 4608B · 1017a |
| typed-array-sum | 6.008 µs · 0B · 0a | 6.015 µs · 0B · 0a | 281.1 ns · 0B · 0a | 21.4× | 265.9 ns · 8B · 1a | 1.88 ns · 0B · 0a | 46.65 µs · 94208B · 513a | 8.617 µs · 4000B · 15a | 27.14 µs · 2080B · 238a | 17.46 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.7 µs · 18424B · 2046a | 106.6 µs · 18424B · 2046a | 1.441 µs · 18424B · 2046a | 74× | — | 360.8 ns · 0B · 0a | 108.6 µs · 107608B · 2188a | — | 1.032 ms · 447263B · 12736a | 439.7 µs · 199938B · 7772a | — | 101.9 µs · 13545B · 1317a |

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
