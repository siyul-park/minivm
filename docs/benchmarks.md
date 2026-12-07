# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 8.685 µs · 0B · 0a | 8.662 µs · 0B · 0a | 5.262 µs · 0B · 0a | 1.65× | — | 2.218 µs · 1024B · 128a | 37.28 µs · 96289B · 388a | 17.02 µs · 14376B · 256a | 68.57 µs · 78016B · 770a | 14.38 µs · 5712B · 266a | — | 30.9 µs · 2308B · 276a |
| any-add-fused | 5.882 ms · 0B · 0a | 5.87 ms · 0B · 0a | 144.5 µs · 0B · 0a | 40.7× | — | 42.84 µs · 0B · 0a | — | — | — | — | — | 14.6 ms · 1600969B · 200021a |
| any-add-split | 8.45 ms · 0B · 0a | 5.876 ms · 0B · 0a | 144.6 µs · 0B · 0a | 58.4× | — | 42.86 µs · 0B · 0a | — | — | — | — | — | 14.49 ms · 1600953B · 200021a |
| binary-trees | 1.758 ms · 768B · 8a | 1.754 ms · 768B · 8a | 610.8 µs · 768B · 8a | 2.88× | — | 289.7 µs · 201936B · 8414a | 3.908 ms · 1468184B · 62877a | 10.32 ms · 6995672B · 92703a | 8.899 ms · 5198697B · 69052a | 27.08 ms · 19457587B · 280714a | — | 29.08 ms · 15128164B · 446106a |
| branch-tree | 1.019 µs · 0B · 0a | 17.9 ns · 0B · 0a | 100.3 ns · 0B · 0a | 10.2× | 626.8 ns · 16B · 1a | 160.7 ns · 0B · 0a | 44.88 µs · 95384B · 660a | 15.27 µs · 2464B · 9a | 26.58 µs · 1992B · 196a | 24.12 µs · 2168B · 203a | — | 20.53 µs · 1640B · 219a |
| checked-sum | 5.402 ms · 0B · 0a | 5.004 ms · 0B · 0a | 238.5 µs · 0B · 0a | 22.6× | — | 87.97 µs · 0B · 0a | 15.96 ms · 4090054B · 499991a | — | 31.61 ms · 4780627B · 597520a | 17.83 ms · 3982808B · 497781a | — | 16.17 ms · 1600992B · 200022a |
| closure-counter | 5.338 µs · 64B · 2a | 5.312 µs · 64B · 2a | 921.9 ns · 64B · 2a | 5.79× | — | 40.48 ns · 0B · 0a | 39.77 µs · 92272B · 261a | 12.96 µs · 151B · 3a | 19.42 µs · 1264B · 13a | 79.08 µs · 58312B · 659a | — | 90.37 µs · 35628B · 922a |
| coroutine-gen | 55.37 µs · 240B · 3a | 55.48 µs · 240B · 3a | 9.623 µs · 240B · 3a | 5.75× | — | 42.85 µs · 208B · 7a | — | 335.4 µs · 149935B · 649a | 598.7 µs · 330649B · 6719a | 199.8 µs · 91800B · 3646a | — | — |
| coroutine-pingpong | 149.7 µs · 672B · 6a | 152.3 µs · 688B · 6a | 51.8 µs · 672B · 6a | 2.89× | — | 85.72 µs · 400B · 13a | — | 748.6 µs · 299928B · 1300a | 2.958 ms · 1822977B · 27767a | 1.155 ms · 772899B · 14463a | — | — |
| fannkuch | 677.8 µs · 34608B · 1442a | 643.4 µs · 34608B · 1442a | 187.7 µs · 34608B · 1442a | 3.61× | — | 35.72 µs · 17280B · 720a | 1.999 ms · 456578B · 25621a | 1.562 ms · 443135B · 1460a | 19.1 ms · 14005357B · 164946a | 3.346 ms · 1367678B · 16944a | — | 4.789 ms · 2501431B · 88439a |
| fnv1a64 | 117.4 µs · 16400B · 2049a | 118.1 µs · 16400B · 2049a | 1.134 µs · 16400B · 2049a | 104× | — | 902.9 ns · 0B · 0a | 162.1 µs · 120808B · 3838a | — | 1.466 ms · 608256B · 18475a | 391.3 µs · 162921B · 7429a | — | 155.1 µs · 17282B · 2074a |
| host-call | 79.87 µs · 0B · 0a | 79.84 µs · 0B · 0a | 79.91 µs · 0B · 0a | 1× | — | 3.311 µs · 0B · 0a | 179.3 µs · 139264B · 3073a | 131.8 µs · 22536B · 1079a | 791.2 µs · 158048B · 14585a | 105 µs · 14920B · 1799a | — | 594.5 µs · 340641B · 9231a |
| i64-wide-fib | 27.37 ms · 2913456B · 364178a | 20.28 ms · 1942304B · 242785a | 679.5 µs · 16B · 1a | 40.3× | — | 238.7 µs · 0B · 0a | 22.47 µs · 90520B · 52a | — | 157 ms · 64193208B · 1942305a | 342.4 ms · 253473248B · 4248845a | — | 128.7 ms · 98686629B · 2138708a |
| indirect-recursive-fib | 1.018 ms · 0B · 0a | 1.011 ms · 0B · 0a | 60.55 µs · 0B · 0a | 16.8× | 98.99 µs · 8B · 1a | 35.75 µs · 0B · 0a | 2.065 ms · 319345B · 28655a | 2.055 ms · 704B · 2a | 2.546 ms · 4680B · 39a | 11.27 ms · 10158181B · 109494a | — | 24.31 ms · 13061318B · 394061a |
| iterative-fib | 944.2 ns · 0B · 0a | 936.6 ns · 0B · 0a | 93.72 ns · 0B · 0a | 10.1× | 86.11 ns · 8B · 1a | 12.42 ns · 0B · 0a | 23.56 µs · 90592B · 61a | 1.163 µs · 160B · 0a | 4.246 µs · 368B · 20a | 6.141 µs · 2448B · 88a | — | 6.144 µs · 944B · 81a |
| mandelbrot | 235.5 µs · 0B · 0a | 197.2 µs · 0B · 0a | 11.22 µs · 0B · 0a | 21× | — | 6.327 µs · 0B · 0a | 970.8 µs · 292345B · 25008a | 490.6 µs · 169408B · 661a | 8.097 ms · 5558649B · 104191a | 1.51 ms · 324979B · 23643a | — | 1.528 ms · 365402B · 22513a |
| map-churn | 2.585 ms · 786608B · 49a | 2.578 ms · 786608B · 49a | 679 µs · 786608B · 49a | 3.81× | — | 688.3 µs · 19024B · 5a | — | 11.74 ms · 7213814B · 6563a | 15.87 ms · 2369307B · 176707a | — | — | 54.43 ms · 24395152B · 725811a |
| map-items | 2.542 ms · 163232B · 4228a | 2.518 ms · 163232B · 4228a | 849.4 µs · 169984B · 4580a | 2.99× | — | 355.6 µs · 57584B · 929a | 6.547 ms · 4080460B · 69972a | — | 101.8 ms · 82246984B · 954372a | 7.291 ms · 3412810B · 134877a | — | 7.299 ms · 1747185B · 139270a |
| map-iter | 1.898 ms · 58320B · 101a | 1.879 ms · 58320B · 101a | 284.8 µs · 58320B · 101a | 6.67× | — | 537.6 µs · 19024B · 5a | — | 12.85 ms · 6177876B · 26325a | 22.98 ms · 13957108B · 201529a | — | — | 6.071 ms · 972941B · 93724a |
| map-ops | 64.73 µs · 12976B · 4a | 64.67 µs · 12976B · 4a | 11.97 µs · 12976B · 4a | 5.41× | — | 11.12 µs · 4904B · 3a | — | 281.9 µs · 114328B · 198a | 391.8 µs · 66728B · 4078a | — | — | 1.148 ms · 501524B · 15813a |
| map-string | 6.714 ms · 174184B · 9244a | 6.692 ms · 174184B · 9244a | 1.989 ms · 725976B · 14559a | 3.38× | — | 1.117 ms · 52632B · 2112a | 8.318 ms · 1463602B · 126292a | 9.5 ms · 967149B · 9917a | 16.48 ms · 590600B · 59508a | 8.8 ms · 1037295B · 80209a | — | 9.405 ms · 1281231B · 94104a |
| mat-mul | 333.4 µs · 6216B · 6a | 332 µs · 6216B · 6a | 8.824 µs · 6216B · 6a | 37.8× | — | 5.712 µs · 6144B · 3a | 1.386 ms · 431714B · 34871a | 684.7 µs · 143168B · 478a | 1.23 ms · 61304B · 537a | 1.463 ms · 90712B · 9350a | — | 926.8 µs · 36615B · 6036a |
| n-body | 515.3 µs · 504B · 14a | 428.5 µs · 504B · 14a | 18.43 µs · 504B · 14a | 28× | — | 7.359 µs · 0B · 0a | 1.499 ms · 386897B · 35892a | 1.257 ms · 258914B · 2002a | 3.349 ms · 658435B · 81545a | 2.426 ms · 382713B · 34975a | — | 1.732 ms · 445460B · 20669a |
| n-queens | 287.8 µs · 120B · 6a | 331.9 µs · 120B · 6a | 31.34 µs · 120B · 6a | 9.18× | — | 6.008 µs · 0B · 0a | 934.8 µs · 234865B · 17784a | 574.6 µs · 14423B · 63a | 1.097 ms · 7424B · 35a | 1.439 ms · 410346B · 5147a | — | 2.017 ms · 766007B · 33371a |
| naive-checksum | 196 µs · 0B · 0a | 111.1 µs · 0B · 0a | 8.714 µs · 0B · 0a | 22.5× | — | 2.76 µs · 0B · 0a | 613.6 µs · 235753B · 18206a | 479.7 µs · 174768B · 682a | 876.5 µs · 155640B · 19402a | 805.3 µs · 163817B · 20409a | — | 311.7 µs · 8976B · 2071a |
| permutation-flips | 107 µs · 7680B · 128a | 107.2 µs · 7680B · 128a | 15.78 µs · 7680B · 128a | 6.78× | — | 1.875 ns · 0B · 0a | 567 µs · 292857B · 9856a | 240 µs · 78808B · 451a | 534.8 µs · 122504B · 765a | 495.4 µs · 111976B · 2368a | — | 1.025 µs · 528B · 13a |
| recursive-fib-20 | 610.3 µs · 0B · 0a | 616.4 µs · 0B · 0a | 47.22 µs · 0B · 0a | 12.9× | 42.71 µs · 8B · 1a | 21.44 µs · 0B · 0a | 1.93 ms · 319345B · 28655a | 2.184 ms · 704B · 2a | 2.997 ms · 4680B · 39a | 11.18 ms · 9807916B · 109494a | — | 10.83 ms · 8302687B · 192847a |
| recursive-fib-35 | 836.2 ms · 0B · 0a | 840.7 ms · 0B · 0a | 64.31 ms · 0B · 0a | 13× | 58.25 ms · 8B · 1a | 29.25 ms · 0B · 0a | 2.603 s · 312797376B · 39088168a | 3.005 s · 971008B · 3793a | 4.049 s · 375360B · 46373a | 15.66 s · 13378017728B · 149349987a | — | — |
| sieve | 15.66 µs · 1048B · 2a | 15.63 µs · 1048B · 2a | 939.8 ns · 1048B · 2a | 16.7× | 1.014 µs · 8B · 1a | 371.9 ns · 0B · 0a | 141.3 µs · 122504B · 1611a | 51.1 µs · 18416B · 44a | 84.89 µs · 1872B · 25a | 77.88 µs · 5704B · 30a | — | 81.14 µs · 4368B · 795a |
| sort-stress | 396.4 µs · 5136B · 512a | 382 µs · 5136B · 512a | 12.78 µs · 5136B · 512a | 31× | — | 5.432 µs · 1024B · 2a | 1.283 ms · 270945B · 19965a | 866.9 µs · 36568B · 365a | 1.796 ms · 49104B · 3621a | 1.79 ms · 23448B · 2034a | — | 924.6 µs · 17474B · 1708a |
| spectral-norm | 447.9 µs · 648B · 6a | 363.1 µs · 648B · 6a | 8.605 µs · 648B · 6a | 52× | — | 7.086 µs · 576B · 3a | 2.061 ms · 571370B · 54822a | 1.097 ms · 234784B · 925a | 2.502 ms · 275337B · 33729a | 4.691 ms · 2457134B · 52718a | — | 4.194 ms · 2447994B · 74233a |
| string-build | 629.8 µs · 85408B · 4107a | 614 µs · 85408B · 4107a | 413.3 µs · 85408B · 4107a | 1.52× | — | 405.1 µs · 855889B · 5001a | 2.452 ms · 2211274B · 36101a | 2.325 ms · 1078109B · 13859a | 3.163 ms · 1147380B · 26883a | 2.471 ms · 1326243B · 24469a | — | 3.14 ms · 2372780B · 41432a |
| string-compare | 1.034 ms · 21136B · 1284a | 1.029 ms · 21136B · 1284a | 205 µs · 21136B · 1284a | 5.04× | — | 64.34 µs · 9632B · 1585a | 1.684 ms · 296281B · 20528a | 1.141 ms · 59712B · 3431a | 2.335 ms · 50744B · 3848a | 1.81 ms · 209521B · 5520a | — | 2.398 ms · 503615B · 31846a |
| struct-tree-walk | 264.2 µs · 768B · 8a | 265.4 µs · 768B · 8a | 111.5 µs · 768B · 8a | 2.37× | — | 1.89 ns · 0B · 0a | 648.6 µs · 458378B · 5114a | 1.361 ms · 818511B · 11253a | 1.087 ms · 558961B · 6149a | 3.447 ms · 2570664B · 34797a | — | 1.202 µs · 600B · 17a |
| tail-ping-pong | 22.31 µs · 0B · 0a | 22.16 µs · 0B · 0a | 462.8 ns · 0B · 0a | 48.2× | — | 890.8 ns · 0B · 0a | 108.7 µs · 106112B · 2001a | 36.25 µs · 21856B · 85a | 112.6 µs · 13984B · 1726a | 118.3 µs · 14280B · 1731a | — | 559.5 µs · 348834B · 9016a |
| tail-sum | 22.24 µs · 0B · 0a | 22.18 µs · 0B · 0a | 670.4 ns · 0B · 0a | 33.2× | — | 302.5 ns · 0B · 0a | 108.8 µs · 106112B · 2001a | 36.31 µs · 21856B · 85a | 112.8 µs · 13984B · 1726a | 118.7 µs · 14280B · 1731a | — | 84.32 µs · 4608B · 1017a |
| typed-array-sum | 5.926 µs · 0B · 0a | 6.009 µs · 0B · 0a | 265.6 ns · 0B · 0a | 22.3× | 265.2 ns · 8B · 1a | 1.898 ns · 0B · 0a | 45.32 µs · 94208B · 513a | 8.457 µs · 4000B · 15a | 27.33 µs · 2080B · 238a | 17.43 µs · 2496B · 246a | — | — |
| xorshift-i64 | 106.1 µs · 18424B · 2046a | 106.4 µs · 18424B · 2046a | 1.362 µs · 18424B · 2046a | 77.9× | — | 356.3 ns · 0B · 0a | 106.2 µs · 107608B · 2188a | — | 1.002 ms · 447254B · 12735a | 431.8 µs · 199938B · 7772a | — | 102.9 µs · 13546B · 1317a |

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
