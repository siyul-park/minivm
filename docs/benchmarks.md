# Benchmarks

Compares deterministic workloads across minivm's threaded interpreter, JIT, Wazero, Native Go, and supported runtime fixtures for contributors reviewing performance behavior. The benchmark registry is the single execution index, and `make benchmark` regenerates the result table directly from the executable suite. Go fixtures are also the Yaegi input, so the same `registry.Register` boundary is exercised without AST rewriting.

## Results

<!-- benchmark-table:start -->

| Kernel | Threaded | Optimized | JIT | JIT speedup | Wazero | Native Go | Tengo | GopherLua | Goja | gpython | CPython | Yaegi |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| allocation-graph | 6.303 µs · 0B · 0a | 6.292 µs · 0B · 0a | 3.858 µs · 0B · 0a | 1.63× | — | 1.915 µs · 1024B · 128a | 26.37 µs · 96288B · 388a | 13.87 µs · 14376B · 256a | 56.72 µs · 78016B · 770a | 10.78 µs · 5712B · 266a | — | 23.41 µs · 2308B · 276a |
| any-add-fused | 4.461 ms · 0B · 0a | 4.46 ms · 0B · 0a | 118.4 µs · 0B · 0a | 37.7× | — | 31.49 µs · 0B · 0a | — | — | — | — | — | 9.831 ms · 1600938B · 200021a |
| any-add-split | 6.19 ms · 0B · 0a | 4.454 ms · 0B · 0a | 116.4 µs · 0B · 0a | 53.2× | — | 31.48 µs · 0B · 0a | — | — | — | — | — | 9.864 ms · 1600899B · 200020a |
| binary-trees | 1.194 ms · 768B · 8a | 1.196 ms · 768B · 8a | 451.7 µs · 768B · 8a | 2.64× | — | 232.8 µs · 201936B · 8414a | 3.017 ms · 1468184B · 62877a | 8.522 ms · 6995674B · 92703a | 7.067 ms · 5198697B · 69052a | 21.72 ms · 19457590B · 280714a | — | 22.4 ms · 15128169B · 446106a |
| branch-tree | 811.6 ns · 0B · 0a | 11.25 ns · 0B · 0a | 70.86 ns · 0B · 0a | 11.5× | 642.5 ns · 16B · 1a | 109.7 ns · 0B · 0a | 35.24 µs · 95384B · 660a | 11.12 µs · 2463B · 9a | 19.43 µs · 1992B · 196a | 17.18 µs · 2168B · 203a | — | 14.59 µs · 1640B · 219a |
| checked-sum | 3.938 ms · 0B · 0a | 3.673 ms · 0B · 0a | 255.3 µs · 0B · 0a | 15.4× | — | 70.29 µs · 0B · 0a | 12.63 ms · 4090054B · 499991a | — | 23.57 ms · 4780626B · 597520a | 13.17 ms · 3982819B · 497781a | — | 11.11 ms · 1600979B · 200022a |
| closure-counter | 4.459 µs · 64B · 2a | 4.455 µs · 64B · 2a | 686.3 ns · 64B · 2a | 6.5× | — | 42.93 ns · 0B · 0a | 31.14 µs · 92272B · 261a | 11.19 µs · 151B · 3a | 14.12 µs · 1264B · 13a | 58.23 µs · 58312B · 659a | — | 69.61 µs · 35628B · 922a |
| coroutine-gen | 43.06 µs · 128B · 2a | 43.25 µs · 128B · 2a | 43.09 µs · 128B · 2a | 0.999× | — | 42.75 µs · 208B · 7a | — | 245.5 µs · 149936B · 649a | 439.6 µs · 330649B · 6719a | 147.3 µs · 91800B · 3646a | — | — |
| fannkuch | 517.6 µs · 34608B · 1442a | 493.2 µs · 34608B · 1442a | 148.1 µs · 34608B · 1442a | 3.49× | — | 27.02 µs · 17280B · 720a | 1.6 ms · 456579B · 25621a | 1.214 ms · 443135B · 1460a | 14.99 ms · 14005368B · 164946a | 2.522 ms · 1367679B · 16944a | — | 3.423 ms · 2501428B · 88439a |
| fnv1a64 | 86.65 µs · 16400B · 2049a | 86.68 µs · 16400B · 2049a | 1.139 µs · 16400B · 2049a | 76.1× | — | 953.4 ns · 0B · 0a | 124.8 µs · 120808B · 3838a | — | 1.112 ms · 608258B · 18475a | 281.6 µs · 162921B · 7429a | — | 104.7 µs · 17282B · 2074a |
| host-call | 60.64 µs · 0B · 0a | 59.71 µs · 0B · 0a | 59.82 µs · 0B · 0a | 1.01× | — | 3.516 µs · 0B · 0a | 130.5 µs · 139264B · 3073a | 92.69 µs · 22536B · 1079a | 571.4 µs · 158048B · 14585a | 79.24 µs · 14920B · 1799a | — | 406.3 µs · 340633B · 9231a |
| i64-wide-fib | 18.18 ms · 2913440B · 364178a | 13.66 ms · 1942304B · 242785a | 475 µs · 16B · 1a | 38.3× | — | 241.8 µs · 0B · 0a | 18.62 µs · 90520B · 52a | — | 116.8 ms · 64193386B · 1942306a | 265.9 ms · 253472960B · 4248841a | — | 94.8 ms · 98686604B · 2138708a |
| indirect-recursive-fib | 758.4 µs · 0B · 0a | 738.4 µs · 0B · 0a | 42.97 µs · 0B · 0a | 17.7× | 80.63 µs · 8B · 1a | 29.15 µs · 0B · 0a | 1.479 ms · 319345B · 28655a | 1.598 ms · 704B · 2a | 1.79 ms · 4680B · 39a | 8.917 ms · 10158190B · 109494a | — | 17.86 ms · 13061325B · 394061a |
| iterative-fib | 703.7 ns · 0B · 0a | 700.2 ns · 0B · 0a | 57.98 ns · 0B · 0a | 12.1× | 77.16 ns · 8B · 1a | 12.22 ns · 0B · 0a | 19.12 µs · 90592B · 61a | 871.8 ns · 160B · 0a | 3.304 µs · 368B · 20a | 4.843 µs · 2448B · 88a | — | 4.39 µs · 944B · 81a |
| mandelbrot | 182.9 µs · 0B · 0a | 152 µs · 0B · 0a | 10.51 µs · 0B · 0a | 17.4× | — | 6.343 µs · 0B · 0a | 763.1 µs · 292345B · 25008a | 368.8 µs · 169407B · 661a | 6.1 ms · 5558660B · 104191a | 1.118 ms · 324978B · 23643a | — | 966.9 µs · 365397B · 22513a |
| map-churn | 1.924 ms · 786608B · 49a | 1.922 ms · 786608B · 49a | 550.3 µs · 786608B · 49a | 3.5× | — | 535.8 µs · 19024B · 5a | — | 8.867 ms · 7213820B · 6563a | 11.51 ms · 2369293B · 176707a | — | — | 39.74 ms · 24395148B · 725811a |
| map-iter | 2.24 ms · 249040B · 24645a | 2.22 ms · 249040B · 24645a | 2.199 ms · 249040B · 24645a | 1.02× | — | 392.3 µs · 19024B · 5a | — | 9.397 ms · 6177875B · 26325a | 16.5 ms · 13957105B · 201529a | — | — | 4.364 ms · 972921B · 93724a |
| map-ops | 50.2 µs · 12976B · 4a | 50.27 µs · 12976B · 4a | 10.21 µs · 12976B · 4a | 4.92× | — | 8.506 µs · 4904B · 3a | — | 209.7 µs · 114328B · 198a | 274.6 µs · 66728B · 4078a | — | — | 818.3 µs · 501519B · 15813a |
| map-string | 4.994 ms · 174184B · 9244a | 4.952 ms · 174184B · 9244a | 1.454 ms · 468760B · 10590a | 3.43× | — | 841.6 µs · 52632B · 2112a | 6.469 ms · 1463606B · 126292a | 7.442 ms · 967156B · 9917a | 11.91 ms · 590598B · 59508a | 6.296 ms · 1037318B · 80210a | — | 6.569 ms · 1281186B · 94103a |
| mat-mul | 243.8 µs · 6216B · 6a | 244.4 µs · 6216B · 6a | 7.164 µs · 6216B · 6a | 34× | — | 4.138 µs · 6144B · 3a | 1.058 ms · 431714B · 34871a | 496.6 µs · 143168B · 478a | 868 µs · 61304B · 537a | 1.05 ms · 90712B · 9350a | — | 622.6 µs · 36612B · 6036a |
| n-body | 386.5 µs · 504B · 14a | 324.4 µs · 504B · 14a | 14.48 µs · 504B · 14a | 26.7× | — | 5.805 µs · 0B · 0a | 1.137 ms · 386898B · 35892a | 856.8 µs · 258913B · 2002a | 2.381 ms · 658436B · 81545a | 1.775 ms · 382714B · 34975a | — | 1.178 ms · 445459B · 20669a |
| n-queens | 220 µs · 120B · 6a | 251 µs · 120B · 6a | 22.68 µs · 120B · 6a | 9.7× | — | 4.325 µs · 0B · 0a | 743.7 µs · 234865B · 17784a | 432 µs · 14423B · 63a | 834.2 µs · 7424B · 35a | 1.068 ms · 410345B · 5147a | — | 1.365 ms · 765995B · 33371a |
| naive-checksum | 153.2 µs · 0B · 0a | 90.24 µs · 0B · 0a | 10.14 µs · 0B · 0a | 15.1× | — | 2.576 µs · 0B · 0a | 474.2 µs · 235753B · 18206a | 387.6 µs · 174768B · 682a | 644.6 µs · 155641B · 19402a | 588.9 µs · 163817B · 20409a | — | 229.7 µs · 8977B · 2071a |
| permutation-flips | 84.13 µs · 7680B · 128a | 83.54 µs · 7680B · 128a | 14.27 µs · 7680B · 128a | 5.89× | — | 2.069 ns · 0B · 0a | 425.6 µs · 292857B · 9856a | 177.6 µs · 78808B · 451a | 390.2 µs · 122504B · 765a | 374.9 µs · 111976B · 2368a | — | 757.4 ns · 528B · 13a |
| recursive-fib-20 | 421.4 µs · 0B · 0a | 428.9 µs · 0B · 0a | 31.21 µs · 0B · 0a | 13.5× | 43.16 µs · 8B · 1a | 22.37 µs · 0B · 0a | 1.437 ms · 319346B · 28655a | 1.604 ms · 704B · 2a | 1.966 ms · 4680B · 39a | 8.838 ms · 9807923B · 109494a | — | 7.776 ms · 8302717B · 192848a |
| recursive-fib-35 | 576.6 ms · 0B · 0a | 594.9 ms · 0B · 0a | 42.69 ms · 0B · 0a | 13.5× | 58.81 ms · 8B · 1a | 30.73 ms · 0B · 0a | 1.915 s · 312796992B · 39088167a | 2.176 s · 971008B · 3793a | 2.669 s · 375360B · 46373a | 11.89 s · 13378023648B · 149349992a | — | — |
| sieve | 12.26 µs · 1048B · 2a | 12.08 µs · 1048B · 2a | 704.4 ns · 1048B · 2a | 17.4× | 702.3 ns · 8B · 1a | 287.6 ns · 0B · 0a | 103.7 µs · 122504B · 1611a | 39.19 µs · 18416B · 44a | 61.76 µs · 1872B · 25a | 56.43 µs · 5704B · 30a | — | 56.17 µs · 4368B · 795a |
| sort-stress | 312 µs · 5136B · 512a | 299.6 µs · 5136B · 512a | 9.38 µs · 5136B · 512a | 33.3× | — | 4.178 µs · 1024B · 2a | 999.8 µs · 270945B · 19965a | 661 µs · 36568B · 365a | 1.257 ms · 49104B · 3621a | 1.302 ms · 23448B · 2034a | — | 666.4 µs · 17474B · 1708a |
| spectral-norm | 330.9 µs · 648B · 6a | 275 µs · 648B · 6a | 8.763 µs · 648B · 6a | 37.8× | — | 3.906 µs · 576B · 3a | 1.525 ms · 571371B · 54822a | 831.9 µs · 234784B · 925a | 1.88 ms · 275337B · 33729a | 3.423 ms · 2457134B · 52718a | — | 2.995 ms · 2448013B · 74233a |
| string-build | 458.6 µs · 85408B · 4107a | 448 µs · 85408B · 4107a | 318.4 µs · 85408B · 4107a | 1.44× | — | 297.5 µs · 855892B · 5001a | 1.765 ms · 2211273B · 36101a | 1.726 ms · 1078109B · 13859a | 2.318 ms · 1147382B · 26883a | 1.766 ms · 1326242B · 24469a | — | 2.16 ms · 2372783B · 41432a |
| string-compare | 786.9 µs · 21136B · 1284a | 783.4 µs · 21136B · 1284a | 155 µs · 21136B · 1284a | 5.08× | — | 54.05 µs · 9632B · 1585a | 1.291 ms · 296282B · 20528a | 864.2 µs · 59712B · 3431a | 1.718 ms · 50744B · 3848a | 1.347 ms · 209521B · 5520a | — | 1.632 ms · 503604B · 31846a |
| struct-tree-walk | 176.1 µs · 768B · 8a | 176.7 µs · 768B · 8a | 82.35 µs · 768B · 8a | 2.14× | — | 2.065 ns · 0B · 0a | 520.5 µs · 458378B · 5114a | 1.077 ms · 818513B · 11253a | 834.3 µs · 558960B · 6149a | 2.668 ms · 2570663B · 34797a | — | 873 ns · 600B · 17a |
| tail-ping-pong | 16.66 µs · 0B · 0a | 16.32 µs · 0B · 0a | 424.2 ns · 0B · 0a | 39.3× | — | 788.1 ns · 0B · 0a | 82.01 µs · 106112B · 2001a | 26.8 µs · 21856B · 85a | 84.07 µs · 13984B · 1726a | 91.59 µs · 14280B · 1731a | — | 388.3 µs · 348832B · 9016a |
| tail-sum | 16.31 µs · 0B · 0a | 16.3 µs · 0B · 0a | 585 ns · 0B · 0a | 27.9× | — | 334.8 ns · 0B · 0a | 82.81 µs · 106112B · 2001a | 26.84 µs · 21856B · 85a | 83.61 µs · 13984B · 1726a | 91.09 µs · 14280B · 1731a | — | 58.35 µs · 4608B · 1017a |
| typed-array-sum | 4.427 µs · 0B · 0a | 4.44 µs · 0B · 0a | 222 ns · 0B · 0a | 19.9× | 184.3 ns · 8B · 1a | 2.063 ns · 0B · 0a | 33.17 µs · 94208B · 513a | 6.08 µs · 4000B · 15a | 20.1 µs · 2080B · 238a | 13.21 µs · 2496B · 246a | — | — |
| xorshift-i64 | 76.51 µs · 18424B · 2046a | 76.19 µs · 18424B · 2046a | 1.115 µs · 18424B · 2046a | 68.6× | — | 357.3 ns · 0B · 0a | 78.97 µs · 107608B · 2188a | — | 720.3 µs · 447256B · 12736a | 303.1 µs · 199937B · 7772a | — | 67.31 µs · 13545B · 1317a |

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
